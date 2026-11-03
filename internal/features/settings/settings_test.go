package settings

import (
	"testing"

	core_http_types "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/types"
)

func TestLocaleAndTimezoneValidation(t *testing.T) {
	for _, value := range []string{"ru-RU", "en-US", "de-DE"} {
		if _, ok := localeValue(value); !ok {
			t.Errorf("valid locale rejected: %s", value)
		}
	}
	for _, value := range []string{"", "und", "ru_RU", "../UTC", "en-US-invalid-tag-123456789"} {
		if _, ok := localeValue(value); ok {
			t.Errorf("invalid locale accepted: %s", value)
		}
	}
	for _, value := range []string{"UTC", "Europe/Moscow", "Asia/Dubai"} {
		if !timezoneOK(value) {
			t.Errorf("valid timezone rejected: %s", value)
		}
	}
	for _, value := range []string{"", "Local", "Europe/Unknown", "../etc/passwd"} {
		if timezoneOK(value) {
			t.Errorf("invalid timezone accepted: %s", value)
		}
	}
}

func TestPatchRejectsExplicitNull(t *testing.T) {
	p := patchRequest{EmailNotifications: core_http_types.Nullable[bool]{}}
	p.EmailNotifications.Set = true
	if p.validate() {
		t.Fatal("explicit null accepted")
	}
}
