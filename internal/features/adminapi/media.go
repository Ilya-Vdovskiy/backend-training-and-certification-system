package adminapi

import (
	"github.com/google/uuid"
	"strings"
)

// UploadedAssetID accepts only an exact internal download URL, never a path or external host.
func UploadedAssetID(value string) (uuid.UUID, bool) {
	const prefix = "/api/v1/admin/media/"
	const suffix = "/content"
	if !strings.HasPrefix(value, prefix) || !strings.HasSuffix(value, suffix) {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(strings.TrimSuffix(strings.TrimPrefix(value, prefix), suffix))
	return id, err == nil && id != uuid.Nil && value == prefix+id.String()+suffix
}
