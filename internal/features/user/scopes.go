package user

import (
	"context"
	"fmt"
	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/resourcescope"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
	"strings"
)

func appendUnique(ids []uuid.UUID, id uuid.UUID) []uuid.UUID {
	out := append([]uuid.UUID{}, ids...)
	if !resourcescope.Contains(out, id) {
		out = append(out, id)
	}
	return out
}
func localAssetID(value string) (uuid.UUID, bool) {
	const prefix = "/api/v1/admin/media/"
	const suffix = "/content"
	if !strings.HasPrefix(value, prefix) || !strings.HasSuffix(value, suffix) {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(strings.TrimSuffix(strings.TrimPrefix(value, prefix), suffix))
	return id, err == nil && id != uuid.Nil && value == prefix+id.String()+suffix
}
func validateAvatar(ctx context.Context, q resourcescope.Queryer, p coreauth.Principal, value *string, ids []uuid.UUID) error {
	if value == nil {
		return nil
	}
	id, ok := localAssetID(*value)
	if !ok {
		return fmt.Errorf("uploaded image required")
	}
	return resourcescope.Media(ctx, q, p, id, ids, "image")
}
func replaceScopes(ctx context.Context, tx pool.Tx, org, id uuid.UUID, ids []uuid.UUID) error {
	if _, err := tx.Exec(ctx, `DELETE FROM lmsapp.admin_subdivisions WHERE organization_id=$1 AND user_id=$2 AND NOT(subdivision_id=ANY($3::uuid[]))`, org, id, ids); err != nil {
		return err
	}
	for _, sub := range ids {
		if _, err := tx.Exec(ctx, `INSERT INTO lmsapp.admin_subdivisions(organization_id,user_id,subdivision_id) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, org, id, sub); err != nil {
			return err
		}
	}
	return nil
}
func (h *Handler) loadScopes(ctx context.Context, items []User) error {
	ids := []uuid.UUID{}
	for i := range items {
		items[i].SubdivisionIDs = []uuid.UUID{}
		if items[i].Role == "admin" {
			ids = append(ids, items[i].ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := h.pool.Query(ctx, `SELECT user_id,array_agg(subdivision_id ORDER BY subdivision_id) FROM lmsapp.admin_subdivisions WHERE user_id=ANY($1::uuid[]) GROUP BY user_id`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var scope []uuid.UUID
		if err := rows.Scan(&id, &scope); err != nil {
			return err
		}
		for i := range items {
			if items[i].ID == id {
				items[i].SubdivisionIDs = scope
			}
		}
	}
	return rows.Err()
}
