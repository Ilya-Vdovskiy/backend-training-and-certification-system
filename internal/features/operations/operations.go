package operations

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/maintenance"
	server "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/server"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
)

type Handler struct {
	db          pool.TransactionalPool
	token       string
	exportSlots chan struct{}
}

func New(db pool.TransactionalPool, token string) *Handler {
	return &Handler{db: db, token: token, exportSlots: make(chan struct{}, 2)}
}
func (h *Handler) Routes() []server.Route {
	return []server.Route{
		{Method: "GET", Path: "/admin/organization/usage", Handler: h.usage},
		{Method: "GET", Path: "/admin/audit", Handler: h.audit},
		{Method: "GET", Path: "/admin/organization/export.zip", Handler: h.export},
		{Method: "GET", Path: "/admin/organization/deletion-request", Handler: h.deletionRequest},
		{Method: "POST", Path: "/admin/organization/deletion-request", Handler: h.requestDeletion},
		{Method: "DELETE", Path: "/admin/organization/deletion-request", Handler: h.cancelDeletion},
		{Method: "GET", Path: "/platform/audit", Handler: h.audit},
		{Method: "GET", Path: "/platform/alerts", Handler: h.alerts},
		{Method: "GET", Path: "/platform/organization-limits", Handler: h.allLimits},
		{Method: "PATCH", Path: "/platform/organizations/{id}/limits", Handler: h.updateLimits},
		{Method: "GET", Path: "/platform/deletion-requests", Handler: h.deletionRequests},
		{Method: "POST", Path: "/platform/deletion-requests/{id}/approve", Handler: h.approveDeletion},
		{Method: "GET", Path: "/internal/maintenance", Handler: h.maintenance},
		{Method: "POST", Path: "/internal/maintenance", Handler: h.maintenance},
		{Method: "POST", Path: "/internal/alerts", Handler: h.receiveAlerts},
	}
}
func owner(r *http.Request) (coreauth.Principal, bool) {
	p, ok := coreauth.FromContext(r.Context())
	return p, ok && p.Role == "owner" && p.ActorID == uuid.Nil
}
func platform(r *http.Request) (coreauth.Principal, bool) {
	p, ok := coreauth.FromContext(r.Context())
	return p, ok && p.Role == "super_admin" && p.ActorID == uuid.Nil
}
func (h *Handler) ctx(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), h.db.OpTimeout())
}
func databaseError(w http.ResponseWriter, err error) {
	if errors.Is(err, pool.ErrNoRows) {
		adminapi.Error(w, 404, "record not found")
	} else {
		adminapi.Error(w, 503, "service unavailable")
	}
}
func (h *Handler) maintenance(w http.ResponseWriter, r *http.Request) {
	if len(h.token) < 32 || subtle.ConstantTimeCompare([]byte(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")), []byte(h.token)) != 1 {
		adminapi.Error(w, 404, "not found")
		return
	}
	if r.Method == "GET" {
		adminapi.JSON(w, 200, maintenance.Default.Snapshot())
		return
	}
	var in struct {
		Action   string    `json:"action"`
		Duration int       `json:"duration_seconds"`
		LeaseID  uuid.UUID `json:"lease_id"`
		Reason   string    `json:"reason"`
	}
	if adminapi.Decode(r, &in) != nil {
		adminapi.Error(w, 400, "invalid request")
		return
	}
	switch in.Action {
	case "pause":
		if in.Duration < 30 || in.Duration > 1800 || len(in.Reason) > 100 {
			adminapi.Error(w, 400, "invalid lease duration or reason")
			return
		}
		state, ok := maintenance.Default.Pause(time.Duration(in.Duration)*time.Second, in.Reason)
		if !ok {
			adminapi.Error(w, 409, "maintenance already active")
			return
		}
		adminapi.JSON(w, 200, state)
	case "resume":
		if !maintenance.Default.Resume(in.LeaseID) {
			adminapi.Error(w, 409, "lease does not match")
			return
		}
		adminapi.JSON(w, 200, maintenance.Default.Snapshot())
	default:
		adminapi.Error(w, 400, "invalid action")
	}
}
