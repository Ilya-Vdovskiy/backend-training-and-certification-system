package subdivision

import (
	"testing"

	core_auth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
)

func TestSubdivisionWritePermissions(t *testing.T) {
	for _, tc := range []struct {
		role    string
		allowed bool
	}{{"employee", false}, {"manager", false}, {"admin", false}, {"owner", true}, {"super_admin", false}} {
		if got := canWrite(core_auth.Principal{Role: tc.role}); got != tc.allowed {
			t.Errorf("role %s: got %v", tc.role, got)
		}
	}
}
