package knowledge

import (
	"context"
	"encoding/json"
	"fmt"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/resourcescope"
	"github.com/google/uuid"
)

func validateAttachments(ctx context.Context, q resourcescope.Queryer, p coreauth.Principal, col uuid.UUID, content json.RawMessage) (json.RawMessage, error) {
	ids, err := resourcescope.IDs(ctx, q, p.OrganizationID, col, "layout_subdivisions", "layout_id")
	if err != nil {
		return nil, err
	}
	return attachmentsForScope(ctx, q, p, ids, content)
}
func attachmentsForScope(ctx context.Context, q resourcescope.Queryer, p coreauth.Principal, scope []uuid.UUID, content json.RawMessage) (json.RawMessage, error) {
	var object map[string]any
	// Legacy array content is retained; new files use the attachments array.
	if err := json.Unmarshal(content, &object); err != nil {
		return content, nil
	}
	raw, present := object["attachments"]
	if !present {
		return content, nil
	}
	attachments, ok := raw.([]any)
	if !ok || len(attachments) > 100 {
		return nil, fmt.Errorf("attachments must be an array of at most 100 files: %w", errInvalid)
	}
	for _, raw := range attachments {
		item, ok := raw.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("invalid attachment: %w", errInvalid)
		}
		rawID, ok := item["media_asset_id"].(string)
		if !ok {
			return nil, fmt.Errorf("attachment media_asset_id required: %w", errInvalid)
		}
		id, err := uuid.Parse(rawID)
		if err != nil || id == uuid.Nil {
			return nil, fmt.Errorf("invalid attachment media_asset_id: %w", errInvalid)
		}
		var ids []uuid.UUID
		var kind, url string
		if err = q.QueryRow(ctx, `SELECT subdivision_ids,kind::text,url FROM lmsapp.media_assets WHERE organization_id=$1 AND id=$2`, p.OrganizationID, id).Scan(&ids, &kind, &url); err != nil {
			return nil, err
		}
		if !resourcescope.CanRead(p, ids) || !resourcescope.Compatible(scope, ids) {
			return nil, resourcescope.ErrForbidden
		}
		if supplied, present := item["kind"]; present && supplied != kind {
			return nil, fmt.Errorf("attachment kind does not match file: %w", errInvalid)
		}
		item["media_asset_id"], item["kind"], item["url"] = id.String(), kind, url
	}
	normalized, err := json.Marshal(object)
	return normalized, err
}
