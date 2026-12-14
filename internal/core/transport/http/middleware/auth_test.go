package core_http_middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	core_auth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/google/uuid"
)

type cookieTestVerifier struct{}

func (cookieTestVerifier) VerifyToken(_ context.Context, token string) (core_auth.Principal, error) {
	if token == "valid" {
		return core_auth.Principal{UserID: uuid.New(), OrganizationID: uuid.New(), Role: "owner"}, nil
	}
	return core_auth.Principal{}, http.ErrNoCookie
}

type roleVerifier struct{ role string }

func (v roleVerifier) VerifyToken(context.Context, string) (core_auth.Principal, error) {
	return core_auth.Principal{UserID: uuid.New(), OrganizationID: uuid.New(), Role: v.role}, nil
}

type unavailableVerifier struct{}

func (unavailableVerifier) VerifyToken(context.Context, string) (core_auth.Principal, error) {
	return core_auth.Principal{}, core_auth.ErrStorageUnavailable
}

func TestAuthenticationStorageOutageReturns503(t *testing.T) {
	handler := Authenticate(unavailableVerifier{})(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("protected handler ran without a verified principal")
	}))
	r := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	r.Header.Set("Authorization", "Bearer test")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("Set-Cookie") != "" {
		t.Fatalf("got status %d and Set-Cookie %q", w.Code, w.Header().Get("Set-Cookie"))
	}
}

func TestEmployeeAndManagementRoutesStayIsolated(t *testing.T) {
	for _, tc := range []struct {
		role, path string
		status     int
	}{
		{"employee", "/api/v1/admin/courses", 403},
		{"employee", "/api/v1/employee/courses", 204},
		{"owner", "/api/v1/employee/courses", 403},
		{"admin", "/api/v1/employee/courses", 403},
		{"super_admin", "/api/v1/employee/courses", 403},
		{"employee", "/api/v1/auth/me", 204},
		{"owner", "/api/v1/admin/courses", 204},
	} {
		t.Run(tc.role+tc.path, func(t *testing.T) {
			h := Authenticate(roleVerifier{tc.role})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }))
			r := httptest.NewRequest("GET", tc.path, nil)
			r.Header.Set("Authorization", "Bearer test")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("got %d, want %d", w.Code, tc.status)
			}
		})
	}
}
func (cookieTestVerifier) CookieToken(r *http.Request) (string, bool) {
	c, err := r.Cookie("lms_session")
	if err != nil {
		return "", false
	}
	return c.Value, c.Value != ""
}
func (cookieTestVerifier) CheckCSRF(r *http.Request) bool {
	return r.Header.Get("X-CSRF-Guard") == "1" && r.Header.Get("Origin") == "http://example.com"
}

func TestCookieMutationsRequireCSRFWhileBearerClientsRemainSupported(t *testing.T) {
	h := Authenticate(cookieTestVerifier{})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	for _, tc := range []struct {
		name, method, token, csrf, origin string
		status                            int
	}{
		{"cookie POST without header", "POST", "cookie", "", "http://example.com", 403},
		{"cookie POST wrong origin", "POST", "cookie", "1", "https://evil.example", 403},
		{"cookie POST valid", "POST", "cookie", "1", "http://example.com", 204},
		{"cookie GET", "GET", "cookie", "", "", 204},
		{"bearer POST", "POST", "bearer", "", "", 204},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, "http://example.com/api/v1/admin/settings", nil)
			if tc.token == "cookie" {
				r.AddCookie(&http.Cookie{Name: "lms_session", Value: "valid"})
			} else {
				r.Header.Set("Authorization", "Bearer valid")
			}
			r.Header.Set("X-CSRF-Guard", tc.csrf)
			r.Header.Set("Origin", tc.origin)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("got %d, want %d", w.Code, tc.status)
			}
		})
	}
}

func TestReturnRouteCanRestoreAfterDelegatedSessionExpires(t *testing.T) {
	h := Authenticate(cookieTestVerifier{})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	r := httptest.NewRequest(http.MethodPost, "http://example.com/api/v1/auth/return", nil)
	r.AddCookie(&http.Cookie{Name: "lms_session", Value: "expired-delegated-token"})
	r.Header.Set("Origin", "http://example.com")
	r.Header.Set("X-CSRF-Guard", "1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusNoContent {
		t.Fatalf("return route was blocked before original cookie could be checked: %d", w.Code)
	}
}
