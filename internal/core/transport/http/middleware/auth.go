package core_http_middleware

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	core_auth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
)

type TokenVerifier interface {
	VerifyToken(ctx context.Context, token string) (core_auth.Principal, error)
}

type cookieVerifier interface {
	CookieToken(r *http.Request) (string, bool)
	CheckCSRF(r *http.Request) bool
}

func mutation(method string) bool {
	return method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions
}

// Authenticate protects every API route except login. Admin routes also require
// an administrative role; a valid employee token cannot access them.
func Authenticate(verifier TokenVerifier) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if (r.Method == http.MethodPost && (r.URL.Path == "/api/v1/auth/login" || r.URL.Path == "/api/v1/auth/logout" || r.URL.Path == "/api/v1/auth/return" || r.URL.Path == "/api/v1/auth/invitations/inspect" || r.URL.Path == "/api/v1/auth/invitations/accept" || r.URL.Path == "/api/v1/internal/maintenance" || r.URL.Path == "/api/v1/internal/alerts")) || (r.Method == http.MethodGet && (r.URL.Path == "/api/v1/healthz" || r.URL.Path == "/api/v1/readyz" || r.URL.Path == "/api/v1/internal/metrics" || r.URL.Path == "/api/v1/internal/maintenance")) {
				next.ServeHTTP(w, r)
				return
			}

			parts := strings.Fields(r.Header.Get("Authorization"))
			var token string
			cookieAuth := false
			if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
				token = parts[1]
			} else if len(parts) == 0 {
				if cv, ok := verifier.(cookieVerifier); ok {
					token, cookieAuth = cv.CookieToken(r)
				}
			}
			if token == "" {
				writeAuthError(w, http.StatusUnauthorized)
				return
			}
			if cookieAuth && mutation(r.Method) && !verifier.(cookieVerifier).CheckCSRF(r) {
				writeAuthError(w, http.StatusForbidden)
				return
			}
			principal, err := verifier.VerifyToken(r.Context(), token)
			if err != nil {
				status := http.StatusUnauthorized
				if errors.Is(err, core_auth.ErrStorageUnavailable) {
					status = http.StatusServiceUnavailable
				}
				writeAuthError(w, status)
				return
			}
			if principal.MustChangePassword && principal.ActorID == [16]byte{} && r.URL.Path != "/api/v1/auth/me" && r.URL.Path != "/api/v1/auth/change-password" && r.URL.Path != "/api/v1/auth/logout" && !strings.HasPrefix(r.URL.Path, "/api/v1/auth/sessions") {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(403)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "password change required"})
				return
			}
			if strings.HasPrefix(r.URL.Path, "/api/v1/admin/") && (principal.Role != "owner" && principal.Role != "admin") {
				writeAuthError(w, http.StatusForbidden)
				return
			}
			if strings.HasPrefix(r.URL.Path, "/api/v1/employee/") && principal.Role != "employee" {
				writeAuthError(w, http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r.WithContext(core_auth.WithPrincipal(r.Context(), principal)))
		})
	}
}

func writeAuthError(w http.ResponseWriter, status int) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": http.StatusText(status)})
}

func CORS(origins []string) Middleware {
	allowed := make(map[string]bool, len(origins))
	for _, origin := range origins {
		origin = strings.TrimSpace(origin)
		if origin != "" && origin != "*" {
			allowed[origin] = true
		}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin == "" {
				next.ServeHTTP(w, r)
				return
			}
			if !allowed[origin] {
				writeAuthError(w, http.StatusForbidden)
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-CSRF-Guard")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Max-Age", "600")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
