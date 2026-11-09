package core_http_middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	core_auth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
)

type TokenVerifier interface {
	VerifyToken(ctx context.Context, token string) (core_auth.Principal, error)
}

// Authenticate protects every API route except login. Admin routes also require
// an administrative role; a valid employee token cannot access them.
func Authenticate(verifier TokenVerifier) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/v1/auth/login" || (r.Method == http.MethodGet && (r.URL.Path == "/api/v1/healthz" || r.URL.Path == "/api/v1/readyz")) {
				next.ServeHTTP(w, r)
				return
			}

			parts := strings.Fields(r.Header.Get("Authorization"))
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
				writeAuthError(w, http.StatusUnauthorized)
				return
			}
			principal, err := verifier.VerifyToken(r.Context(), parts[1])
			if err != nil {
				writeAuthError(w, http.StatusUnauthorized)
				return
			}
			if strings.HasPrefix(r.URL.Path, "/api/v1/admin/") && (principal.Role != "owner" && principal.Role != "admin") {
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
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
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
