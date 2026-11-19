package adminauth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	core_auth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	core_postgres_pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type tokenPool struct {
	org       uuid.UUID
	role      string
	hash      string
	updatedAt time.Time
	missing   bool
	scope     []uuid.UUID
	actorID   uuid.UUID
	actor     *tokenPool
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
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body["access_token"] == nil {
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
	original, err := h.sign(claims{Subject: uuid.New(), Expires: time.Now().Add(time.Hour).Unix(), PasswordDigest: passwordDigest(p.hash), Role: p.role, Revision: p.updatedAt.UnixNano()})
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

type tokenRow struct{ pool *tokenPool }

func (r tokenRow) Scan(dst ...any) error {
	if r.pool.missing {
		return core_postgres_pool.ErrNoRows
	}
	if len(dst) == 1 {
		*dst[0].(*[]uuid.UUID) = append([]uuid.UUID{}, r.pool.scope...)
		return nil
	}
	*dst[0].(*uuid.UUID) = r.pool.org
	*dst[1].(*string) = r.pool.role
	*dst[2].(*string) = r.pool.hash
	*dst[3].(*time.Time) = r.pool.updatedAt
	return nil
}
func (p *tokenPool) QueryRow(_ context.Context, _ string, args ...any) core_postgres_pool.Row {
	if len(args) > 0 && args[0] == p.actorID && p.actor != nil {
		return tokenRow{p.actor}
	}
	return tokenRow{p}
}
func (p *tokenPool) Query(context.Context, string, ...any) (core_postgres_pool.Rows, error) {
	panic("unused")
}
func (p *tokenPool) Exec(context.Context, string, ...any) (core_postgres_pool.CommandTag, error) {
	panic("unused")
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
	token, err := h.sign(claims{Subject: id, Expires: time.Now().Add(time.Hour).Unix(), PasswordDigest: passwordDigest(p.hash), Role: p.role, Revision: p.updatedAt.UnixNano()})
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
	p.updatedAt = p.updatedAt.Add(time.Microsecond)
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
	token, err := h.sign(claims{Subject: uuid.New(), Expires: time.Now().Add(time.Minute).Unix(), Role: "owner", Revision: target.updatedAt.UnixNano(), PasswordDigest: passwordDigest(target.hash), Actor: actorID, ActorRevision: actor.updatedAt.UnixNano(), ActorPasswordDigest: passwordDigest(actor.hash)})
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
	token, err := h.sign(claims{Subject: uuid.New(), Expires: time.Now().Add(time.Minute).Unix(), Role: "admin", Revision: p.updatedAt.UnixNano(), PasswordDigest: passwordDigest(p.hash)})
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
	token, err := h.sign(claims{Subject: uuid.New(), Expires: time.Now().Add(time.Minute).Unix(), Role: p.role, Revision: p.updatedAt.UnixNano(), PasswordDigest: passwordDigest(p.hash)})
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
