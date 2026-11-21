package learning

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	server "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/server"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

var errInvalid = errors.New("invalid input")
var errConflict = errors.New("state conflict")
var errForbidden = errors.New("access denied")

type Handler struct {
	db         pool.TransactionalPool
	sweepAfter uuid.UUID
}

func New(db pool.TransactionalPool) *Handler { return &Handler{db: db} }
func (h *Handler) Routes() []server.Route {
	return []server.Route{
		{Method: "GET", Path: "/employee/dashboard", Handler: h.dashboard},
		{Method: "GET", Path: "/employee/courses", Handler: h.courses},
		{Method: "GET", Path: "/employee/courses/{id}", Handler: h.course},
		{Method: "POST", Path: "/employee/courses/{id}/start", Handler: h.startCourse},
		{Method: "POST", Path: "/employee/courses/{id}/blocks/{block_id}/complete", Handler: h.completeBlock},
		{Method: "GET", Path: "/employee/exams", Handler: h.exams},
		{Method: "GET", Path: "/employee/exams/{id}", Handler: h.exam},
		{Method: "POST", Path: "/employee/exams/{id}/attempts", Handler: h.startAttempt},
		{Method: "GET", Path: "/employee/attempts/{id}", Handler: h.attempt},
		{Method: "PUT", Path: "/employee/attempts/{id}/answers", Handler: h.saveAnswers},
		{Method: "POST", Path: "/employee/attempts/{id}/submit", Handler: h.submitAttempt},
		{Method: "GET", Path: "/employee/results", Handler: h.results},
		{Method: "GET", Path: "/employee/collections", Handler: h.collections},
		{Method: "GET", Path: "/employee/collections/{id}", Handler: h.collection},
		{Method: "POST", Path: "/employee/collections/{id}/acknowledge", Handler: h.acknowledge},
		{Method: "GET", Path: "/employee/collections/{id}/versions", Handler: h.acknowledgedVersions},
		{Method: "GET", Path: "/employee/collections/{id}/items", Handler: h.items},
		{Method: "GET", Path: "/employee/collections/{id}/items/{item_id}", Handler: h.item},
		{Method: "GET", Path: "/employee/profile", Handler: h.profile},
		{Method: "PATCH", Path: "/employee/profile", Handler: h.patchProfile},
		{Method: "GET", Path: "/employee/notifications", Handler: h.notifications},
		{Method: "POST", Path: "/employee/notifications/{id}/read", Handler: h.readNotification},
		{Method: "POST", Path: "/employee/notifications/read-all", Handler: h.readNotifications},
		{Method: "GET", Path: "/employee/media/{id}/content", Handler: h.mediaContent},
		{Method: "GET", Path: "/admin/learning/reviews", Handler: h.reviews},
		{Method: "GET", Path: "/admin/learning/attempts/{id}", Handler: h.review},
		{Method: "POST", Path: "/admin/learning/attempts/{id}/grade", Handler: h.grade},
	}
}
func principal(w http.ResponseWriter, r *http.Request) (coreauth.Principal, bool) {
	p, ok := coreauth.FromContext(r.Context())
	if !ok || p.UserID == uuid.Nil || p.OrganizationID == uuid.Nil {
		adminapi.Error(w, 401, "authentication required")
		return p, false
	}
	if p.Role != "employee" || p.ActorID != uuid.Nil || len(p.SubdivisionIDs) != 1 {
		adminapi.Error(w, 403, "employee access required")
		return p, false
	}
	return p, true
}
func (h *Handler) requestContext(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), h.db.OpTimeout())
}
func idParam(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil || id == uuid.Nil {
		adminapi.Error(w, 400, "invalid "+name)
		return uuid.Nil, false
	}
	return id, true
}
func respond(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, pool.ErrNoRows):
		adminapi.Error(w, 404, "resource not found")
	case errors.Is(err, errInvalid):
		adminapi.Error(w, 400, err.Error())
	case errors.Is(err, errConflict):
		adminapi.Error(w, 409, err.Error())
	case errors.Is(err, errForbidden):
		adminapi.Error(w, 403, "access denied")
	default:
		var pg *pgconn.PgError
		if errors.As(err, &pg) && (pg.Code == "23505" || pg.Code == "23503") {
			adminapi.Error(w, 409, "resource changed concurrently")
			return
		}
		slog.Error("employee learning operation failed", "error", err)
		adminapi.Error(w, 500, "internal server error")
	}
}

type page struct{ Number, Size, Offset int }

func pagination(r *http.Request) (page, error) {
	p := page{Number: 1, Size: 20}
	for key, target := range map[string]*int{"page": &p.Number, "page_size": &p.Size} {
		if raw := r.URL.Query().Get(key); raw != "" {
			n, e := strconv.Atoi(raw)
			if e != nil || n < 1 || key == "page_size" && n > 100 || key == "page" && n > 50000 {
				return p, errInvalid
			}
			*target = n
		}
	}
	p.Offset = (p.Number - 1) * p.Size
	return p, nil
}
func search(r *http.Request) (string, error) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(q)) > 100 {
		return "", errInvalid
	}
	return q, nil
}
func listJSON(w http.ResponseWriter, items any, total int, p page) {
	adminapi.JSON(w, 200, map[string]any{"items": items, "total": total, "page": p.Number, "page_size": p.Size})
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := adminapi.Decode(r, v); err != nil {
		adminapi.Error(w, 400, "invalid JSON body")
		return false
	}
	return true
}

type queryer interface {
	Query(context.Context, string, ...any) (pool.Rows, error)
	QueryRow(context.Context, string, ...any) pool.Row
}

func invalid(message string) error  { return fmt.Errorf("%s: %w", message, errInvalid) }
func conflict(message string) error { return fmt.Errorf("%s: %w", message, errConflict) }
