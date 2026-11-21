package operations

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/maintenance"
	response "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/response"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	"github.com/google/uuid"
)

// Audit records field names, never passwords, invitation tokens, contact values,
// course bodies or uploaded bytes. A durable start event precedes each mutation;
// if it cannot be written the business mutation is not executed.
func (h *Handler) Audit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := coreauth.FromContext(r.Context())
		if !ok || r.Method == "GET" || r.Method == "HEAD" || r.Method == "OPTIONS" {
			next.ServeHTTP(w, r)
			return
		}
		release, ok := maintenance.Default.Enter()
		if !ok {
			w.Header().Set("Retry-After", "30")
			adminapi.Error(w, 503, "maintenance in progress; retry shortly")
			return
		}
		defer release()
		fields := []string{}
		if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") && r.Body != nil {
			data, err := io.ReadAll(io.LimitReader(r.Body, (1<<20)+1))
			if err != nil || len(data) > 1<<20 {
				adminapi.Error(w, 413, "request too large")
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(data))
			var object map[string]json.RawMessage
			if json.Unmarshal(data, &object) == nil {
				for key := range object {
					if len(key) <= 80 {
						fields = append(fields, key)
					}
				}
				sort.Strings(fields)
			}
		}
		rid, err := uuid.Parse(r.Header.Get("X-Request-ID"))
		if err != nil {
			rid = uuid.New()
		}
		actor := p.UserID
		if p.ActorID != uuid.Nil {
			actor = p.ActorID
		}
		encoded, _ := json.Marshal(fields)
		path := r.URL.Path
		if len(path) > 300 {
			path = path[:300]
		}
		action := r.Method + " " + auditAction(path)
		if len(action) > 80 {
			action = action[:80]
		}
		ctx, cancel := h.ctx(r)
		_, err = h.db.Exec(ctx, `INSERT INTO lmsapp.audit_events(organization_id,actor_id,effective_user_id,request_id,event_type,action,method,route,changed_fields) VALUES($1,$2,$3,$4,'started',$5,$6,$7,$8)`, p.OrganizationID, actor, p.UserID, rid, action, r.Method, path, encoded)
		cancel()
		if err != nil {
			adminapi.Error(w, 503, "audit storage unavailable")
			return
		}
		rw := response.NewResponseWriter(w)
		next.ServeHTTP(rw, r)
		ctx, cancel = context.WithTimeout(context.Background(), h.db.OpTimeout())
		defer cancel()
		_, _ = h.db.Exec(ctx, `INSERT INTO lmsapp.audit_events(organization_id,actor_id,effective_user_id,request_id,event_type,action,method,route,status_code,changed_fields) SELECT CASE WHEN EXISTS(SELECT 1 FROM lmsapp.organizations WHERE id=$1) THEN $1::uuid END,$2,$3,$4,'finished',$5,$6,$7,$8,$9`, p.OrganizationID, actor, p.UserID, rid, action, r.Method, path, rw.GetStatusCode(), encoded)
	})
}
func auditAction(path string) string {
	parts := strings.Split(strings.TrimPrefix(path, "/api/v1/"), "/")
	for i, p := range parts {
		if _, e := uuid.Parse(p); e == nil {
			parts[i] = "{id}"
		}
	}
	return strings.Join(parts, "/")
}

type AuditEvent struct {
	ID              uuid.UUID       `json:"id"`
	OrganizationID  *uuid.UUID      `json:"organization_id"`
	ActorID         uuid.UUID       `json:"actor_id"`
	EffectiveUserID uuid.UUID       `json:"effective_user_id"`
	RequestID       uuid.UUID       `json:"request_id"`
	EventType       string          `json:"event_type"`
	Action          string          `json:"action"`
	Method          string          `json:"method"`
	Route           string          `json:"route"`
	StatusCode      *int            `json:"status_code"`
	ChangedFields   json.RawMessage `json:"changed_fields"`
	CreatedAt       time.Time       `json:"created_at"`
}

func (h *Handler) audit(w http.ResponseWriter, r *http.Request) {
	p, ok := coreauth.FromContext(r.Context())
	if !ok || (p.Role != "owner" && p.Role != "admin" && p.Role != "super_admin") {
		adminapi.Error(w, 403, "insufficient permissions")
		return
	}
	if strings.Contains(r.URL.Path, "/platform/") && p.Role != "super_admin" || !strings.Contains(r.URL.Path, "/platform/") && p.Role == "super_admin" {
		adminapi.Error(w, 403, "insufficient permissions")
		return
	}
	limit, offset, err := adminapi.Page(r)
	if err != nil {
		adminapi.Error(w, 400, "invalid pagination")
		return
	}
	ctx, cancel := h.ctx(r)
	defer cancel()
	var org *uuid.UUID
	if p.Role != "super_admin" {
		org = &p.OrganizationID
	}
	const where = ` WHERE ($1::uuid IS NULL OR organization_id=$1) AND ($2::uuid IS NULL OR actor_id=$2 OR effective_user_id=$2)`
	var actor *uuid.UUID
	if p.Role == "admin" {
		actor = &p.UserID
	}
	var total int
	if err = h.db.QueryRow(ctx, `SELECT count(*) FROM lmsapp.audit_events`+where, org, actor).Scan(&total); err != nil {
		databaseError(w, err)
		return
	}
	rows, err := h.db.Query(ctx, `SELECT id,organization_id,actor_id,effective_user_id,request_id,event_type,action,method,route,status_code,changed_fields,created_at FROM lmsapp.audit_events`+where+` ORDER BY created_at DESC,id LIMIT $3 OFFSET $4`, org, actor, limit, offset)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	items := []AuditEvent{}
	for rows.Next() {
		var v AuditEvent
		if err = rows.Scan(&v.ID, &v.OrganizationID, &v.ActorID, &v.EffectiveUserID, &v.RequestID, &v.EventType, &v.Action, &v.Method, &v.Route, &v.StatusCode, &v.ChangedFields, &v.CreatedAt); err != nil {
			databaseError(w, err)
			return
		}
		items = append(items, v)
	}
	if rows.Err() != nil {
		databaseError(w, rows.Err())
		return
	}
	adminapi.JSON(w, 200, map[string]any{"items": items, "total": total, "limit": limit, "offset": offset})
}
