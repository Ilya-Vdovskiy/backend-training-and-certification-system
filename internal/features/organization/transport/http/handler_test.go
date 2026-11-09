package organizationhttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	core_auth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/google/uuid"
)

func TestDepartmentAdminCannotPatchOrganization(t *testing.T) {
	id := uuid.New()
	r := httptest.NewRequest(http.MethodPatch, "/admin/organizations/"+id.String(), strings.NewReader(`{"name":"Changed"}`))
	r.SetPathValue("id", id.String())
	r = r.WithContext(core_auth.WithPrincipal(r.Context(), core_auth.Principal{UserID: uuid.New(), OrganizationID: id, Role: "admin"}))
	w := httptest.NewRecorder()
	NewHandler(nil).patch(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("department administrator patch status = %d, want 403", w.Code)
	}
}

func TestOrganizationPathCannotCrossTenant(t *testing.T) {
	owner := uuid.New()
	other := uuid.New()
	r := httptest.NewRequest("GET", "/admin/organizations/"+other.String(), nil)
	r.SetPathValue("id", other.String())
	_, allowed := parseID(r, core_auth.Principal{OrganizationID: owner, Role: "admin"})
	if allowed {
		t.Fatal("tenant admin gained access to another organization")
	}
	_, allowed = parseID(r, core_auth.Principal{OrganizationID: owner, Role: "super_admin"})
	if allowed {
		t.Fatal("platform session must enter an organization through impersonation")
	}
}

func TestOrganizationDecodeRejectsUnknownAndTrailingJSON(t *testing.T) {
	for _, body := range []string{`{"name":"Place","unknown":true}`, `{"name":"Place"}{"name":"Other"}`} {
		r := httptest.NewRequest("POST", "/admin/organizations", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		var in input
		if err := decode(r, &in); err == nil {
			t.Fatalf("accepted invalid JSON: %s", body)
		}
	}
}

func TestOrganizationValidationRejectsUnsafeLogoURL(t *testing.T) {
	logo := "javascript:alert(1)"
	in := input{Name: "Place", Email: "hello@example.com", City: "Moscow", Street: "Main", HouseNumber: "1", VenueType: "cafe", LogoURL: &logo}
	if valid(in) {
		t.Fatal("unsafe logo URL accepted")
	}
}

func TestInitialOwnerInput(t *testing.T) {
	in := initialOwnerInput{FirstName: " Test ", LastName: "Admin", Email: "Admin@example.com", Login: "Admin@example.com", Password: "long-test-password-123"}
	if !in.normalizeAndValidate() || in.Email != "admin@example.com" || in.SubdivisionName != "Main" {
		t.Fatal("valid initial administrator input rejected or not normalized")
	}
	in.Password = "short"
	if in.normalizeAndValidate() {
		t.Fatal("short password accepted")
	}
}
