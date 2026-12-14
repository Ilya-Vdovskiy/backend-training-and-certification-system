package operations

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/maintenance"
)

func TestWritePauseGatesSessionAndBusinessMutations(t *testing.T) {
	handler := GuardWrites(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/auth/login" && maintenance.Default.Snapshot().Active != 1 {
			t.Error("login did not participate in the write drain")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	state, ok := maintenance.Default.Pause(time.Minute, "test")
	if !ok {
		t.Fatal("could not acquire the maintenance lease")
	}
	t.Cleanup(func() { maintenance.Default.Resume(state.LeaseID) })
	for _, test := range []struct {
		method, path string
		status       int
	}{
		{http.MethodPost, "/api/v1/auth/login", 503},
		{http.MethodPost, "/api/v1/auth/invitations/accept", 503},
		{http.MethodPatch, "/api/v1/admin/users/id", 503},
		{http.MethodGet, "/api/v1/auth/me", 204},
		{http.MethodPost, "/api/v1/internal/maintenance", 204},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(test.method, test.path, nil))
		if w.Code != test.status {
			t.Errorf("%s %s: got %d, want %d", test.method, test.path, w.Code, test.status)
		}
	}
	maintenance.Default.Resume(state.LeaseID)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil))
	if w.Code != 204 || maintenance.Default.Snapshot().Active != 0 {
		t.Fatal("writes did not resume and drain after the lease")
	}
}
