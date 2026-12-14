// Package resourcescope defines the organization and department boundaries shared
// by learning resources. Empty resource scope means organization-wide visibility.
package resourcescope

import (
	"context"
	"errors"
	"fmt"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
)

var ErrForbidden = errors.New("resource outside permitted subdivisions")
var ErrInvalid = errors.New("invalid subdivisions")

type Queryer interface {
	Query(context.Context, string, ...any) (pool.Rows, error)
	QueryRow(context.Context, string, ...any) pool.Row
}

func ValidIDs(ids []uuid.UUID) bool {
	seen := map[uuid.UUID]bool{}
	for _, id := range ids {
		if id == uuid.Nil || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}
func Contains(ids []uuid.UUID, id uuid.UUID) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}
func Subset(ids, allowed []uuid.UUID) bool {
	for _, id := range ids {
		if !Contains(allowed, id) {
			return false
		}
	}
	return true
}
func CanWrite(p coreauth.Principal, ids []uuid.UUID) bool {
	return p.Role == "owner" || p.Role == "admin" && len(ids) > 0 && Subset(ids, p.SubdivisionIDs)
}
func CanRead(p coreauth.Principal, ids []uuid.UUID) bool {
	if p.Role == "owner" {
		return true
	}
	if p.Role != "admin" {
		return false
	}
	if len(ids) == 0 {
		return true
	}
	for _, id := range ids {
		if Contains(p.SubdivisionIDs, id) {
			return true
		}
	}
	return false
}

// Compatible prevents a resource exposing media that is private to another scope.
func Compatible(resourceIDs, assetIDs []uuid.UUID) bool {
	return len(assetIDs) == 0 || len(resourceIDs) > 0 && Subset(resourceIDs, assetIDs)
}
func Validate(ctx context.Context, q Queryer, p coreauth.Principal, ids []uuid.UUID) error {
	if !ValidIDs(ids) {
		return ErrInvalid
	}
	if !CanWrite(p, ids) {
		return ErrForbidden
	}
	if len(ids) == 0 {
		return nil
	}
	var count int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM lmsapp.subdivisions WHERE organization_id=$1 AND id=ANY($2::uuid[]) AND is_active AND archived_at IS NULL`, p.OrganizationID, ids).Scan(&count); err != nil {
		return err
	}
	if count != len(ids) {
		return ErrInvalid
	}
	return nil
}
func IDs(ctx context.Context, q Queryer, org, id uuid.UUID, table, key string) ([]uuid.UUID, error) {
	rows, err := q.Query(ctx, fmt.Sprintf(`SELECT subdivision_id FROM lmsapp.%s WHERE organization_id=$1 AND %s=$2 ORDER BY subdivision_id`, table, key), org, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []uuid.UUID{}
	for rows.Next() {
		var sid uuid.UUID
		if err = rows.Scan(&sid); err != nil {
			return nil, err
		}
		ids = append(ids, sid)
	}
	return ids, rows.Err()
}
func Check(ctx context.Context, q Queryer, p coreauth.Principal, id uuid.UUID, table, key string, write bool) error {
	ids, err := IDs(ctx, q, p.OrganizationID, id, table, key)
	if err != nil {
		return err
	}
	if write && !CanWrite(p, ids) || !write && !CanRead(p, ids) {
		return ErrForbidden
	}
	return nil
}
func Replace(ctx context.Context, tx pool.Tx, org, id uuid.UUID, ids []uuid.UUID, table, key string) error {
	if _, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM lmsapp.%s WHERE organization_id=$1 AND %s=$2`, table, key), org, id); err != nil {
		return err
	}
	for _, sid := range ids {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`INSERT INTO lmsapp.%s(organization_id,%s,subdivision_id) VALUES($1,$2,$3)`, table, key), org, id, sid); err != nil {
			return err
		}
	}
	return nil
}
func ReadFilter(table, key, alias string, adminArg, idsArg int) string {
	return fmt.Sprintf(` AND (NOT $%d::boolean OR NOT EXISTS(SELECT 1 FROM lmsapp.%s rs WHERE rs.organization_id=%s.organization_id AND rs.%s=%s.id) OR EXISTS(SELECT 1 FROM lmsapp.%s rs WHERE rs.organization_id=%s.organization_id AND rs.%s=%s.id AND rs.subdivision_id=ANY($%d::uuid[])))`, adminArg, table, alias, key, alias, table, alias, key, alias, idsArg)
}

// InSubdivision matches both organization-wide resources and resources explicitly
// available in the given subdivision. The arguments are SQL identifiers or
// expressions supplied by the calling query, never request values.
func InSubdivision(table, key, org, resource, subdivision string) string {
	rows := fmt.Sprintf(" FROM lmsapp.%s s WHERE s.organization_id=%s AND s.%s=%s", table, org, key, resource)
	return "(NOT EXISTS(SELECT 1" + rows + ") OR EXISTS(SELECT 1" + rows + " AND s.subdivision_id=" + subdivision + "))"
}
func Media(ctx context.Context, q Queryer, p coreauth.Principal, assetID uuid.UUID, resourceIDs []uuid.UUID, kind string) error {
	var ids []uuid.UUID
	var actualKind string
	err := q.QueryRow(ctx, `SELECT subdivision_ids,kind::text FROM lmsapp.media_assets WHERE organization_id=$1 AND id=$2`, p.OrganizationID, assetID).Scan(&ids, &actualKind)
	if err != nil {
		return err
	}
	if !CanRead(p, ids) || !Compatible(resourceIDs, ids) || kind != "" && actualKind != kind {
		return ErrForbidden
	}
	return nil
}

// ArchiveStatus is shared by lists whose public state is active or archived.
func ArchiveStatus(raw string) (string, bool) {
	if raw == "" {
		return "active", true
	}
	switch raw {
	case "active", "archived", "all":
		return raw, true
	}
	return "", false
}
