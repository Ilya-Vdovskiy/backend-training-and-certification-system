package learning

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
)

func TestEmployeeKnowledgeUsesScopedAssetLinks(t *testing.T) {
	restricted, external, uploaded := uuid.New(), uuid.New(), uuid.New()
	snapshot := json.RawMessage(`{"attachments":[
		{"media_asset_id":"` + restricted.String() + `","url":"https://files.example.test/old"},
		{"media_asset_id":"` + external.String() + `","url":"https://files.example.test/stale"},
		{"media_asset_id":"` + uploaded.String() + `","url":"/api/v1/admin/media/` + uploaded.String() + `/content"}
	],"blocks":[
		{"type":"image","media_asset_id":"` + restricted.String() + `","media_url":"https://files.example.test/old"},
		{"type":"image","media_asset_id":"` + uploaded.String() + `","media_url":"/api/v1/admin/media/` + uploaded.String() + `/content"}
	]}`)
	externalURL := "https://files.example.test/handbook"
	uploadedURL := "/api/v1/employee/media/" + uploaded.String() + "/content"
	raw := employeeAttachments(snapshot, map[uuid.UUID]string{external: externalURL, uploaded: uploadedURL})
	var result struct {
		Attachments []struct {
			ID  *uuid.UUID `json:"media_asset_id"`
			URL string     `json:"url"`
		} `json:"attachments"`
		Blocks []struct {
			ID  *uuid.UUID `json:"media_asset_id"`
			URL string     `json:"media_url"`
		} `json:"blocks"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Attachments) != 3 || result.Attachments[0].ID != nil || result.Attachments[0].URL != "" ||
		result.Attachments[1].URL != externalURL || result.Attachments[2].URL != uploadedURL {
		t.Fatalf("unexpected employee attachments: %s", raw)
	}
	if len(result.Blocks) != 2 || result.Blocks[0].ID != nil || result.Blocks[0].URL != "" || result.Blocks[1].URL != uploadedURL {
		t.Fatalf("unexpected employee block media: %s", raw)
	}
}
