package analytics

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestSafeCSVText(t *testing.T) {
	tests := []struct{ input, want string }{
		{"=HYPERLINK(\"https://example.test\")", "'=HYPERLINK(\"https://example.test\")"},
		{" \t+SUM(1,2)", "' \t+SUM(1,2)"},
		{"-2", "'-2"},
		{"@NOW()", "'@NOW()"},
		{"Курс = безопасность", "Курс = безопасность"},
	}
	for _, test := range tests {
		if got := safeCSVText(test.input); got != test.want {
			t.Errorf("safeCSVText(%q) = %q, want %q", test.input, got, test.want)
		}
	}
}

func TestParseFilters(t *testing.T) {
	userID := uuid.NewString()
	tests := []struct {
		name  string
		query string
		valid bool
	}{
		{"empty", "", true},
		{"all fields", "user_id=" + userID + "&subdivision_id=" + uuid.NewString() + "&course_id=" + uuid.NewString() + "&from=2024-01-01&to=2024-12-31", true},
		{"one day", "from=2026-11-03&to=2026-11-03", true},
		{"missing to", "from=2026-11-03", false},
		{"missing from", "to=2026-11-03", false},
		{"reverse", "from=2026-11-04&to=2026-11-03", false},
		{"too long", "from=2024-01-01&to=2025-01-02", false},
		{"bad date", "from=2026-02-30&to=2026-03-01", false},
		{"bad uuid", "user_id=invalid", false},
		{"empty uuid", "user_id=", false},
		{"duplicate user", "user_id=" + userID + "&user_id=" + uuid.NewString(), false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/admin/reports?"+test.query, nil)
			filters, ok := parseFilters(r)
			if ok != test.valid {
				t.Fatalf("valid = %v, want %v", ok, test.valid)
			}
			if test.name == "one day" && filters.toExclusive.Sub(*filters.from) != 24*time.Hour {
				t.Fatal("inclusive to date was not converted to an exclusive next day")
			}
		})
	}
}
