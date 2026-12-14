package user

import (
	"github.com/google/uuid"
	"net/http/httptest"
	"testing"

	core_auth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
)

func TestRoleCreationHierarchy(t *testing.T) {
	cases := []struct {
		actor, created string
		allowed        bool
	}{
		{"admin", "employee", true}, {"admin", "admin", false}, {"admin", "owner", false},
		{"owner", "admin", true}, {"owner", "owner", true}, {"owner", "employee", true}, {"owner", "super_admin", false},
		{"super_admin", "admin", false}, {"employee", "employee", false}, {"manager", "employee", false},
	}
	for _, tc := range cases {
		if got := validRole(core_auth.Principal{Role: tc.actor}, tc.created); got != tc.allowed {
			t.Errorf("%s creating %s: got %v", tc.actor, tc.created, got)
		}
	}
}

func TestListFilters(t *testing.T) {
	r := httptest.NewRequest("GET", "/admin/users?q=Ann%25_%5C&role=admin&status=active&subdivision_id=6c22510e-086a-4b68-867f-7f65bb55280a", nil)
	f, err := parseListFilters(r)
	if err != nil {
		t.Fatal(err)
	}
	if f.Pattern != `%Ann\%\_\\%` || f.Role != "admin" || f.Status != "active" || f.SubdivisionID == nil {
		t.Fatalf("unexpected filters: %+v", f)
	}
	for _, path := range []string{"/admin/users?role=manager", "/admin/users?status=unknown", "/admin/users?subdivision_id=bad"} {
		if _, err := parseListFilters(httptest.NewRequest("GET", path, nil)); err == nil {
			t.Errorf("invalid filters accepted: %s", path)
		}
	}
}

func TestHiredAtAndAvatarValidation(t *testing.T) {
	if _, ok := parseHiredAt("2026-11-03"); !ok {
		t.Fatal("valid date rejected")
	}
	for _, value := range []string{"2026-02-30", "03.11.2026", "2026-11-03T00:00:00Z"} {
		if _, ok := parseHiredAt(value); ok {
			t.Errorf("invalid date accepted: %s", value)
		}
	}
	if !validAvatarURL("https://cdn.example.com/avatar.png") {
		t.Fatal("valid URL rejected")
	}
	for _, value := range []string{"http://cdn.example.com/avatar.png", "file:///etc/passwd", "https://user:pass@cdn.example.com/a.png", "javascript:alert(1)"} {
		if validAvatarURL(value) {
			t.Errorf("invalid URL accepted: %s", value)
		}
	}
}

func TestRestoreUserRespectsRoleAndSubdivision(t *testing.T) {
	own, other := uuid.New(), uuid.New()
	admin := core_auth.Principal{Role: "admin", SubdivisionIDs: []uuid.UUID{own}}
	owner := core_auth.Principal{Role: "owner"}
	for _, tc := range []struct {
		name string
		p    core_auth.Principal
		role string
		sub  *uuid.UUID
		want bool
	}{{"own employee", admin, "employee", &own, true}, {"foreign employee", admin, "employee", &other, false}, {"peer admin", admin, "admin", &own, false}, {"leader", admin, "owner", &own, false}, {"owner restores admin", owner, "admin", &other, true}, {"owner cannot restore platform", owner, "super_admin", &own, false}, {"null operational scope", owner, "employee", nil, false}} {
		t.Run(tc.name, func(t *testing.T) {
			if got := canRestoreUser(tc.p, User{Role: tc.role, SubdivisionID: tc.sub}); got != tc.want {
				t.Fatalf("restore=%v,want%v", got, tc.want)
			}
		})
	}
}

func TestEmailValidationMatchesDatabaseImportConstraint(t *testing.T) {
	for _, invalid := range []string{"person@localhost", "person <person@example.org>", "имя@example.org", "person@example"} {
		if validEmail(invalid) {
			t.Fatalf("database-incompatible email accepted: %q", invalid)
		}
	}
	if !validEmail("person.name+team@example.org") {
		t.Fatal("valid email rejected")
	}
}
