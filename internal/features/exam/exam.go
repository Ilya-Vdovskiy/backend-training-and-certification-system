package exam

import (
	"context"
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

type Option struct {
	ID        uuid.UUID `json:"id"`
	Text      string    `json:"option_text"`
	Position  int       `json:"position"`
	IsCorrect bool      `json:"is_correct"`
}
type Question struct {
	ID          uuid.UUID `json:"id"`
	Type        string    `json:"type"`
	Text        string    `json:"question_text"`
	Explanation *string   `json:"explanation,omitempty"`
	Position    int       `json:"position"`
	Points      int       `json:"points"`
	Options     []Option  `json:"options"`
}
type Exam struct {
	SubdivisionIDs      []uuid.UUID `json:"subdivision_ids"`
	ID                  uuid.UUID   `json:"id"`
	CourseID            *uuid.UUID  `json:"course_id"`
	Title               string      `json:"title"`
	Description         *string     `json:"description,omitempty"`
	PassingScorePercent int         `json:"passing_score_percent"`
	MaxAttempts         *int        `json:"max_attempts"`
	TimeLimitMinutes    *int        `json:"time_limit_minutes,omitempty"`
	IsActive            bool        `json:"is_active"`
	ShuffleQuestions    bool        `json:"shuffle_questions"`
	ShuffleOptions      bool        `json:"shuffle_options"`
	Questions           []Question  `json:"questions,omitempty"`
	CreatedAt           time.Time   `json:"created_at"`
	UpdatedAt           time.Time   `json:"updated_at"`
}
type Input struct {
	SubdivisionIDs      []uuid.UUID `json:"subdivision_ids"`
	CourseID            *uuid.UUID  `json:"course_id"`
	Title               string      `json:"title"`
	Description         *string     `json:"description"`
	PassingScorePercent int         `json:"passing_score_percent"`
	MaxAttempts         *int        `json:"max_attempts"`
	TimeLimitMinutes    *int        `json:"time_limit_minutes"`
	ShuffleQuestions    bool        `json:"shuffle_questions"`
	ShuffleOptions      bool        `json:"shuffle_options"`
	Questions           []Question  `json:"questions"`
}

func (v Input) Validate() error {
	if v.CourseID != nil && *v.CourseID == uuid.Nil {
		return fmt.Errorf("invalid course_id: %w", errInvalid)
	}
	if !resourcescope.ValidIDs(v.SubdivisionIDs) {
		return fmt.Errorf("invalid subdivision_ids: %w", errInvalid)
	}
	if n := utf8.RuneCountInString(strings.TrimSpace(v.Title)); n == 0 || n > 50 {
		return fmt.Errorf("title must contain 1 to 50 characters: %w", errInvalid)
	}
	if v.PassingScorePercent < 1 || v.PassingScorePercent > 100 {
		return fmt.Errorf("passing_score_percent must be 1..100: %w", errInvalid)
	}
	if v.MaxAttempts != nil && (*v.MaxAttempts < 1 || *v.MaxAttempts > 2147483647) {
		return fmt.Errorf("max_attempts must be 1..2147483647: %w", errInvalid)
	}
	if v.TimeLimitMinutes != nil && (*v.TimeLimitMinutes <= 0 || int64(*v.TimeLimitMinutes) > int64((1<<63-1)/time.Minute)) {
		return fmt.Errorf("time_limit_minutes exceeds supported duration: %w", errInvalid)
	}
	if len(v.Questions) == 0 {
		return fmt.Errorf("at least one question is required: %w", errInvalid)
	}
	positions := map[int]bool{}
	questionIDs := map[uuid.UUID]bool{}
	for _, q := range v.Questions {
		if q.ID != uuid.Nil {
			if questionIDs[q.ID] {
				return fmt.Errorf("duplicate question ID: %w", errInvalid)
			}
			questionIDs[q.ID] = true
		}
		if strings.TrimSpace(q.Text) == "" || q.Position < 1 || q.Position > 2147483647 || positions[q.Position] || q.Points < 1 || q.Points > 2147483647 {
			return fmt.Errorf("invalid question text, position or points: %w", errInvalid)
		}
		positions[q.Position] = true
		if q.Type != "single_choice" && q.Type != "multiple_choice" && q.Type != "free_text" {
			return fmt.Errorf("unsupported question type: %w", errInvalid)
		}
		if q.Type == "free_text" {
			if len(q.Options) != 0 {
				return fmt.Errorf("free_text cannot have options: %w", errInvalid)
			}
			continue
		}
		if len(q.Options) < 2 {
			return fmt.Errorf("choice question requires at least two options: %w", errInvalid)
		}
		correct := 0
		optionPositions := map[int]bool{}
		optionIDs := map[uuid.UUID]bool{}
		for _, o := range q.Options {
			if o.ID != uuid.Nil {
				if optionIDs[o.ID] {
					return fmt.Errorf("duplicate option ID: %w", errInvalid)
				}
				optionIDs[o.ID] = true
			}
			if strings.TrimSpace(o.Text) == "" || o.Position < 1 || o.Position > 2147483647 || optionPositions[o.Position] {
				return fmt.Errorf("invalid option text or position: %w", errInvalid)
			}
			optionPositions[o.Position] = true
			if o.IsCorrect {
				correct++
			}
		}
		if (q.Type == "single_choice" && correct != 1) || (q.Type == "multiple_choice" && correct < 1) {
			return fmt.Errorf("invalid correct option count: %w", errInvalid)
		}
	}
	return nil
}

type Handler struct {
	db core_postgres_pool.TransactionalPool
}

func New(db core_postgres_pool.TransactionalPool) *Handler { return &Handler{db: db} }
func (h *Handler) Routes() []server.Route {
	return []server.Route{
		{Method: http.MethodGet, Path: "/admin/exams", Handler: h.list},
		{Method: http.MethodPost, Path: "/admin/exams", Handler: h.create},
		{Method: http.MethodGet, Path: "/admin/exams/{id}", Handler: h.get},
		{Method: http.MethodPut, Path: "/admin/exams/{id}", Handler: h.update},
		{Method: http.MethodDelete, Path: "/admin/exams/{id}", Handler: h.deactivate},
		{Method: http.MethodPost, Path: "/admin/exams/{id}/activate", Handler: h.activate},
		{Method: http.MethodPost, Path: "/admin/exams/{id}/restore", Handler: h.activate},
		{Method: http.MethodPost, Path: "/admin/exams/{id}/archive", Handler: h.deactivate},
	}
}

func principal(w http.ResponseWriter, r *http.Request) (coreauth.Principal, bool) {
	p, ok := coreauth.FromContext(r.Context())
	if !ok || p.UserID == uuid.Nil || p.OrganizationID == uuid.Nil {
		writeError(w, 401, "authentication required")
		return p, false
	}
	if p.Role != "owner" && p.Role != "admin" {
		writeError(w, 403, "insufficient permissions")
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
		writeError(w, 404, "exam not found")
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
func contextTimeout(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), 10*time.Second)
}
