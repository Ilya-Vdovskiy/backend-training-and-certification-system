package course

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/resourcescope"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	server "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/server"
	core_postgres_pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

var errInvalid = errors.New("invalid input")
var errConflict = errors.New("resource conflict")

type Block struct {
	ID           uuid.UUID       `json:"id"`
	MediaAssetID *uuid.UUID      `json:"media_asset_id,omitempty"`
	Type         string          `json:"type"`
	Position     int             `json:"position"`
	Content      json.RawMessage `json:"content"`
}

type Module struct {
	ID          uuid.UUID `json:"id"`
	Title       string    `json:"title"`
	Description *string   `json:"description,omitempty"`
	Position    int       `json:"position"`
	Blocks      []Block   `json:"blocks"`
}

type Course struct {
	PublishedByName   *string     `json:"published_by_name"`
	FamilyID          uuid.UUID   `json:"family_id"`
	Version           int         `json:"version"`
	PreviousVersionID *uuid.UUID  `json:"previous_version_id"`
	PublishedAt       *time.Time  `json:"published_at"`
	PublishedBy       *uuid.UUID  `json:"published_by"`
	VersionNotes      string      `json:"version_notes"`
	SubdivisionIDs    []uuid.UUID `json:"subdivision_ids"`
	ID                uuid.UUID   `json:"id"`
	Title             string      `json:"title"`
	Description       *string     `json:"description,omitempty"`
	Category          string      `json:"category"`
	Status            string      `json:"status"`
	Duration          *int        `json:"duration,omitempty"`
	Modules           []Module    `json:"modules,omitempty"`
	CreatedAt         time.Time   `json:"created_at"`
	UpdatedAt         time.Time   `json:"updated_at"`
}

type Input struct {
	VersionNotes   *string     `json:"version_notes"`
	SubdivisionIDs []uuid.UUID `json:"subdivision_ids"`
	Title          string      `json:"title"`
	Description    *string     `json:"description"`
	Category       string      `json:"category"`
	Duration       *int        `json:"duration"`
	Modules        []Module    `json:"modules"`
}

func (v Input) Validate() error {
	if v.VersionNotes != nil && utf8.RuneCountInString(*v.VersionNotes) > 4000 {
		return fmt.Errorf("version notes must be at most 4000 characters: %w", errInvalid)
	}
	if !resourcescope.ValidIDs(v.SubdivisionIDs) {
		return fmt.Errorf("invalid subdivision_ids: %w", errInvalid)
	}
	if n := utf8.RuneCountInString(strings.TrimSpace(v.Title)); n == 0 || n > 100 {
		return fmt.Errorf("title must contain 1 to 100 characters: %w", errInvalid)
	}
	if v.Category != "mandatory" && v.Category != "urgent" && v.Category != "additional" {
		return fmt.Errorf("unsupported category: %w", errInvalid)
	}
	if v.Duration != nil && (*v.Duration <= 0 || *v.Duration > 2147483647) {
		return fmt.Errorf("duration must be 1..2147483647: %w", errInvalid)
	}
	seenModules := map[int]bool{}
	for _, m := range v.Modules {
		if m.ID != uuid.Nil {
			return fmt.Errorf("module IDs are server assigned: %w", errInvalid)
		}
		if n := utf8.RuneCountInString(strings.TrimSpace(m.Title)); n == 0 || n > 50 {
			return fmt.Errorf("module title must contain 1 to 50 characters: %w", errInvalid)
		}
		if m.Position <= 0 || m.Position > 2147483647 || seenModules[m.Position] {
			return fmt.Errorf("module positions must be unique and positive: %w", errInvalid)
		}
		seenModules[m.Position] = true
		seenBlocks := map[int]bool{}
		for _, b := range m.Blocks {
			if b.ID != uuid.Nil {
				return fmt.Errorf("block IDs are server assigned: %w", errInvalid)
			}
			if b.Position <= 0 || b.Position > 2147483647 || seenBlocks[b.Position] {
				return fmt.Errorf("block positions must be unique and positive: %w", errInvalid)
			}
			seenBlocks[b.Position] = true
			if !validBlockType(b.Type) {
				return fmt.Errorf("unsupported block type: %w", errInvalid)
			}
			if (b.Type == "video" || b.Type == "image" || b.Type == "file") && b.MediaAssetID == nil {
				return fmt.Errorf("media_asset_id required for media block: %w", errInvalid)
			}
			var content map[string]any
			if err := json.Unmarshal(b.Content, &content); err != nil || len(content) == 0 {
				return fmt.Errorf("content must be a nonempty object: %w", errInvalid)
			}
			if err := validateBlockContent(b.Type, content); err != nil {
				return err
			}
		}
	}
	return nil
}

// Validate known fields without discarding extension fields imported from older
// courses. Legacy body/description/steps remain readable during migration.
func validateBlockContent(kind string, content map[string]any) error {
	text := func(value any) bool { s, ok := value.(string); return ok && strings.TrimSpace(s) != "" }
	switch kind {
	case "text", "quote", "warning":
		if !text(content["text"]) && !text(content["body"]) && !text(content["description"]) {
			return fmt.Errorf("text content is required: %w", errInvalid)
		}
	case "list", "checklist":
		raw := content["items"]
		if raw == nil {
			raw = content["steps"]
		}
		items, ok := raw.([]any)
		if !ok || len(items) == 0 {
			return fmt.Errorf("list requires at least one item: %w", errInvalid)
		}
		for _, item := range items {
			if text(item) {
				continue
			}
			object, ok := item.(map[string]any)
			if !ok || !text(object["text"]) && !text(object["label"]) {
				return fmt.Errorf("list item text is required: %w", errInvalid)
			}
		}
	case "image", "video", "file":
		if caption, ok := content["caption"]; ok && caption != nil {
			if _, ok := caption.(string); !ok {
				return fmt.Errorf("caption must be text: %w", errInvalid)
			}
		}
	}
	return nil
}
func validBlockType(s string) bool {
	switch s {
	case "text", "video", "image", "file", "list", "checklist", "quote", "warning", "recipe":
		return true
	}
	return false
}

type Handler struct {
	db core_postgres_pool.TransactionalPool
}

func New(db core_postgres_pool.TransactionalPool) *Handler { return &Handler{db: db} }

func (h *Handler) Routes() []server.Route {
	return []server.Route{
		{Method: http.MethodGet, Path: "/admin/courses", Handler: h.list},
		{Method: http.MethodPost, Path: "/admin/courses", Handler: h.create},
		{Method: http.MethodGet, Path: "/admin/courses/{id}", Handler: h.get},
		{Method: http.MethodGet, Path: "/admin/courses/{id}/versions", Handler: h.versions},
		{Method: http.MethodPost, Path: "/admin/courses/{id}/revision", Handler: h.revision},
		{Method: http.MethodPost, Path: "/admin/courses/{id}/copy", Handler: h.copyCourse},
		{Method: http.MethodPut, Path: "/admin/courses/{id}", Handler: h.update},
		{Method: http.MethodDelete, Path: "/admin/courses/{id}", Handler: h.delete},
		{Method: http.MethodPost, Path: "/admin/courses/{id}/restore", Handler: h.restore},
		{Method: http.MethodPost, Path: "/admin/courses/{id}/publish", Handler: h.publish},
		{Method: http.MethodPost, Path: "/admin/courses/{id}/archive", Handler: h.archive},
	}
}

func principal(w http.ResponseWriter, r *http.Request) (coreauth.Principal, bool) {
	p, ok := coreauth.FromContext(r.Context())
	if !ok || p.UserID == uuid.Nil || p.OrganizationID == uuid.Nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return p, false
	}
	if p.Role != "owner" && p.Role != "admin" {
		writeError(w, http.StatusForbidden, "insufficient permissions")
		return p, false
	}
	return p, true
}

func routeID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, 400, "invalid id")
		return uuid.Nil, false
	}
	return id, true
}

func decode(w http.ResponseWriter, r *http.Request, v *Input) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, 415, "Content-Type must be application/json")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		writeError(w, 400, "invalid JSON body")
		return false
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		writeError(w, 400, "only one JSON value is allowed")
		return false
	}
	if err := v.Validate(); err != nil {
		writeError(w, 400, err.Error())
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"message": msg})
}
func respondDB(w http.ResponseWriter, err error) {
	if errors.Is(err, resourcescope.ErrForbidden) {
		writeError(w, 403, "resource outside permitted subdivisions")
		return
	}
	if errors.Is(err, resourcescope.ErrInvalid) {
		writeError(w, 400, "invalid subdivision_ids")
		return
	}
	if errors.Is(err, core_postgres_pool.ErrNoRows) {
		writeError(w, 404, "course not found")
		return
	}
	if errors.Is(err, errInvalid) {
		writeError(w, 400, err.Error())
		return
	}
	if errors.Is(err, errConflict) {
		writeError(w, 409, err.Error())
		return
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		switch pe.Code {
		case "23505", "23503":
			writeError(w, 409, "conflicting or referenced resource")
			return
		case "23514", "22P02":
			writeError(w, 400, "invalid input")
			return
		}
	}
	writeError(w, 500, "internal server error")
}
