package onboarding

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	server "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/server"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/jackc/pgx/v5/pgconn"
)

type bucket struct {
	count int
	until time.Time
}
type Handler struct {
	checkCSRF func(*http.Request) bool
	clientIP  func(*http.Request) string
	pool      pool.TransactionalPool
	mu        sync.Mutex
	attempts  map[string]bucket
	slots     chan struct{}
	origins   map[string]bool
}

func NewHandler(p pool.TransactionalPool) *Handler {
	return &Handler{pool: p, attempts: map[string]bucket{}, slots: make(chan struct{}, 4), origins: map[string]bool{}}
}
func (h *Handler) SetRequestSecurity(checkCSRF func(*http.Request) bool, clientIP func(*http.Request) string) {
	h.checkCSRF = checkCSRF
	h.clientIP = clientIP
}
func (h *Handler) SetCookieOrigins(origins []string) {
	for _, origin := range origins {
		if origin != "*" {
			h.origins[origin] = true
		}
	}
}
func (h *Handler) Routes() []server.Route {
	return []server.Route{
		{Method: "GET", Path: "/admin/onboarding/checklist", Handler: h.Checklist},
		{Method: "GET", Path: "/admin/onboarding/import-template.csv", Handler: h.Template},
		{Method: "POST", Path: "/admin/onboarding/import", Handler: h.Import},
		{Method: "GET", Path: "/admin/onboarding/invitations", Handler: h.ListInvitations},
		{Method: "POST", Path: "/admin/onboarding/invitations", Handler: h.CreateInvitation},
		{Method: "POST", Path: "/admin/onboarding/invitations/{id}/resend", Handler: h.RotateInvitation},
		{Method: "DELETE", Path: "/admin/onboarding/invitations/{id}", Handler: h.RevokeInvitation},
		{Method: "POST", Path: "/auth/invitations/inspect", Handler: h.InspectInvitation},
		{Method: "POST", Path: "/auth/invitations/accept", Handler: h.AcceptInvitation},
	}
}
func manager(r *http.Request) (coreauth.Principal, bool) {
	return adminapi.Principal(r)
}
func dbStatus(err error) int {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		if pg.Code == "23505" || pg.Code == "23514" && pg.ConstraintName == "organization_users_quota" {
			return 409
		}
		if pg.Code == "23514" || pg.Code == "23503" || pg.Code == "22001" {
			return 400
		}
	}
	return 503
}
func secret() (string, []byte, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(token))
	return token, sum[:], nil
}
func hashToken(token string) ([]byte, bool) {
	b, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(b) != 32 || base64.RawURLEncoding.EncodeToString(b) != token {
		return nil, false
	}
	sum := sha256.Sum256([]byte(token))
	return sum[:], true
}
func (h *Handler) publicAllowed(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") != "" {
		origin := r.Header.Get("Origin")
		u, err := url.Parse(origin)
		allowed := origin == "" && (r.Header.Get("Sec-Fetch-Site") == "same-origin" || r.Header.Get("Sec-Fetch-Site") == "none") || h.origins[origin] || err == nil && u.User == nil && u.Host == r.Host && (u.Scheme == "http" || u.Scheme == "https")
		if h.checkCSRF != nil {
			allowed = h.checkCSRF(r)
		} else {
			allowed = allowed && r.Header.Get("X-CSRF-Guard") == "1"
		}
		if !allowed {
			adminapi.Error(w, 403, "invalid request origin")
			return false
		}
	}
	// Peer address only: untrusted forwarding headers cannot bypass admission.
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		peer = r.RemoteAddr
	}
	if h.clientIP != nil {
		peer = h.clientIP(r)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	for key, b := range h.attempts {
		if !now.Before(b.until) {
			delete(h.attempts, key)
		}
	}
	b := h.attempts[peer]
	if b.until.IsZero() {
		b.until = now.Add(15 * time.Minute)
	}
	if b.count >= 30 || len(h.attempts) >= 10000 {
		adminapi.Error(w, 429, "too many attempts")
		return false
	}
	b.count++
	h.attempts[peer] = b
	select {
	case h.slots <- struct{}{}:
		return true
	default:
		adminapi.Error(w, 429, "too many attempts")
		return false
	}
}
func (h *Handler) ctx(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), h.pool.OpTimeout())
}
func (h *Handler) Checklist(w http.ResponseWriter, r *http.Request) {
	p, ok := manager(r)
	if !ok {
		adminapi.Error(w, 403, "forbidden")
		return
	}
	ctx, cancel := h.ctx(r)
	defer cancel()
	var subdivisions, people, courses, exams int
	err := h.pool.QueryRow(ctx, `SELECT
 (SELECT count(*) FROM lmsapp.subdivisions WHERE organization_id=$1 AND is_active AND archived_at IS NULL AND ($2::uuid[] IS NULL OR id=ANY($2))),
 (SELECT count(*) FROM lmsapp.users WHERE organization_id=$1 AND role='employee' AND archived_at IS NULL AND ($2::uuid[] IS NULL OR subdivision_id=ANY($2))),
 (SELECT count(*) FROM lmsapp.courses WHERE organization_id=$1 AND archived_at IS NULL AND ($2::uuid[] IS NULL OR EXISTS(SELECT 1 FROM lmsapp.course_subdivisions s WHERE s.course_id=courses.id AND s.subdivision_id=ANY($2)))),
 (SELECT count(*) FROM lmsapp.exams WHERE organization_id=$1 AND archived_at IS NULL AND ($2::uuid[] IS NULL OR EXISTS(SELECT 1 FROM lmsapp.exam_subdivisions s WHERE s.exam_id=exams.id AND s.subdivision_id=ANY($2))))`, p.OrganizationID, p.ScopeIDs()).Scan(&subdivisions, &people, &courses, &exams)
	if err != nil {
		adminapi.Error(w, 503, "service unavailable")
		return
	}
	steps := []map[string]any{{"id": "subdivisions", "title": "Добавьте подразделения", "done": subdivisions > 0, "count": subdivisions, "path": "/subdivisions"}, {"id": "people", "title": "Добавьте сотрудников", "done": people > 0, "count": people, "path": "/people"}, {"id": "courses", "title": "Подготовьте курс", "done": courses > 0, "count": courses, "path": "/courses"}, {"id": "exams", "title": "Подготовьте аттестацию", "done": exams > 0, "count": exams, "path": "/exams"}}
	completed := 0
	for _, step := range steps {
		if step["done"] == true {
			completed++
		}
	}
	adminapi.JSON(w, 200, map[string]any{"completed": completed, "total": len(steps), "steps": steps})
}
