package knowledge

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	lessoncontent "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/course"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/resourcescope"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	server "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/server"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	core_postgres_pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

var errConflict = errors.New("resource conflict")
var errInvalid = errors.New("invalid input")

type Collection struct {
	ID             uuid.UUID   `json:"id"`
	Title          string      `json:"title"`
	Subtitle       *string     `json:"subtitle,omitempty"`
	IsActive       bool        `json:"is_active"`
	SubdivisionIDs []uuid.UUID `json:"subdivision_ids"`
}
type CollectionInput struct {
	Title          string      `json:"title"`
	Subtitle       *string     `json:"subtitle"`
	SubdivisionIDs []uuid.UUID `json:"subdivision_ids"`
}

func (v CollectionInput) Validate() error {
	if n := utf8.RuneCountInString(strings.TrimSpace(v.Title)); n < 1 || n > 50 {
		return fmt.Errorf("title must contain 1 to 50 characters: %w", errInvalid)
	}
	if v.Subtitle != nil && utf8.RuneCountInString(*v.Subtitle) > 50 {
		return fmt.Errorf("subtitle too long: %w", errInvalid)
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range v.SubdivisionIDs {
		if id == uuid.Nil || seen[id] {
			return fmt.Errorf("subdivision_ids must be unique nonzero UUIDs: %w", errInvalid)
		}
		seen[id] = true
	}
	return nil
}

type Item struct {
	ID           uuid.UUID       `json:"id"`
	CollectionID uuid.UUID       `json:"collection_id"`
	Type         string          `json:"type"`
	Name         string          `json:"name"`
	Description  *string         `json:"description,omitempty"`
	Instructions *string         `json:"instructions,omitempty"`
	Content      json.RawMessage `json:"content"`
	Position     int             `json:"position"`
}
type ItemInput struct {
	Type         string          `json:"type"`
	Name         string          `json:"name"`
	Description  *string         `json:"description"`
	Instructions *string         `json:"instructions"`
	Content      json.RawMessage `json:"content"`
	Position     int             `json:"position"`
}

func (v ItemInput) Validate() error {
	if v.Type != "" && v.Type != "recipe" && v.Type != "service" && v.Type != "information" {
		return fmt.Errorf("type must be recipe, service or information: %w", errInvalid)
	}
	if n := utf8.RuneCountInString(strings.TrimSpace(v.Name)); n < 1 || n > 100 {
		return fmt.Errorf("name must contain 1 to 100 characters: %w", errInvalid)
	}
	if v.Position < 1 || v.Position > 2147483647 {
		return fmt.Errorf("position must be 1..2147483647: %w", errInvalid)
	}
	var content any
	if err := json.Unmarshal(v.Content, &content); err != nil {
		return fmt.Errorf("invalid content JSON: %w", errInvalid)
	}
	switch x := content.(type) {
	case map[string]any:
		if len(x) == 0 {
			return fmt.Errorf("content must be nonempty: %w", errInvalid)
		}
		if _, present := x["blocks"]; present {
			var content struct {
				Blocks []lessoncontent.Block `json:"blocks"`
			}
			if err := json.Unmarshal(v.Content, &content); err != nil || len(content.Blocks) == 0 {
				return fmt.Errorf("at least one content block is required: %w", errInvalid)
			}
			if err := lessoncontent.ValidateBlocks(content.Blocks); err != nil {
				return fmt.Errorf("%v: %w", err, errInvalid)
			}
		}
	case []any:
		if len(x) == 0 {
			return fmt.Errorf("content must be nonempty: %w", errInvalid)
		}
	default:
		return fmt.Errorf("content must be object or array: %w", errInvalid)
	}
	return nil
}

type Handler struct {
	db core_postgres_pool.TransactionalPool
}

func New(db core_postgres_pool.TransactionalPool) *Handler { return &Handler{db: db} }
func (h *Handler) Routes() []server.Route {
	return []server.Route{
		{Method: http.MethodGet, Path: "/admin/collections", Handler: h.listCollections},
		{Method: http.MethodPost, Path: "/admin/collections", Handler: h.createCollection},
		{Method: http.MethodGet, Path: "/admin/collections/{id}", Handler: h.getCollection},
		{Method: http.MethodPut, Path: "/admin/collections/{id}", Handler: h.updateCollection},
		{Method: http.MethodDelete, Path: "/admin/collections/{id}", Handler: h.archiveCollection},
		{Method: http.MethodPost, Path: "/admin/collections/{id}/archive", Handler: h.archiveCollection},
		{Method: http.MethodPost, Path: "/admin/collections/{id}/restore", Handler: h.restoreCollection},
		{Method: http.MethodGet, Path: "/admin/collections/{id}/items", Handler: h.listItems},
		{Method: http.MethodPost, Path: "/admin/collections/{id}/items", Handler: h.createItem},
		{Method: http.MethodGet, Path: "/admin/collections/{id}/items/{item_id}", Handler: h.getItem},
		{Method: http.MethodPut, Path: "/admin/collections/{id}/items/{item_id}", Handler: h.updateItem},
		{Method: http.MethodDelete, Path: "/admin/collections/{id}/items/{item_id}", Handler: h.deleteItem},
	}
}
func principal(w http.ResponseWriter, r *http.Request) (coreauth.Principal, bool) {
	p, ok := coreauth.FromContext(r.Context())
	if !ok || p.UserID == uuid.Nil || p.OrganizationID == uuid.Nil {
		adminapi.Error(w, 401, "authentication required")
		return p, false
	}
	if p.Role != "owner" && p.Role != "admin" {
		adminapi.Error(w, 403, "insufficient permissions")
		return p, false
	}
	return p, true
}
func collectionID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		adminapi.Error(w, 400, "invalid collection id")
		return uuid.Nil, false
	}
	return id, true
}
func itemID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("item_id"))
	if err != nil {
		adminapi.Error(w, 400, "invalid item id")
		return uuid.Nil, false
	}
	return id, true
}
func databaseError(w http.ResponseWriter, err error) {
	if errors.Is(err, resourcescope.ErrForbidden) {
		adminapi.Error(w, 403, "resource outside permitted subdivisions")
		return
	}
	if errors.Is(err, resourcescope.ErrInvalid) {
		adminapi.Error(w, 400, "invalid subdivision_ids")
		return
	}
	if errors.Is(err, core_postgres_pool.ErrNoRows) {
		adminapi.Error(w, 404, "not found")
		return
	}
	if errors.Is(err, errConflict) {
		adminapi.Error(w, 409, err.Error())
		return
	}
	if errors.Is(err, errInvalid) {
		adminapi.Error(w, 400, err.Error())
		return
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		switch pe.Code {
		case "23505", "23503":
			adminapi.Error(w, 409, "conflicting or referenced resource")
			return
		case "23514", "22P02":
			adminapi.Error(w, 400, "invalid input")
			return
		}
	}
	adminapi.Error(w, 500, "internal server error")
}
