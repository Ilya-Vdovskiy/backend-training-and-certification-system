package media

import (
	"bytes"
	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
	"image"
	"image/png"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

type noDatabase struct{ pool.Pool }

func (noDatabase) OpTimeout() time.Duration { return time.Second }
func TestUploadRejectsActiveContentAndDepartmentScopeBeforeStorage(t *testing.T) {
	for _, tc := range []struct {
		name, role, body string
		want             int
	}{{"active svg", "owner", `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`, 415}, {"active html", "owner", "<!DOCTYPE html><html><script>alert(1)</script></html>", 415}, {"admin without scope", "admin", "plain text", 403}} {
		t.Run(tc.name, func(t *testing.T) {
			var body bytes.Buffer
			form := multipart.NewWriter(&body)
			part, _ := form.CreateFormFile("file", "../../payload.svg")
			_, _ = part.Write([]byte(tc.body))
			_ = form.Close()
			r := httptest.NewRequest("POST", "/admin/media/upload", &body)
			r.Header.Set("Content-Type", form.FormDataContentType())
			r = r.WithContext(coreauth.WithPrincipal(r.Context(), coreauth.Principal{UserID: uuid.New(), OrganizationID: uuid.New(), Role: tc.role}))
			dir := t.TempDir()
			h := &Handler{pool: noDatabase{}, storagePath: dir}
			w := httptest.NewRecorder()
			h.Upload(w, r)
			if w.Code != tc.want {
				t.Fatalf("status %d: %s", w.Code, w.Body.String())
			}
			files, _ := os.ReadDir(dir)
			if len(files) != 0 {
				t.Fatal("rejected upload persisted")
			}
		})
	}
}
func TestUploadDetectionAndStorageNames(t *testing.T) {
	var payload bytes.Buffer
	_ = png.Encode(&payload, image.NewRGBA(image.Rect(0, 0, 2, 2)))
	kind, mime, err := detectUpload(payload.Bytes())
	if err != nil || kind != "image" || mime != "image/png" {
		t.Fatal(kind, mime, err)
	}
	for _, key := range []string{"../secret", uuid.NewString() + "/x", "", "00000000-0000-0000-0000-000000000000"} {
		if validStorageKey(key) {
			t.Fatalf("unsafe storage key %q", key)
		}
	}
	name := safeFilename("../../path\\name\r\n.png")
	if strings.ContainsAny(name, "/\\\r\n") {
		t.Fatalf("unsafe filename %q", name)
	}
}

func TestUploadCapacityRejectsBeforeReadingBody(t *testing.T) {
	h := NewHandler(noDatabase{})
	for i := 0; i < cap(h.uploadSlots); i++ {
		h.uploadSlots <- struct{}{}
	}
	r := httptest.NewRequest("POST", "/admin/media/upload", strings.NewReader("not multipart"))
	r = r.WithContext(coreauth.WithPrincipal(r.Context(), coreauth.Principal{UserID: uuid.New(), OrganizationID: uuid.New(), Role: "owner"}))
	w := httptest.NewRecorder()
	h.Upload(w, r)
	if w.Code != 429 || w.Header().Get("Retry-After") == "" {
		t.Fatalf("status %d", w.Code)
	}
}
