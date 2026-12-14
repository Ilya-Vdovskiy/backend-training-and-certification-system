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
	attachments := []any{}
	if raw, present := object["attachments"]; present {
		var ok bool
		attachments, ok = raw.([]any)
		if !ok || len(attachments) > 100 {
			return nil, fmt.Errorf("attachments must be an array of at most 100 files: %w", errInvalid)
		}
	}
	if _, present := object["media_asset_id"]; present {
		attachments = append(attachments, object)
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
	if blocks, _ := object["blocks"].([]any); len(blocks) > 0 {
		for _, raw := range blocks {
			block, ok := raw.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("invalid content block: %w", errInvalid)
			}
			delete(block, "media_url")
			if value, present := block["id"]; !present || value == nil || value == uuid.Nil.String() {
				block["id"] = uuid.NewString()
			}
			if value, present := block["media_asset_id"]; present && value != nil {
				rawID, ok := value.(string)
				id, err := uuid.Parse(rawID)
				if !ok || err != nil || id == uuid.Nil {
					return nil, fmt.Errorf("invalid block media_asset_id: %w", errInvalid)
				}
				kind, _ := block["type"].(string)
				if kind != "video" && kind != "image" && kind != "file" {
					kind = ""
				}
				if err = resourcescope.Media(ctx, q, p, id, scope, kind); err != nil {
					return nil, err
				}
				block["media_asset_id"] = id.String()
			}
		}
	}
	normalized, err := json.Marshal(object)
	return normalized, err
}
