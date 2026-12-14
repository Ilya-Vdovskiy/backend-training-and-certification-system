package adminauth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	core_auth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	core_postgres_pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type tokenPool struct {
	mu       sync.Mutex
	sessions map[uuid.UUID]*testSession

	org              uuid.UUID
	role             string
	hash             string
	updatedAt        time.Time
	securityRevision int64
	missing          bool
	scope            []uuid.UUID
	actorID          uuid.UUID
	actor            *tokenPool
}

func TestBrowserLoginSetsHttpOnlySessionAndLogoutClearsIt(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("long-test-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	p := &tokenPool{org: uuid.New(), role: "owner", hash: string(hash), updatedAt: time.Now().UTC()}
	h, err := NewHandler(p, []byte(strings.Repeat("k", 32)), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	h.SetCookieSecure(false)
	r := httptest.NewRequest("POST", "http://example.com/api/v1/auth/login", strings.NewReader(`{"login":"owner","password":"long-test-password"}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://example.com")
	r.Header.Set(CSRFHeader, "1")
	w := httptest.NewRecorder()
	h.Login(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("login status %d: %s", w.Code, w.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if _, exposed := body["access_token"]; exposed {
		t.Fatal("browser login exposed bearer token")
	}
	var sessionCookie *http.Cookie
	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == SessionCookie {
			sessionCookie = cookie
		}
	}
	if sessionCookie == nil || !sessionCookie.HttpOnly || sessionCookie.SameSite != http.SameSiteLaxMode || sessionCookie.Value == "" {
		t.Fatal("browser session cookie missing required properties")
	}
	if sessionCookie.MaxAge != 2592000 || body["expires_in"] != float64(sessionCookie.MaxAge) {
		t.Fatal("browser session must persist for 30 days")
	}
	if _, err := h.VerifyToken(context.Background(), sessionCookie.Value); err != nil {
		t.Fatalf("session cookie did not contain a valid session: %v", err)
	}
	logout := httptest.NewRequest("POST", "http://example.com/api/v1/auth/logout", nil)
	logout.AddCookie(sessionCookie)
	logout.Header.Set("Origin", "http://example.com")
	logout.Header.Set(CSRFHeader, "1")
	w = httptest.NewRecorder()
	h.Logout(w, logout)
	if w.Code != http.StatusNoContent || len(w.Result().Cookies()) != 2 {
		t.Fatal("logout did not clear both session cookies")
	}
	for _, cookie := range w.Result().Cookies() {
		if cookie.MaxAge >= 0 {
			t.Fatalf("cookie %q was not expired", cookie.Name)
		}
	}
	csrfLogin := httptest.NewRequest("POST", "http://example.com/api/v1/auth/login", strings.NewReader(`{"login":"owner","password":"long-test-password"}`))
	csrfLogin.Header.Set("Content-Type", "application/json")
	csrfLogin.Header.Set("Origin", "http://evil.example")
	w = httptest.NewRecorder()
	h.Login(w, csrfLogin)
	if w.Code != http.StatusForbidden || len(w.Result().Cookies()) != 0 {
		t.Fatal("cross-origin login was accepted")
	}
	csrfLogout := httptest.NewRequest("POST", "http://example.com/api/v1/auth/logout", nil)
	csrfLogout.Header.Set("Origin", "http://evil.example")
	w = httptest.NewRecorder()
	h.Logout(w, csrfLogout)
	if w.Code != http.StatusForbidden || len(w.Result().Cookies()) != 0 {
		t.Fatal("cross-origin logout was accepted")
	}
	platformOnlyLogout := httptest.NewRequest("POST", "http://example.com/api/v1/auth/logout", nil)
	platformOnlyLogout.AddCookie(&http.Cookie{Name: PlatformCookie, Value: "original-session"})
	w = httptest.NewRecorder()
	h.Logout(w, platformOnlyLogout)
	if w.Code != http.StatusForbidden || len(w.Result().Cookies()) != 0 {
		t.Fatal("logout with only the platform cookie bypassed CSRF protection")
	}
	apiLogin := httptest.NewRequest("POST", "http://example.com/api/v1/auth/login", strings.NewReader(`{"login":"owner","password":"long-test-password"}`))
	apiLogin.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	h.Login(w, apiLogin)
	if w.Code != http.StatusOK || len(w.Result().Cookies()) != 0 {
		t.Fatal("legacy API login did not retain bearer-only behavior")
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body["access_token"] == nil || body["expires_in"] != float64(time.Hour.Seconds()) {
		t.Fatal("legacy API login did not return a bearer token")
	}
}

func TestCookieOriginAndHostOnlyProductionAttributes(t *testing.T) {
	h, err := NewHandler(&tokenPool{}, []byte(strings.Repeat("k", 32)), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	h.SetCookieOrigins([]string{"http://127.0.0.1:5173"})
	r := httptest.NewRequest("POST", "http://127.0.0.1:8080/api/v1/admin/settings", nil)
	r.Header.Set(CSRFHeader, "1")
	r.Header.Set("Origin", "http://127.0.0.1:5173")
	if !h.CheckCSRF(r) {
		t.Fatal("configured Vite origin was rejected when proxy host or port differed")
	}
	r.Header.Set("Origin", "https://evil.example")
	if h.CheckCSRF(r) {
		t.Fatal("untrusted origin was accepted")
	}
	r.Header.Del("Origin")
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	if h.CheckCSRF(r) {
		t.Fatal("cross-site browser request without Origin was accepted")
	}
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	if !h.CheckCSRF(r) {
		t.Fatal("same-origin browser request without Origin was rejected")
	}
	w := httptest.NewRecorder()
	h.setCookie(w, SessionCookie, "test-token", time.Hour)
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != "__Host-lms_session" || !cookies[0].Secure || !cookies[0].HttpOnly || cookies[0].Path != "/" || cookies[0].Domain != "" || cookies[0].SameSite != http.SameSiteLaxMode {
		t.Fatalf("production session cookie lacks host-only attributes: %+v", cookies)
	}
}

func TestReturnToPlatformUsesOriginalSessionAfterDelegatedRevocation(t *testing.T) {
	p := &tokenPool{org: uuid.New(), role: "super_admin", hash: "operator-hash", updatedAt: time.Now().UTC().Truncate(time.Microsecond)}
	h, err := NewHandler(p, []byte(strings.Repeat("k", 32)), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	h.SetCookieSecure(false)
	original, err := issueTestSession(h, claims{Subject: uuid.New(), Expires: time.Now().Add(time.Hour).Unix(), PasswordDigest: passwordDigest(p.hash), Role: p.role, Revision: p.currentRevision()})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "http://example.com/api/v1/auth/return", nil)
	r.AddCookie(&http.Cookie{Name: PlatformCookie, Value: original})
	r.AddCookie(&http.Cookie{Name: SessionCookie, Value: "revoked-delegated-session"})
	r.Header.Set("Origin", "http://example.com")
	r.Header.Set(CSRFHeader, "1")
	w := httptest.NewRecorder()
	h.ReturnToPlatform(w, r)
	if w.Code != http.StatusNoContent {
		t.Fatalf("return status = %d: %s", w.Code, w.Body.String())
	}
	var restored, cleared bool
	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == SessionCookie && cookie.Value == original {
			restored = true
		}
		if cookie.Name == PlatformCookie && cookie.MaxAge < 0 {
			cleared = true
		}
	}
	if !restored || !cleared {
		t.Fatal("original platform session was not restored and delegated cookie cleared")
	}
}

func (p *tokenPool) currentRevision() int64 {
	if p.securityRevision == 0 {
		return 1
	}
	return p.securityRevision
}

type testSession struct {
	id, userID uuid.UUID
	hash       []byte
	revision   int64
	actor      *uuid.UUID
	expires    time.Time
	revoked    bool
}
type tokenRow struct {
	pool *tokenPool
	sql  string
	args []any
}

func issueTestSession(h *Handler, c claims) (string, error) {
	if c.Actor != uuid.Nil && c.ActorSession == uuid.Nil {
		c.ActorSession = uuid.New()
		h.pool.(*tokenPool).sessions = map[uuid.UUID]*testSession{c.ActorSession: {id: c.ActorSession, userID: c.Actor, revision: c.ActorRevision, expires: time.Now().Add(time.Hour)}}
	}
	return h.issueSession(context.Background(), httptest.NewRequest("POST", "/auth/login", nil), c)
}

func (r tokenRow) Scan(dst ...any) error {
	if r.pool.missing {
		return core_postgres_pool.ErrNoRows
	}
	if strings.Contains(r.sql, "WITH valid_session") {
		r.pool.mu.Lock()
		defer r.pool.mu.Unlock()
		ss := r.pool.sessions[r.args[0].(uuid.UUID)]
		if ss == nil || ss.revoked || !ss.expires.After(time.Now()) || !bytes.Equal(ss.hash, r.args[2].([]byte)) || ss.revision != r.args[3].(int64) {
			return core_postgres_pool.ErrNoRows
		}
		*dst[0].(*bool) = false
		*dst[1].(**uuid.UUID) = ss.actor
		return nil
	}
	if len(dst) == 1 {
		if out, ok := dst[0].(*time.Time); ok {
			ss := r.pool.sessions[r.args[0].(uuid.UUID)]
			if ss == nil || ss.revoked {
				return core_postgres_pool.ErrNoRows
			}
			*out = ss.expires
			return nil
		}
	}
	if len(dst) == 1 {
		*dst[0].(*[]uuid.UUID) = append([]uuid.UUID{}, r.pool.scope...)
		return nil
	}
	*dst[0].(*uuid.UUID) = r.pool.org
	*dst[1].(*string) = r.pool.role
	*dst[2].(*string) = r.pool.hash
	*dst[3].(*int64) = r.pool.currentRevision()
	return nil
}
func (p *tokenPool) QueryRow(_ context.Context, sql string, args ...any) core_postgres_pool.Row {
	if len(args) > 0 && args[0] == p.actorID && p.actor != nil {
		if strings.Contains(sql, "JOIN lmsapp.user_sessions ss") {
			p.mu.Lock()
			ss := p.sessions[args[1].(uuid.UUID)]
			valid := ss != nil && !ss.revoked && ss.expires.After(time.Now()) && ss.revision == p.actor.currentRevision()
			p.mu.Unlock()
			if !valid {
				return tokenRow{pool: &tokenPool{missing: true}}
			}
		}
		return tokenRow{pool: p.actor, sql: sql, args: args}
	}
	return tokenRow{pool: p, sql: sql, args: args}
}

type metadataRows struct {
	values [][]any
	index  int
}

func (r *metadataRows) Close()     {}
func (r *metadataRows) Err() error { return nil }
func (r *metadataRows) Next() bool { r.index++; return r.index < len(r.values) }
func (r *metadataRows) Scan(dst ...any) error {
	v := r.values[r.index]
	*dst[0].(*uuid.UUID) = v[0].(uuid.UUID)
	*dst[1].(*string) = v[1].(string)
	*dst[2].(*time.Time) = v[2].(time.Time)
	*dst[3].(*time.Time) = v[3].(time.Time)
	*dst[4].(*time.Time) = v[4].(time.Time)
	*dst[5].(*bool) = v[5].(bool)
	return nil
}
func (p *tokenPool) Query(_ context.Context, _ string, args ...any) (core_postgres_pool.Rows, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	r := &metadataRows{index: -1}
	for _, ss := range p.sessions {
		if ss.userID == args[0].(uuid.UUID) && !ss.revoked && ss.expires.After(time.Now()) {
			r.values = append(r.values, []any{ss.id, "Browser", time.Now(), time.Now(), ss.expires, ss.actor != nil})
		}
	}
	return r, nil
}

type testTag int64

func (t testTag) RowsAffected() int64 { return int64(t) }
func (p *tokenPool) Exec(_ context.Context, sql string, args ...any) (core_postgres_pool.CommandTag, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.sessions == nil {
		p.sessions = map[uuid.UUID]*testSession{}
	}
	if strings.HasPrefix(sql, "INSERT INTO lmsapp.user_sessions") {
		if args[3].(int64) != p.currentRevision() {
			return testTag(0), nil
		}
		id := args[0].(uuid.UUID)
		p.sessions[id] = &testSession{id: id, userID: args[1].(uuid.UUID), hash: append([]byte{}, args[2].([]byte)...), revision: args[3].(int64), actor: args[4].(*uuid.UUID), expires: args[6].(time.Time)}
		return testTag(1), nil
	}
	if strings.Contains(sql, "user_id=$1 AND ($3 OR id<>$2)") {
		all := args[2].(bool)
		for _, ss := range p.sessions {
			if ss.userID == args[0].(uuid.UUID) && (all || ss.id != args[1].(uuid.UUID)) {
				ss.revoked = true
			}
		}
		return testTag(1), nil
	}
	if strings.Contains(sql, "(id=$1 AND user_id=$2)") {
		ss := p.sessions[args[0].(uuid.UUID)]
		if ss == nil || ss.userID != args[1].(uuid.UUID) {
			return testTag(0), nil
		}
		ss.revoked = true
		return testTag(1), nil
	}
	if strings.Contains(sql, "WHERE token_hash=$1") {
		for _, ss := range p.sessions {
			if bytes.Equal(ss.hash, args[0].([]byte)) {
				ss.revoked = true
				for _, child := range p.sessions {
					if child.actor != nil && *child.actor == ss.id {
						child.revoked = true
					}
				}
			}
		}
		return testTag(1), nil
	}
	return testTag(1), nil
}
func (p *tokenPool) Close()                   {}
func (p *tokenPool) OpTimeout() time.Duration { return time.Second }

func TestVerifyTokenRejectsRoleChangeAndTampering(t *testing.T) {
	p := &tokenPool{org: uuid.New(), role: "owner", hash: "bcrypt-hash", updatedAt: time.Now().UTC().Truncate(time.Microsecond)}
	h, err := NewHandler(p, []byte(strings.Repeat("k", 32)), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	token, err := issueTestSession(h, claims{Subject: id, Expires: time.Now().Add(time.Hour).Unix(), PasswordDigest: passwordDigest(p.hash), Role: p.role, Revision: p.currentRevision()})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := h.VerifyToken(context.Background(), token)
	if err != nil || principal.UserID != id || principal.OrganizationID != p.org {
		t.Fatalf("valid token rejected: %+v, %v", principal, err)
	}
	p.role = "admin"
	if _, err = h.VerifyToken(context.Background(), token); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("role change accepted: %v", err)
	}
	p.role = "owner"
	p.securityRevision = p.currentRevision() + 1
	if _, err = h.VerifyToken(context.Background(), token); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("restored role reactivated old token: %v", err)
	}
	if _, err = h.VerifyToken(context.Background(), token+"x"); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("tampered signature accepted: %v", err)
	}
	p.missing = true
	if _, err = h.VerifyToken(context.Background(), token); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("disabled account accepted: %v", err)
	}
}

func TestLoginAdmissionLimitsDistinctNamesPerAddress(t *testing.T) {
	h, err := NewHandler(&tokenPool{}, []byte(strings.Repeat("k", 32)), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 30; i++ {
		login := uuid.NewString()
		if !h.admitLogin("127.0.0.1", login) {
			t.Fatalf("attempt %d was prematurely rejected", i)
		}
		h.finishLogin("127.0.0.1", login, false)
	}
	if h.admitLogin("127.0.0.1", uuid.NewString()) {
		t.Fatal("distinct logins bypassed address-wide limit")
	}
	if !h.admitLogin("127.0.0.2", "admin") {
		t.Fatal("other address was limited")
	}
	h.finishLogin("127.0.0.2", "admin", false)
}

func TestLoginAdmissionBoundsConcurrentChecks(t *testing.T) {
	h, err := NewHandler(&tokenPool{}, []byte(strings.Repeat("k", 32)), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < cap(h.verifySlots); i++ {
		if !h.admitLogin(uuid.NewString(), "admin") {
			t.Fatal("verification slot unexpectedly unavailable")
		}
	}
	if h.admitLogin(uuid.NewString(), "admin") {
		t.Fatal("concurrent verification limit bypassed")
	}
}

func TestClientIPTrustsOnlyConfiguredProxy(t *testing.T) {
	h, err := NewHandler(&tokenPool{}, []byte(strings.Repeat("k", 32)), time.Hour, "127.0.0.1/32")
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "/auth/login", nil)
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("X-Real-IP", "192.0.2.10")
	if got := h.clientIP(r); got != "192.0.2.10" {
		t.Fatalf("trusted proxy address = %q", got)
	}
	r.RemoteAddr = "198.51.100.5:1234"
	if got := h.clientIP(r); got != "198.51.100.5" {
		t.Fatalf("untrusted header overrode peer address: %q", got)
	}
}

func TestImpersonationChecksOperatorStateOnEveryRequest(t *testing.T) {
	actorID := uuid.New()
	actor := &tokenPool{org: uuid.New(), role: "super_admin", hash: "operator-hash", updatedAt: time.Now().UTC().Truncate(time.Microsecond)}
	target := &tokenPool{org: uuid.New(), role: "owner", hash: "leader-hash", updatedAt: actor.updatedAt, actorID: actorID, actor: actor}
	h, err := NewHandler(target, []byte(strings.Repeat("k", 32)), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	token, err := issueTestSession(h, claims{Subject: uuid.New(), Expires: time.Now().Add(time.Minute).Unix(), Role: "owner", Revision: target.currentRevision(), PasswordDigest: passwordDigest(target.hash), Actor: actorID, ActorRevision: actor.currentRevision(), ActorPasswordDigest: passwordDigest(actor.hash)})
	if err != nil {
		t.Fatal(err)
	}
	p, err := h.VerifyToken(context.Background(), token)
	if err != nil || p.ActorID != actorID {
		t.Fatalf("valid delegated session rejected: %v", err)
	}
	actor.role = "admin"
	if _, err = h.VerifyToken(context.Background(), token); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("demoted operator kept delegated access")
	}
	actor.role = "super_admin"
	actor.hash = "changed-password"
	if _, err = h.VerifyToken(context.Background(), token); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("operator password reset did not revoke session")
	}
	actor.hash = "operator-hash"
	actor.missing = true
	if _, err = h.VerifyToken(context.Background(), token); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("disabled operator kept delegated access")
	}
}

func TestAdminScopesAreLoadedFromCurrentDatabaseState(t *testing.T) {
	scope := uuid.New()
	p := &tokenPool{org: uuid.New(), role: "admin", hash: "hash", updatedAt: time.Now().UTC().Truncate(time.Microsecond), scope: []uuid.UUID{scope}}
	h, err := NewHandler(p, []byte(strings.Repeat("k", 32)), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	token, err := issueTestSession(h, claims{Subject: uuid.New(), Expires: time.Now().Add(time.Minute).Unix(), Role: "admin", Revision: p.currentRevision(), PasswordDigest: passwordDigest(p.hash)})
	if err != nil {
		t.Fatal(err)
	}
	got, err := h.VerifyToken(context.Background(), token)
	if err != nil || !got.CanAccessSubdivision(scope) {
		t.Fatal("assigned scope missing")
	}
	p.scope = nil
	got, err = h.VerifyToken(context.Background(), token)
	if err != nil || got.CanAccessSubdivision(scope) || got.ScopeIDs() == nil {
		t.Fatal("revoked scope became organization-wide access")
	}
}

func TestEmployeeSessionRequiresCurrentDepartmentWithoutManagementAccess(t *testing.T) {
	department := uuid.New()
	p := &tokenPool{org: uuid.New(), role: "employee", hash: "hash", updatedAt: time.Now().UTC().Truncate(time.Microsecond), scope: []uuid.UUID{department}}
	h, err := NewHandler(p, []byte(strings.Repeat("k", 32)), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	token, err := issueTestSession(h, claims{Subject: uuid.New(), Expires: time.Now().Add(time.Minute).Unix(), Role: p.role, Revision: p.currentRevision(), PasswordDigest: passwordDigest(p.hash)})
	if err != nil {
		t.Fatal(err)
	}
	got, err := h.VerifyToken(context.Background(), token)
	if err != nil || len(got.SubdivisionIDs) != 1 || got.SubdivisionIDs[0] != department || core_auth.CanManage(got.Role) || got.CanAccessSubdivision(department) {
		t.Fatalf("invalid employee permissions: %+v, %v", got, err)
	}
	p.scope = nil
	if _, err := h.VerifyToken(context.Background(), token); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("employee retained access without an active department")
	}
}

func TestLogoutRevokesBearerAndCookieImmediately(t *testing.T) {
	for _, browser := range []bool{false, true} {
		t.Run(map[bool]string{false: "bearer", true: "cookie"}[browser], func(t *testing.T) {
			p := &tokenPool{org: uuid.New(), role: "owner", hash: "hash"}
			h, err := NewHandler(p, []byte(strings.Repeat("k", 32)), time.Hour)
			if err != nil {
				t.Fatal(err)
			}
			h.SetCookieSecure(false)
			token, err := issueTestSession(h, claims{Subject: uuid.New(), Role: p.role, PasswordDigest: passwordDigest(p.hash), Revision: p.currentRevision(), Expires: time.Now().Add(time.Hour).Unix()})
			if err != nil {
				t.Fatal(err)
			}
			principal, err := h.VerifyToken(context.Background(), token)
			if err != nil || principal.SessionID == uuid.Nil {
				t.Fatal("missing database session")
			}
			req := httptest.NewRequest("POST", "http://example.com/auth/logout", nil)
			if browser {
				req.AddCookie(&http.Cookie{Name: SessionCookie, Value: token})
				req.Header.Set("Origin", "http://example.com")
				req.Header.Set(CSRFHeader, "1")
			} else {
				req.Header.Set("Authorization", "Bearer "+token)
			}
			w := httptest.NewRecorder()
			h.Logout(w, req)
			if w.Code != 204 {
				t.Fatalf("logout %d", w.Code)
			}
			if _, err = h.VerifyToken(context.Background(), token); !errors.Is(err, ErrUnauthorized) {
				t.Fatal("logged-out token can be replayed")
			}
		})
	}
}
func TestSessionRequiresExactStoredHashAndUnexpiredRecord(t *testing.T) {
	p := &tokenPool{org: uuid.New(), role: "owner", hash: "hash"}
	h, _ := NewHandler(p, []byte(strings.Repeat("k", 32)), time.Hour)
	token, err := issueTestSession(h, claims{Subject: uuid.New(), Role: p.role, PasswordDigest: passwordDigest(p.hash), Revision: p.currentRevision(), Expires: time.Now().Add(time.Hour).Unix()})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := h.VerifyToken(context.Background(), token)
	if err != nil {
		t.Fatal(err)
	}
	ss := p.sessions[principal.SessionID]
	if bytes.Equal(ss.hash, []byte(token)) || len(ss.hash) != 32 {
		t.Fatal("database retained session secret")
	}
	originalHash := append([]byte{}, ss.hash...)
	ss.hash = tokenHash("other token")
	if _, err = h.VerifyToken(context.Background(), token); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("stored token hash ignored")
	}
	ss.hash = originalHash
	ss.expires = time.Now().Add(-time.Minute)
	if _, err = h.VerifyToken(context.Background(), token); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("database expiry ignored")
	}
	ss.expires = time.Now().Add(time.Hour)
	p.updatedAt = time.Now().Add(time.Second)
	if _, err = h.VerifyToken(context.Background(), token); err != nil {
		t.Fatal("contact metadata update revoked a session")
	}
	p.securityRevision = p.currentRevision() + 1
	if _, err = h.VerifyToken(context.Background(), token); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("security revision ignored")
	}
}
func TestConcurrentSessionVerificationAfterRevocation(t *testing.T) {
	p := &tokenPool{org: uuid.New(), role: "owner", hash: "hash"}
	h, _ := NewHandler(p, []byte(strings.Repeat("k", 32)), time.Hour)
	token, err := issueTestSession(h, claims{Subject: uuid.New(), Role: p.role, PasswordDigest: passwordDigest(p.hash), Revision: p.currentRevision(), Expires: time.Now().Add(time.Hour).Unix()})
	if err != nil {
		t.Fatal(err)
	}
	if err = h.revokeToken(context.Background(), token); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := h.VerifyToken(context.Background(), token); !errors.Is(err, ErrUnauthorized) {
				t.Error("concurrent verifier accepted revoked session")
			}
		}()
	}
	wg.Wait()
}
func TestLegacyStatelessTokenAndUnsignedSessionAreRejected(t *testing.T) {
	p := &tokenPool{org: uuid.New(), role: "owner", hash: "hash"}
	h, _ := NewHandler(p, []byte(strings.Repeat("k", 32)), time.Hour)
	token, _ := h.sign(claims{Subject: uuid.New(), Role: p.role, PasswordDigest: passwordDigest(p.hash), Revision: p.currentRevision(), Expires: time.Now().Add(time.Hour).Unix()})
	if _, err := h.VerifyToken(context.Background(), token); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("session without id accepted")
	}
	if _, err := h.VerifyToken(context.Background(), strings.Replace(token, "v2.", "v1.", 1)); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("legacy token accepted")
	}
}
func TestDeviceLabelDropsControlCharactersAndBoundsUnicode(t *testing.T) {
	label := deviceLabel("Browser\r\nInjected\x00" + strings.Repeat("界", 300))
	if len([]rune(label)) != 160 || strings.ContainsAny(label, "\r\n\x00") {
		t.Fatalf("invalid sanitized label %q", label)
	}
}

func TestSessionListAndRevocationAreOwnedAndSecretFree(t *testing.T) {
	p := &tokenPool{org: uuid.New(), role: "owner", hash: "hash"}
	h, _ := NewHandler(p, []byte(strings.Repeat("k", 32)), time.Hour)
	userID := uuid.New()
	issue := func(id uuid.UUID) string {
		token, err := issueTestSession(h, claims{Subject: id, Role: p.role, PasswordDigest: passwordDigest(p.hash), Revision: p.currentRevision(), Expires: time.Now().Add(time.Hour).Unix()})
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	current, other, foreign := issue(userID), issue(userID), issue(uuid.New())
	principal, err := h.VerifyToken(context.Background(), current)
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, body string) *http.Request {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		return r.WithContext(core_auth.WithPrincipal(r.Context(), principal))
	}
	w := httptest.NewRecorder()
	h.Sessions(w, request("GET", "/auth/sessions", ""))
	var list []map[string]any
	if json.Unmarshal(w.Body.Bytes(), &list) != nil || len(list) != 2 {
		t.Fatalf("session list: %d %s", w.Code, w.Body.String())
	}
	for _, secret := range []string{current, other, foreign, "token_hash", "password", "pwd"} {
		if strings.Contains(w.Body.String(), secret) {
			t.Fatal("session list leaked secret")
		}
	}
	foreignPrincipal, _ := h.VerifyToken(context.Background(), foreign)
	r := request("DELETE", "/auth/sessions/"+foreignPrincipal.SessionID.String(), "")
	r.SetPathValue("id", foreignPrincipal.SessionID.String())
	w = httptest.NewRecorder()
	h.RevokeSession(w, r)
	if w.Code != 404 {
		t.Fatal("foreign session revoked")
	}
	w = httptest.NewRecorder()
	h.RevokeSessions(w, request("POST", "/auth/sessions/revoke", `{"scope":"others"}`))
	if w.Code != 204 {
		t.Fatalf("others: %d", w.Code)
	}
	if _, err = h.VerifyToken(context.Background(), current); err != nil {
		t.Fatal("others revoked current")
	}
	if _, err = h.VerifyToken(context.Background(), other); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("other token still active")
	}
	if _, err = h.VerifyToken(context.Background(), foreign); err != nil {
		t.Fatal("others revoked foreign session")
	}
	w = httptest.NewRecorder()
	h.RevokeSessions(w, request("POST", "/auth/sessions/revoke", `{"scope":"all"}`))
	if w.Code != 204 {
		t.Fatalf("all: %d", w.Code)
	}
	if _, err = h.VerifyToken(context.Background(), current); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("all kept current active")
	}
}
func TestDelegatedSessionDiesWithOriginalPlatformSession(t *testing.T) {
	actorID := uuid.New()
	actor := &tokenPool{role: "super_admin", hash: "actor-hash", org: uuid.New()}
	p := &tokenPool{role: "owner", hash: "owner-hash", org: uuid.New(), actorID: actorID, actor: actor}
	h, _ := NewHandler(p, []byte(strings.Repeat("k", 32)), time.Hour)
	token, err := issueTestSession(h, claims{Subject: uuid.New(), Role: p.role, Revision: p.currentRevision(), PasswordDigest: passwordDigest(p.hash), Actor: actorID, ActorRevision: actor.currentRevision(), ActorPasswordDigest: passwordDigest(actor.hash), Expires: time.Now().Add(time.Minute).Unix()})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := h.VerifyToken(context.Background(), token)
	if err != nil || principal.ActorSessionID == uuid.Nil {
		t.Fatal("delegated session invalid")
	}
	parent := p.sessions[principal.ActorSessionID]
	parent.hash = tokenHash("original-platform-token")
	if err = h.revokeToken(context.Background(), "original-platform-token"); err != nil {
		t.Fatal(err)
	}
	if _, err = h.VerifyToken(context.Background(), token); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("revoked platform session retained delegated access")
	}
}
