package resourcescope

import (
	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/google/uuid"
	"testing"
)

func TestDepartmentResourceBoundaries(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	admin := coreauth.Principal{Role: "admin", SubdivisionIDs: []uuid.UUID{a}}
	tests := []struct {
		name        string
		ids         []uuid.UUID
		read, write bool
	}{
		{"global read only", nil, true, false}, {"own", []uuid.UUID{a}, true, true}, {"foreign", []uuid.UUID{b}, false, false}, {"shared with foreign read only", []uuid.UUID{a, b}, true, false},
	}
	for _, v := range tests {
		t.Run(v.name, func(t *testing.T) {
			if CanRead(admin, v.ids) != v.read || CanWrite(admin, v.ids) != v.write {
				t.Fatal("scope boundary violated")
			}
		})
	}
	for _, role := range []string{"super_admin", "employee", "manager", ""} {
		p := coreauth.Principal{Role: role, SubdivisionIDs: []uuid.UUID{a}}
		if CanRead(p, nil) || CanRead(p, []uuid.UUID{a}) || CanWrite(p, []uuid.UUID{a}) {
			t.Fatalf("role %q gained organization access", role)
		}
	}
	if CanWrite(coreauth.Principal{Role: "admin"}, []uuid.UUID{a}) || CanRead(coreauth.Principal{Role: "admin"}, []uuid.UUID{a}) {
		t.Fatal("unassigned administrator accessed private resource")
	}
	owner := coreauth.Principal{Role: "owner"}
	if !CanWrite(owner, nil) || !CanWrite(owner, []uuid.UUID{a, b}) {
		t.Fatal("owner denied")
	}
}
func TestMediaCannotExpandVisibility(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	if Compatible(nil, []uuid.UUID{a}) || Compatible([]uuid.UUID{a, b}, []uuid.UUID{a}) {
		t.Fatal("scoped media exposed to a wider resource")
	}
	if !Compatible([]uuid.UUID{a}, nil) || !Compatible([]uuid.UUID{a}, []uuid.UUID{a, b}) {
		t.Fatal("compatible media rejected")
	}
}
