package user

import (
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
