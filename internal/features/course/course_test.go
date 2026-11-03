package course

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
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
	valid := Input{Title: "Safety", Category: "mandatory", Modules: []Module{{Title: "Introduction", Position: 1, Blocks: []Block{{Type: "text", Position: 1, Content: json.RawMessage(`{"text":"hello"}`)}}}}}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid course: %v", err)
	}
	cases := map[string]func(*Input){
		"duplicate module position": func(v *Input) { v.Modules = append(v.Modules, Module{Title: "Second", Position: 1}) },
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
