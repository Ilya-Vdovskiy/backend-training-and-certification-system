package analytics

import (
	"net/http"
	"strings"
	"time"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/google/uuid"
)

// Filters use UTC calendar dates. To is inclusive in the HTTP API and exclusive in SQL.
type filters struct {
	userID        *uuid.UUID
	subdivisionID *uuid.UUID
	courseID      *uuid.UUID
	from          *time.Time
	toExclusive   *time.Time
}

func parseFilters(r *http.Request) (filters, bool) {
	query := r.URL.Query()
	for _, name := range []string{"user_id", "subdivision_id", "course_id", "from", "to"} {
		if values, exists := query[name]; exists && len(values) != 1 {
			return filters{}, false
		}
	}
	var f filters
	for _, field := range []struct {
		name string
		dst  **uuid.UUID
	}{
		{"user_id", &f.userID},
		{"subdivision_id", &f.subdivisionID},
		{"course_id", &f.courseID},
	} {
		raw := query.Get(field.name)
		if raw == "" {
			if _, exists := query[field.name]; exists {
				return filters{}, false
			}
			continue
		}
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil {
			return filters{}, false
		}
		*field.dst = &id
	}
	fromRaw, toRaw := query.Get("from"), query.Get("to")
	_, fromPresent := query["from"]
	_, toPresent := query["to"]
	if fromPresent != toPresent {
		return filters{}, false
	}
	if fromPresent {
		if len(fromRaw) != len("2006-01-02") || len(toRaw) != len("2006-01-02") ||
			strings.TrimSpace(fromRaw) != fromRaw || strings.TrimSpace(toRaw) != toRaw {
			return filters{}, false
		}
		from, err := time.Parse("2006-01-02", fromRaw)
		if err != nil {
			return filters{}, false
		}
		to, err := time.Parse("2006-01-02", toRaw)
		if err != nil || to.Before(from) {
			return filters{}, false
		}
		end := to.AddDate(0, 0, 1)
		if end.Sub(from) > 366*24*time.Hour {
			return filters{}, false
		}
		f.from, f.toExclusive = &from, &end
	}
	return f, true
}

func (f filters) args(p coreauth.Principal) []any {
	return []any{p.OrganizationID, uuidValue(f.userID), uuidValue(f.subdivisionID), uuidValue(f.courseID), timeValue(f.from), timeValue(f.toExclusive), p.ScopeIDs()}
}

func uuidValue(value *uuid.UUID) any {
	if value == nil {
		return nil
	}
	return value.String()
}

func timeValue(value *time.Time) any {
	if value == nil {
		return nil
	}
	return *value
}
