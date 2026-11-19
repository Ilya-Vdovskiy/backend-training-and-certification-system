package knowledge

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

func TestMissingKnowledgeItemMapsToNotFound(t *testing.T) {
	w := httptest.NewRecorder()
	databaseError(w, core_postgres_pool.ErrNoRows)
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", w.Code)
	}
}

func TestKnowledgeValidation(t *testing.T) {
	collection := CollectionInput{Title: "Standards", SubdivisionIDs: []uuid.UUID{uuid.New()}}
	if err := collection.Validate(); err != nil {
		t.Fatalf("valid collection: %v", err)
	}
	collection.SubdivisionIDs = append(collection.SubdivisionIDs, collection.SubdivisionIDs[0])
	if err := collection.Validate(); err == nil {
		t.Fatal("duplicate subdivision accepted")
	}
	item := ItemInput{Type: "service", Name: "Greeting", Position: 1, Content: json.RawMessage(`{"steps":["welcome"]}`)}
	if err := item.Validate(); err != nil {
		t.Fatalf("valid service item: %v", err)
	}
	item.Position = 2147483648
	if err := item.Validate(); err == nil {
		t.Fatal("position exceeding PostgreSQL integer accepted")
	}
	item.Position = 1
	item.Content = json.RawMessage(`"text"`)
	if err := item.Validate(); err == nil {
		t.Fatal("scalar content accepted")
	}
}

func TestRoutesRejectEmployee(t *testing.T) {
	h := New(nil)
	req := httptest.NewRequest(http.MethodGet, "/admin/collections", nil)
	req = req.WithContext(coreauth.WithPrincipal(req.Context(), coreauth.Principal{UserID: uuid.New(), OrganizationID: uuid.New(), Role: "employee"}))
	rw := httptest.NewRecorder()
	h.listCollections(rw, req)
	if rw.Code != http.StatusForbidden {
		t.Fatalf("status=%d", rw.Code)
	}
}

func TestForbiddenScopeMapsTo403(t *testing.T) {
	w := httptest.NewRecorder()
	databaseError(w, resourcescope.ErrForbidden)
	if w.Code != 403 {
		t.Fatalf("status=%d", w.Code)
	}
}
