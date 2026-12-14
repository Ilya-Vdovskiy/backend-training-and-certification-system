package adminauth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"

	core_auth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/maintenance"
	core_http_server "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/server"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	core_postgres_pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

var ErrUnauthorized = errors.New("unauthorized")

const browserSessionTTL = 30 * 24 * time.Hour

// Training employees need the learning portal. Other non-active account states
// cannot sign in; an archived department also revokes its employees immediately.
const eligibleUser = `u.archived_at IS NULL AND
	(u.status='active' OR (u.role='employee' AND u.status='training')) AND
	(u.role<>'employee' OR EXISTS(SELECT 1 FROM lmsapp.subdivisions s
	 WHERE s.id=u.subdivision_id AND s.organization_id=u.organization_id
	 AND s.is_active AND s.archived_at IS NULL))`

type Handler struct {
	pool           core_postgres_pool.Pool
	key            []byte
	ttl            time.Duration
	dummyHash      []byte
	mu             sync.Mutex
	attempts       map[string]attempt
	verifySlots    chan struct{}
	trustedProxies []netip.Prefix
	cookieSecure   bool
	cookieOrigins  map[string]bool
}

type attempt struct {
	count int
	until time.Time
}

type claims struct {
	Session             uuid.UUID `json:"sid"`
	ActorSession        uuid.UUID `json:"actor_sid,omitempty"`
	Subject             uuid.UUID `json:"sub"`
	Expires             int64     `json:"exp"`
	PasswordDigest      string    `json:"pwd"`
	Role                string    `json:"role"`
	Revision            int64     `json:"rev"`
	Actor               uuid.UUID `json:"actor,omitempty"`
	ActorRevision       int64     `json:"actor_rev,omitempty"`
	ActorPasswordDigest string    `json:"actor_pwd,omitempty"`
}

func NewHandler(pool core_postgres_pool.Pool, key []byte, ttl time.Duration, trustedProxyCIDRs ...string) (*Handler, error) {
	if pool == nil || len(key) < 32 || ttl <= 0 || ttl > 24*time.Hour {
		return nil, fmt.Errorf("invalid admin auth configuration")
	}
	dummy, err := bcrypt.GenerateFromPassword([]byte("not-a-real-admin-password"), 12)
	if err != nil {
		return nil, fmt.Errorf("prepare auth verifier: %w", err)
	}
	h := &Handler{pool: pool, key: append([]byte(nil), key...), ttl: ttl, dummyHash: dummy, attempts: make(map[string]attempt), verifySlots: make(chan struct{}, 4), cookieSecure: true, cookieOrigins: make(map[string]bool)}
	for _, raw := range trustedProxyCIDRs {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid trusted proxy CIDR: %w", err)
		}
		h.trustedProxies = append(h.trustedProxies, prefix)
	}
	return h, nil
}

const SessionCookie = "lms_session"
const PlatformCookie = "lms_platform"
const CSRFHeader = "X-CSRF-Guard"

func (h *Handler) cookieName(name string) string {
	if h.cookieSecure {
		return "__Host-" + name
	}
	return name
}

// Configure cookies before serving requests. Secure must only be disabled for explicit local HTTP development.
func (h *Handler) SetCookieSecure(secure bool) { h.cookieSecure = secure }

func (h *Handler) SetCookieOrigins(origins []string) {
	h.cookieOrigins = make(map[string]bool, len(origins))
	for _, origin := range origins {
		origin = strings.TrimSpace(origin)
		if origin != "" && origin != "*" {
			h.cookieOrigins[origin] = true
		}
	}
}

func (h *Handler) CookieToken(r *http.Request) (string, bool) {
	c, err := r.Cookie(h.cookieName(SessionCookie))
	if err != nil || c.Value == "" {
		return "", false
	}
	return c.Value, true
}

func (h *Handler) originAllowed(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		site := r.Header.Get("Sec-Fetch-Site")
		return site == "" || site == "same-origin" || site == "none"
	}
	if h.cookieOrigins[origin] {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && u.User == nil && u.Host == r.Host && (u.Scheme == "https" || (!h.cookieSecure && u.Scheme == "http"))
}

func (h *Handler) CheckCSRF(r *http.Request) bool {
	return r.Header.Get(CSRFHeader) == "1" && h.originAllowed(r)
}

func (h *Handler) setCookie(w http.ResponseWriter, name, token string, age time.Duration) {
	http.SetCookie(w, &http.Cookie{Name: h.cookieName(name), Value: token, Path: "/", MaxAge: int(age.Seconds()), Expires: time.Now().Add(age), HttpOnly: true, Secure: h.cookieSecure, SameSite: http.SameSiteLaxMode})
}

func (h *Handler) clearCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{Name: h.cookieName(name), Path: "/", MaxAge: -1, Expires: time.Unix(0, 0), HttpOnly: true, Secure: h.cookieSecure, SameSite: http.SameSiteLaxMode})
}

func (h *Handler) Routes() []core_http_server.Route {
	return []core_http_server.Route{
		{Method: http.MethodPost, Path: "/auth/login", Handler: h.Login},
		{Method: http.MethodGet, Path: "/auth/me", Handler: h.Me},
		{Method: http.MethodPost, Path: "/auth/change-password", Handler: h.ChangePassword},
		{Method: http.MethodPost, Path: "/auth/change-login", Handler: h.ChangeLogin},
		{Method: http.MethodPost, Path: "/auth/logout", Handler: h.Logout},
		{Method: http.MethodGet, Path: "/auth/sessions", Handler: h.Sessions},
		{Method: http.MethodDelete, Path: "/auth/sessions/{id}", Handler: h.RevokeSession},
		{Method: http.MethodPost, Path: "/auth/sessions/revoke", Handler: h.RevokeSessions},
		{Method: http.MethodPost, Path: "/auth/return", Handler: h.ReturnToPlatform},
		{Method: http.MethodPost, Path: "/platform/organizations/{id}/impersonate", Handler: h.Impersonate},
	}
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	if (r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") != "") && !h.CheckCSRF(r) {
		adminapi.Error(w, http.StatusForbidden, "invalid request origin")
		return
	}
	var body struct {
		Login    string `json:"login"`
		Password string `json:"password"`
	}
	if err := adminapi.Decode(r, &body); err != nil {
		adminapi.Error(w, http.StatusBadRequest, "invalid request")
		return
	}
	body.Login = strings.ToLower(strings.TrimSpace(body.Login))
	if len(body.Login) < 3 || len(body.Login) > 100 || len(body.Password) == 0 || len(body.Password) > 1024 {
		adminapi.Error(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	addr := h.clientIP(r)
	if !h.admitLogin(addr, body.Login) {
		adminapi.Error(w, http.StatusTooManyRequests, "too many login attempts")
		return
	}
	succeeded := false
	defer func() { h.finishLogin(addr, body.Login, succeeded) }()

	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	var id uuid.UUID
	var role, hash string
	var revision int64
	err := h.pool.QueryRow(ctx, `SELECT u.id, u.role::text, a.password_hash, u.security_revision
		FROM lmsapp.auth_details a JOIN lmsapp.users u ON u.id=a.user_id
		JOIN lmsapp.organizations v ON v.id=u.organization_id
		WHERE lower(a.login)=lower($1) AND `+eligibleUser+` AND (u.role='super_admin' OR (v.is_active=true AND v.archived_at IS NULL))`, body.Login).
		Scan(&id, &role, &hash, &revision)
	if err != nil && !errors.Is(err, core_postgres_pool.ErrNoRows) {
		loginStorageUnavailable(w, r, "lookup_user", err)
		return
	}
	checkHash := []byte(hash)
	if err != nil {
		checkHash = h.dummyHash
	}
	valid := bcrypt.CompareHashAndPassword(checkHash, []byte(body.Password)) == nil
	if !valid || err != nil || !core_auth.CanAuthenticate(role) {
		adminapi.Error(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	browser := h.CheckCSRF(r)
	ttl := h.ttl
	if browser {
		ttl = browserSessionTTL
	}
	expires := time.Now().Add(ttl)
	token, err := h.issueSession(ctx, r, claims{Subject: id, Expires: expires.Unix(), PasswordDigest: passwordDigest(hash), Role: role, Revision: revision})
	if err != nil {
		loginStorageUnavailable(w, r, "issue_session", err)
		return
	}
	succeeded = true
	if browser {
		h.setCookie(w, SessionCookie, token, ttl)
		h.clearCookie(w, PlatformCookie)
		adminapi.JSON(w, http.StatusOK, map[string]any{"expires_in": int64(ttl.Seconds())})
		return
	}
	adminapi.JSON(w, http.StatusOK, map[string]any{"access_token": token, "token_type": "Bearer", "expires_in": int64(h.ttl.Seconds())})
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	_, hasCookie := h.CookieToken(r)
	_, platformCookieErr := r.Cookie(h.cookieName(PlatformCookie))
	if r.Header.Get("Authorization") == "" && (hasCookie || platformCookieErr == nil || r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") != "") && !h.CheckCSRF(r) {
		adminapi.Error(w, http.StatusForbidden, "invalid request origin")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	tokens := []string{}
	if token, ok := h.CookieToken(r); ok {
		tokens = append(tokens, token)
	}
	if cookie, err := r.Cookie(h.cookieName(PlatformCookie)); err == nil {
		tokens = append(tokens, cookie.Value)
	}
	if value := r.Header.Get("Authorization"); strings.HasPrefix(value, "Bearer ") {
		tokens = append(tokens, strings.TrimPrefix(value, "Bearer "))
	}
	for _, token := range tokens {
		if err := h.revokeToken(ctx, token); err != nil {
			adminapi.Error(w, 503, "could not revoke session")
			return
		}
	}
	h.clearCookie(w, SessionCookie)
	h.clearCookie(w, PlatformCookie)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	p, ok := core_auth.FromContext(r.Context())
	if !ok || !core_auth.CanAuthenticate(p.Role) {
		adminapi.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	var id, orgID uuid.UUID
	var subdivisionID *uuid.UUID
	var first, last, role, status, email, organizationName, timezone, login string
	err := h.pool.QueryRow(ctx, `SELECT u.id, u.organization_id, u.subdivision_id, u.first_name, u.last_name, u.role::text, u.status::text, COALESCE(u.email,''), o.name, COALESCE(s.timezone,'UTC'), a.login
		FROM lmsapp.users u JOIN lmsapp.organizations o ON o.id=u.organization_id
		JOIN lmsapp.auth_details a ON a.user_id=u.id
		LEFT JOIN lmsapp.organization_settings s ON s.organization_id=o.id
		WHERE u.id=$1 AND u.organization_id=$2 AND `+eligibleUser, p.UserID, p.OrganizationID).
		Scan(&id, &orgID, &subdivisionID, &first, &last, &role, &status, &email, &organizationName, &timezone, &login)
	if errors.Is(err, core_postgres_pool.ErrNoRows) {
		adminapi.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if err != nil {
		adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	scope := p.SubdivisionIDs
	if scope == nil {
		scope = []uuid.UUID{}
	}
	body := map[string]any{"id": id, "organization_id": orgID, "organization_name": organizationName, "subdivision_id": subdivisionID, "subdivision_ids": scope, "first_name": first, "last_name": last, "role": role, "status": status, "email": email, "login": login, "timezone": timezone, "must_change_password": p.MustChangePassword, "session_id": p.SessionID}
	if p.ActorID != uuid.Nil {
		var actorFirst, actorLast string
		if err := h.pool.QueryRow(ctx, `SELECT first_name,last_name FROM lmsapp.users WHERE id=$1 AND role='super_admin' AND status='active'`, p.ActorID).Scan(&actorFirst, &actorLast); err != nil {
			adminapi.Error(w, 503, "service unavailable")
			return
		}
		body["impersonator"] = map[string]any{"id": p.ActorID, "first_name": actorFirst, "last_name": actorLast}
	}
	adminapi.JSON(w, http.StatusOK, body)
}

func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	p, ok := core_auth.FromContext(r.Context())
	if !ok || !core_auth.CanAuthenticate(p.Role) {
		adminapi.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if p.ActorID != uuid.Nil {
		adminapi.Error(w, 403, "password changes require a direct session")
		return
	}
	var body struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if adminapi.Decode(r, &body) != nil || len(body.NewPassword) < 12 || len(body.NewPassword) > 72 || len(body.CurrentPassword) == 0 || len(body.CurrentPassword) > 1024 || body.CurrentPassword == body.NewPassword {
		adminapi.Error(w, http.StatusBadRequest, "invalid request")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	var oldHash string
	err := h.pool.QueryRow(ctx, `SELECT a.password_hash FROM lmsapp.auth_details a JOIN lmsapp.users u ON u.id=a.user_id
		WHERE u.id=$1 AND u.organization_id=$2 AND `+eligibleUser, p.UserID, p.OrganizationID).Scan(&oldHash)
	if errors.Is(err, core_postgres_pool.ErrNoRows) {
		adminapi.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if err != nil {
		adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(oldHash), []byte(body.CurrentPassword)) != nil {
		adminapi.Error(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(body.NewPassword), 12)
	if err != nil {
		adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	tag, err := h.pool.Exec(ctx, `WITH locked_user AS MATERIALIZED (SELECT u.id FROM lmsapp.users u WHERE u.id=$1 AND u.organization_id=$4 AND `+eligibleUser+` FOR UPDATE)
 UPDATE lmsapp.auth_details a SET password_hash=$3,must_change_password=false FROM locked_user u WHERE a.user_id=u.id AND a.password_hash=$2`, p.UserID, oldHash, string(newHash), p.OrganizationID)
	if err != nil {
		adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	if tag.RowsAffected() != 1 {
		adminapi.Error(w, http.StatusConflict, "password changed concurrently")
		return
	}
	h.clearCookie(w, SessionCookie)
	h.clearCookie(w, PlatformCookie)
	w.WriteHeader(http.StatusNoContent)
}

func passwordDigest(hash string) string {
	sum := sha256.Sum256([]byte(hash))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func (h *Handler) sign(c claims) (string, error) {
	b, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(b)
	message := "v2." + payload
	mac := hmac.New(sha256.New, h.key)
	_, _ = mac.Write([]byte(message))
	return message + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

// VerifyToken validates the signature, expiry, and current account state on every request.
func (h *Handler) VerifyToken(ctx context.Context, token string) (core_auth.Principal, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] != "v2" || len(token) > 4096 {
		return core_auth.Principal{}, ErrUnauthorized
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return core_auth.Principal{}, ErrUnauthorized
	}
	mac := hmac.New(sha256.New, h.key)
	_, _ = mac.Write([]byte(parts[0] + "." + parts[1]))
	if !hmac.Equal(signature, mac.Sum(nil)) {
		return core_auth.Principal{}, ErrUnauthorized
	}
	b, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return core_auth.Principal{}, ErrUnauthorized
	}
	var c claims
	now := time.Now()
	if json.Unmarshal(b, &c) != nil || c.Subject == uuid.Nil || c.Session == uuid.Nil || c.Expires <= now.Unix() || c.Expires > now.Add(browserSessionTTL).Unix() {
		return core_auth.Principal{}, ErrUnauthorized
	}
	ctx, cancel := context.WithTimeout(ctx, h.pool.OpTimeout())
	defer cancel()
	var orgID uuid.UUID
	var role, hash string
	var revision int64
	err = h.pool.QueryRow(ctx, `SELECT u.organization_id, u.role::text, a.password_hash, u.security_revision
		FROM lmsapp.users u JOIN lmsapp.auth_details a ON a.user_id=u.id
		JOIN lmsapp.organizations v ON v.id=u.organization_id
		WHERE u.id=$1 AND `+eligibleUser+` AND (u.role='super_admin' OR (v.is_active=true AND v.archived_at IS NULL))`, c.Subject).
		Scan(&orgID, &role, &hash, &revision)
	if err != nil {
		return core_auth.Principal{}, verifyStorageError(err)
	}
	if !core_auth.CanAuthenticate(role) || role != c.Role || revision != c.Revision || !hmac.Equal([]byte(c.PasswordDigest), []byte(passwordDigest(hash))) {
		return core_auth.Principal{}, ErrUnauthorized
	}
	mustChange, actorSession, err := h.verifySession(ctx, c, token)
	if err != nil {
		return core_auth.Principal{}, verifyStorageError(err)
	}
	if c.Actor == uuid.Nil && actorSession != nil || c.Actor != uuid.Nil && (actorSession == nil || *actorSession != c.ActorSession) {
		return core_auth.Principal{}, ErrUnauthorized
	}
	p := core_auth.Principal{SessionID: c.Session, ActorSessionID: c.ActorSession, MustChangePassword: mustChange, UserID: c.Subject, OrganizationID: orgID, Role: role, ActorID: c.Actor}
	if c.Actor != uuid.Nil {
		var actorOrg uuid.UUID
		var actorRole, actorHash string
		var actorRevision int64
		err := h.pool.QueryRow(ctx, `SELECT u.organization_id,u.role::text,a.password_hash,u.security_revision FROM lmsapp.users u JOIN lmsapp.auth_details a ON a.user_id=u.id JOIN lmsapp.user_sessions ss ON ss.user_id=u.id AND ss.id=$2 AND ss.revoked_at IS NULL AND ss.expires_at>now() AND ss.security_revision=u.security_revision AND ss.actor_session_id IS NULL WHERE u.id=$1 AND u.status='active' AND u.archived_at IS NULL`, c.Actor, c.ActorSession).Scan(&actorOrg, &actorRole, &actorHash, &actorRevision)
		if err != nil {
			return core_auth.Principal{}, verifyStorageError(err)
		}
		if actorRole != "super_admin" || role != "owner" || actorRevision != c.ActorRevision || !hmac.Equal([]byte(c.ActorPasswordDigest), []byte(passwordDigest(actorHash))) {
			return core_auth.Principal{}, ErrUnauthorized
		}
	}
	if role == "admin" {
		if err := h.pool.QueryRow(ctx, `SELECT ARRAY(SELECT a.subdivision_id FROM lmsapp.admin_subdivisions a JOIN lmsapp.subdivisions s ON s.id=a.subdivision_id AND s.organization_id=a.organization_id WHERE a.user_id=$1 AND a.organization_id=$2 AND s.is_active AND s.archived_at IS NULL ORDER BY a.subdivision_id)`, c.Subject, orgID).Scan(&p.SubdivisionIDs); err != nil {
			return core_auth.Principal{}, verifyStorageError(err)
		}
	}
	if role == "employee" {
		if err := h.pool.QueryRow(ctx, `SELECT ARRAY(SELECT s.id FROM lmsapp.users u JOIN lmsapp.subdivisions s ON s.id=u.subdivision_id AND s.organization_id=u.organization_id WHERE u.id=$1 AND u.organization_id=$2 AND s.is_active AND s.archived_at IS NULL)`, c.Subject, orgID).Scan(&p.SubdivisionIDs); err != nil {
			return core_auth.Principal{}, verifyStorageError(err)
		}
		if len(p.SubdivisionIDs) != 1 {
			return core_auth.Principal{}, ErrUnauthorized
		}
	}
	return p, nil
}

func verifyStorageError(err error) error {
	if errors.Is(err, core_postgres_pool.ErrNoRows) {
		return ErrUnauthorized
	}
	return core_auth.ErrStorageUnavailable
}

// Session verification stays read-only while snapshot capture holds the write lease.
func (h *Handler) verifySession(ctx context.Context, c claims, token string) (bool, *uuid.UUID, error) {
	query := `WITH valid_session AS MATERIALIZED (
 SELECT s.id,a.must_change_password,s.actor_session_id FROM lmsapp.user_sessions s JOIN lmsapp.auth_details a ON a.user_id=s.user_id
 WHERE s.id=$1 AND s.user_id=$2 AND s.token_hash=$3 AND s.security_revision=$4 AND s.revoked_at IS NULL AND s.expires_at>now()
 )`
	if release, ok := maintenance.Default.Enter(); ok {
		defer release()
		query += `, touched AS (
 UPDATE lmsapp.user_sessions s SET last_seen_at=now() FROM valid_session v
 WHERE s.id=v.id AND s.revoked_at IS NULL AND s.last_seen_at<now()-interval '1 minute' RETURNING s.id
 )`
	}
	var mustChange bool
	var actorSession *uuid.UUID
	err := h.pool.QueryRow(ctx, query+` SELECT must_change_password,actor_session_id FROM valid_session`, c.Session, c.Subject, tokenHash(token), c.Revision).Scan(&mustChange, &actorSession)
	return mustChange, actorSession, err
}

// ClientIP applies the configured trusted-proxy policy to public endpoint rate limits.
func (h *Handler) ClientIP(r *http.Request) string { return h.clientIP(r) }

func (h *Handler) clientIP(r *http.Request) string {
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		peer = r.RemoteAddr
	}
	peerAddr, err := netip.ParseAddr(peer)
	if err != nil {
		return peer
	}
	for _, trusted := range h.trustedProxies {
		if trusted.Contains(peerAddr) {
			// The trusted proxy must overwrite X-Real-IP; arbitrary forwarded headers are ignored.
			if client, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get("X-Real-IP"))); err == nil {
				return client.String()
			}
			break
		}
	}
	return peerAddr.String()
}

// Reserve both buckets and a verification slot before database or bcrypt work.
// This also bounds concurrent attempts that arrive before any failure is recorded.
func (h *Handler) admitLogin(addr, login string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	if len(h.attempts) >= 10000 {
		for k, a := range h.attempts {
			if !now.Before(a.until) {
				delete(h.attempts, k)
			}
		}
		if len(h.attempts) >= 10000 {
			return false
		}
	}
	ipKey, accountKey := "ip\x00"+addr, "account\x00"+addr+"\x00"+login
	ip, account := h.attempts[ipKey], h.attempts[accountKey]
	if !now.Before(ip.until) {
		ip = attempt{until: now.Add(15 * time.Minute)}
	}
	if !now.Before(account.until) {
		account = attempt{until: now.Add(15 * time.Minute)}
	}
	if ip.count >= 30 || account.count >= 5 {
		return false
	}
	select {
	case h.verifySlots <- struct{}{}:
	default:
		return false
	}
	ip.count++
	account.count++
	h.attempts[ipKey] = ip
	h.attempts[accountKey] = account
	return true
}

func (h *Handler) finishLogin(addr, login string, succeeded bool) {
	<-h.verifySlots
	if !succeeded {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	ipKey, accountKey := "ip\x00"+addr, "account\x00"+addr+"\x00"+login
	delete(h.attempts, accountKey)
	if ip := h.attempts[ipKey]; ip.count > 0 {
		ip.count--
		h.attempts[ipKey] = ip
	}
}
