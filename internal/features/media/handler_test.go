package media

import "testing"

func TestValidHTTPSURL(t *testing.T) {
	tests := []struct {
		url  string
		want bool
	}{
		{"https://cdn.example.com/media/lesson.mp4?version=1", true},
		{"http://cdn.example.com/media/lesson.mp4", false},
		{"file:///etc/passwd", false},
		{"javascript:alert(1)", false},
		{"//cdn.example.com/media/lesson.mp4", false},
		{"https://user:pass@cdn.example.com/media/lesson.mp4", false},
		{"https://cdn.example.com/media/lesson.mp4#fragment", false},
		{"https:///media/lesson.mp4", false},
		{"https://cdn.example.com/media/lesson.mp4\nX-Test: bad", false},
		{"https://localhost/media/lesson.mp4", false},
		{"https://127.0.0.1/media/lesson.mp4", false},
		{"https://192.168.1.10/media/lesson.mp4", false},
		{"https://cdn..example.com/media/lesson.mp4", false},
		{"https://cdn.example.com:70000/media/lesson.mp4", false},
	}
	for _, test := range tests {
		if got := ValidHTTPSURL(test.url); got != test.want {
			t.Errorf("ValidHTTPSURL(%q) = %v, want %v", test.url, got, test.want)
		}
	}
}

func TestCreateRequestValidate(t *testing.T) {
	good := createRequest{Kind: "image", URL: "https://cdn.example.com/logo.png", MimeType: stringPtr("image/png"), SizeBytes: int64Ptr(0)}
	if !good.validate() {
		t.Fatal("valid image metadata rejected")
	}

	bad := []createRequest{
		{Kind: "unknown", URL: good.URL},
		{Kind: "image", URL: "data:image/png;base64,AA=="},
		{Kind: "image", URL: good.URL, MimeType: stringPtr("video/mp4")},
		{Kind: "image", URL: good.URL, SizeBytes: int64Ptr(-1)},
		{Kind: "image", URL: good.URL, PosterURL: stringPtr("http://cdn.example.com/poster.png")},
		{Kind: "image", URL: good.URL, Title: stringPtr("")},
	}
	for _, request := range bad {
		if request.validate() {
			t.Errorf("invalid metadata accepted: %+v", request)
		}
	}
}

func stringPtr(value string) *string { return &value }
func int64Ptr(value int64) *int64    { return &value }
