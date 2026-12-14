package course

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/resourcescope"
	core_postgres_pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
)

func TestMissingCourseMapsToNotFound(t *testing.T) {
	w := httptest.NewRecorder()
	respondDB(w, core_postgres_pool.ErrNoRows)
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", w.Code)
	}
}

func TestRoutesRejectUnauthenticatedAndEmployee(t *testing.T) {
	h := New(nil)
	for _, role := range []string{"", "employee"} {
		req := httptest.NewRequest(http.MethodGet, "/admin/courses", nil)
		want := http.StatusUnauthorized
		if role != "" {
			req = req.WithContext(coreauth.WithPrincipal(req.Context(), coreauth.Principal{UserID: uuid.New(), OrganizationID: uuid.New(), Role: role}))
			want = http.StatusForbidden
		}
		rw := httptest.NewRecorder()
		h.list(rw, req)
		if rw.Code != want {
			t.Fatalf("role=%q status=%d want=%d", role, rw.Code, want)
		}
	}
}

func TestInputValidateNestedPositionsAndContent(t *testing.T) {
	valid := Input{Title: "Safety", Category: "mandatory", Modules: []Module{{ID: uuid.New(), Title: "Introduction", Position: 1, Blocks: []Block{{ID: uuid.New(), Type: "text", Position: 1, Content: json.RawMessage(`{"text":"hello"}`)}}}}}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid course: %v", err)
	}
	cases := map[string]func(*Input){
		"duplicate module position": func(v *Input) { v.Modules = append(v.Modules, Module{Title: "Second", Position: 1}) },
		"duplicate module ID": func(v *Input) {
			v.Modules = append(v.Modules, Module{ID: v.Modules[0].ID, Title: "Second", Position: 2})
		},
		"duplicate block ID": func(v *Input) {
			block := v.Modules[0].Blocks[0]
			block.Position = 2
			v.Modules[0].Blocks = append(v.Modules[0].Blocks, block)
		},
		"empty block content":       func(v *Input) { v.Modules[0].Blocks[0].Content = json.RawMessage(`{}`) },
		"wrong block content shape": func(v *Input) { v.Modules[0].Blocks[0].Content = json.RawMessage(`[]`) },
		"media block without asset": func(v *Input) { v.Modules[0].Blocks[0].Type = "video" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			v := valid
			v.Modules = append([]Module(nil), valid.Modules...)
			v.Modules[0].Blocks = append([]Block(nil), valid.Modules[0].Blocks...)
			mutate(&v)
			if err := v.Validate(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestForbiddenScopeMapsTo403(t *testing.T) {
	w := httptest.NewRecorder()
	respondDB(w, resourcescope.ErrForbidden)
	if w.Code != 403 {
		t.Fatalf("status=%d", w.Code)
	}
}

func TestTypedBlockContent(t *testing.T) {
	valid := map[string]string{"text": `{"text":"Paragraph one\n\nParagraph two","custom":"preserved"}`, "list": `{"items":["First"]}`, "checklist": `{"items":[{"text":"Check","checked":false}]}`, "quote": `{"text":"Quote","author":null}`, "warning": `{"text":"Careful"}`, "image": `{"caption":""}`}
	for kind, raw := range valid {
		var content map[string]any
		_ = json.Unmarshal([]byte(raw), &content)
		if err := validateBlockContent(kind, content); err != nil {
			t.Errorf("%s: %v", kind, err)
		}
	}
	invalid := map[string]string{"text": `{"text":" "}`, "list": `{"items":[]}`, "checklist": `{"items":[{"checked":false}]}`, "image": `{"caption":42}`}
	for kind, raw := range invalid {
		var content map[string]any
		_ = json.Unmarshal([]byte(raw), &content)
		if err := validateBlockContent(kind, content); err == nil {
			t.Errorf("invalid %s content accepted", kind)
		}
	}
}

func TestAutomaticCourseScopeRetainsDepartmentBoundary(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	p := coreauth.Principal{Role: "admin", SubdivisionIDs: []uuid.UUID{a, b}}
	scope := automaticCourseScope(p)
	if len(scope) != 2 || !resourcescope.CanWrite(p, scope) {
		t.Fatal("department scope not inferred")
	}
	scope[0] = uuid.New()
	if p.SubdivisionIDs[0] != a {
		t.Fatal("scope slice aliases principal")
	}
	if len(automaticCourseScope(coreauth.Principal{Role: "owner"})) != 0 {
		t.Fatal("owner course not organization-wide")
	}
	if resourcescope.CanWrite(coreauth.Principal{Role: "admin"}, automaticCourseScope(coreauth.Principal{Role: "admin"})) {
		t.Fatal("unassigned administrator gained global course")
	}
}
func TestCourseArchiveFilters(t *testing.T) {
	for _, raw := range []string{"", "active", "draft", "published", "archived", "all"} {
		if _, ok := courseListStatus(raw); !ok {
			t.Fatalf("valid status rejected:%s", raw)
		}
	}
	if _, ok := courseListStatus("deleted"); ok {
		t.Fatal("invalid status accepted")
	}
}
