package operations

import (
	"net/http"

	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/maintenance"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
)

// GuardWrites runs before authentication so public session and invitation writes
// drain along with authenticated requests. The lease endpoint can always resume writes.
func GuardWrites(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions || r.URL.Path == "/api/v1/internal/maintenance" {
			next.ServeHTTP(w, r)
			return
		}
		release, ok := maintenance.Default.Enter()
		if !ok {
			w.Header().Set("Retry-After", "30")
			adminapi.Error(w, http.StatusServiceUnavailable, "maintenance in progress; retry shortly")
			return
		}
		defer release()
		next.ServeHTTP(w, r)
	})
}
