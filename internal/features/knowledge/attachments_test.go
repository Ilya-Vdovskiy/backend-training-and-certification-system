package knowledge

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/resourcescope"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
)

type attachmentQuery struct {
	resourcescope.Queryer
	org   uuid.UUID
	scope []uuid.UUID
}

func (q attachmentQuery) QueryRow(_ context.Context, _ string, args ...any) pool.Row {
	return attachmentRow{scope: q.scope, missing: args[0].(uuid.UUID) != q.org}
}

type attachmentRow struct {
	scope   []uuid.UUID
	missing bool
}

func (r attachmentRow) Scan(dest ...any) error {
	if r.missing {
		return pool.ErrNoRows
	}
	*dest[0].(*[]uuid.UUID) = r.scope
	*dest[1].(*string) = "image"
	if len(dest) > 2 {
		*dest[2].(*string) = "/api/v1/admin/media/canonical/content"
	}
	return nil
}
func TestKnowledgeAttachmentsRespectTenantAndVisibility(t *testing.T) {
	org, own, foreign, file := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	payload := json.RawMessage(`{"text":"Existing paragraph","attachments":[{"media_asset_id":"` + file.String() + `","kind":"image","url":"javascript:bad"}]}`)
	p := coreauth.Principal{Role: "admin", OrganizationID: org, SubdivisionIDs: []uuid.UUID{own}}
	for _, tc := range []struct {
		name          string
		p             coreauth.Principal
		target, media []uuid.UUID
		dbOrg         uuid.UUID
		want          error
	}{{"own file", p, []uuid.UUID{own}, []uuid.UUID{own}, org, nil}, {"foreign department file", p, []uuid.UUID{own}, []uuid.UUID{foreign}, org, resourcescope.ErrForbidden}, {"foreign organization file", p, []uuid.UUID{own}, nil, uuid.New(), pool.ErrNoRows}, {"owner cannot widen private attachment", coreauth.Principal{Role: "owner", OrganizationID: org}, nil, []uuid.UUID{own}, org, resourcescope.ErrForbidden}} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := attachmentsForScope(context.Background(), attachmentQuery{org: tc.dbOrg, scope: tc.media}, tc.p, tc.target, payload)
			if !errors.Is(err, tc.want) {
				t.Fatalf("error=%v,want%v", err, tc.want)
			}
			if err == nil {
				var value map[string]any
				_ = json.Unmarshal(result, &value)
				attachment := value["attachments"].([]any)[0].(map[string]any)
				if value["text"] != "Existing paragraph" || attachment["url"] != "/api/v1/admin/media/canonical/content" {
					t.Fatal("content lost or untrusted file URL retained")
				}
			}
		})
	}
}

func TestKnowledgeBlocksUseCourseValidationAndFileScope(t *testing.T) {
	org, subdivision, file := uuid.New(), uuid.New(), uuid.New()
	p := coreauth.Principal{Role: "owner", OrganizationID: org}
	content := json.RawMessage(`{"blocks":[{"type":"image","position":1,"content":{"caption":"Фото"},"media_asset_id":"` + file.String() + `","media_url":"https://test.invalid/untrusted"}]}`)
	input := ItemInput{Name: "Материал", Position: 1, Content: content}
	if err := input.Validate(); err != nil {
		t.Fatalf("valid content block: %v", err)
	}

	q := attachmentQuery{org: org, scope: []uuid.UUID{subdivision}}
	if _, err := attachmentsForScope(context.Background(), q, p, nil, content); !errors.Is(err, resourcescope.ErrForbidden) {
		t.Fatalf("private image accepted in unscoped material: %v", err)
	}
	scope := []uuid.UUID{subdivision}
	normalized, err := attachmentsForScope(context.Background(), q, p, scope, content)
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Blocks []struct {
			ID       uuid.UUID `json:"id"`
			AssetID  uuid.UUID `json:"media_asset_id"`
			MediaURL string    `json:"media_url"`
		} `json:"blocks"`
	}
	if err = json.Unmarshal(normalized, &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Blocks) != 1 || result.Blocks[0].ID == uuid.Nil || result.Blocks[0].AssetID != file || result.Blocks[0].MediaURL != "" {
		t.Fatalf("unexpected normalized block: %s", normalized)
	}

	input.Content = json.RawMessage(`{"blocks":[{"type":"checklist","position":1,"content":{"items":[]}}]}`)
	if err = input.Validate(); err == nil {
		t.Fatal("material accepts an invalid checklist")
	}
}
