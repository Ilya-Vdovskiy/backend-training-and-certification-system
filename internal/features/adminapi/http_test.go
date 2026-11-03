package adminapi

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeRejectsUnknownAndMultipleValues(t *testing.T) {
	for _, body := range []string{`{"name":"ok","hidden":true}`, `{"name":"ok"}{"name":"again"}`} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json; charset=utf-8")
		var dst struct {
			Name string `json:"name"`
		}
		if Decode(r, &dst) == nil {
			t.Errorf("accepted invalid body: %s", body)
		}
	}
	r := httptest.NewRequest("POST", "/", strings.NewReader(`{"name":"ok"}`))
	r.Header.Set("Content-Type", "application/json; charset=utf-8")
	var dst struct {
		Name string `json:"name"`
	}
	if err := Decode(r, &dst); err != nil || dst.Name != "ok" {
		t.Fatalf("valid body rejected: %+v, %v", dst, err)
	}
}
