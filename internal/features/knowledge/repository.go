package knowledge

import (
	"context"
	"fmt"
	"strings"

	core_postgres_pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
)

func (h *Handler) loadCollection(ctx context.Context, org, id uuid.UUID) (Collection, error) {
	var c Collection
	err := h.db.QueryRow(ctx, `SELECT id,title,subtitle,is_active FROM lmsapp.layouts WHERE organization_id=$1 AND id=$2`, org, id).Scan(&c.ID, &c.Title, &c.Subtitle, &c.IsActive)
	if err != nil {
		return c, err
	}
	c.SubdivisionIDs = []uuid.UUID{}
	rows, err := h.db.Query(ctx, `SELECT subdivision_id FROM lmsapp.layout_subdivisions WHERE organization_id=$1 AND layout_id=$2 ORDER BY subdivision_id`, org, id)
	if err != nil {
		return c, err
	}
	defer rows.Close()
	for rows.Next() {
		var sid uuid.UUID
		if err = rows.Scan(&sid); err != nil {
			return c, err
		}
		c.SubdivisionIDs = append(c.SubdivisionIDs, sid)
	}
	return c, rows.Err()
}

func (h *Handler) listCollectionRows(ctx context.Context, org uuid.UUID, limit, offset int) ([]Collection, error) {
	rows, err := h.db.Query(ctx, `SELECT id,title,subtitle,is_active FROM lmsapp.layouts WHERE organization_id=$1 ORDER BY title,id LIMIT $2 OFFSET $3`, org, limit, offset)
	if err != nil {
		return nil, err
	}
	ids := []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		var title string
		var subtitle *string
		var active bool
		if err = rows.Scan(&id, &title, &subtitle, &active); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	items := make([]Collection, 0, len(ids))
	for _, id := range ids {
		item, err := h.loadCollection(ctx, org, id)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func (h *Handler) saveCollection(ctx context.Context, org, id uuid.UUID, input CollectionInput, create bool) (Collection, error) {
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return Collection{}, err
	}
	defer tx.Rollback(ctx)
	if create {
		err = tx.QueryRow(ctx, `INSERT INTO lmsapp.layouts(organization_id,title,subtitle) VALUES($1,$2,$3) RETURNING id`, org, strings.TrimSpace(input.Title), input.Subtitle).Scan(&id)
	} else {
		var active bool
		err = tx.QueryRow(ctx, `SELECT is_active FROM lmsapp.layouts WHERE organization_id=$1 AND id=$2 FOR UPDATE`, org, id).Scan(&active)
		if err != nil {
			return Collection{}, err
		}
		if !active {
			return Collection{}, fmt.Errorf("archived collection cannot be edited: %w", errConflict)
		}
		_, err = tx.Exec(ctx, `UPDATE lmsapp.layouts SET title=$3,subtitle=$4 WHERE organization_id=$1 AND id=$2`, org, id, strings.TrimSpace(input.Title), input.Subtitle)
		if err == nil {
			_, err = tx.Exec(ctx, `DELETE FROM lmsapp.layout_subdivisions WHERE organization_id=$1 AND layout_id=$2`, org, id)
		}
	}
	if err != nil {
		return Collection{}, err
	}
	for _, sid := range input.SubdivisionIDs {
		tag, e := tx.Exec(ctx, `INSERT INTO lmsapp.layout_subdivisions(organization_id,layout_id,subdivision_id) SELECT $1,$2,id FROM lmsapp.subdivisions WHERE organization_id=$1 AND id=$3 AND is_active=true`, org, id, sid)
		if e != nil {
			return Collection{}, e
		}
		if tag.RowsAffected() != 1 {
			return Collection{}, fmt.Errorf("subdivision not found or inactive: %w", errInvalid)
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return Collection{}, err
	}
	return h.loadCollection(ctx, org, id)
}

func (h *Handler) archiveCollectionRow(ctx context.Context, org, id uuid.UUID) (Collection, error) {
	tag, err := h.db.Exec(ctx, `UPDATE lmsapp.layouts SET is_active=false,archived_at=NOW() WHERE organization_id=$1 AND id=$2 AND is_active=true`, org, id)
	if err != nil {
		return Collection{}, err
	}
	if tag.RowsAffected() == 0 {
		return Collection{}, core_postgres_pool.ErrNoRows
	}
	return h.loadCollection(ctx, org, id)
}

func (h *Handler) loadItem(ctx context.Context, org, col, id uuid.UUID) (Item, error) {
	var item Item
	err := h.db.QueryRow(ctx, `SELECT d.id,d.layout_id,d.item_type,d.name,d.description,d.cooking_method,d.components,d.position FROM lmsapp.dishes d JOIN lmsapp.layouts l ON l.id=d.layout_id AND l.organization_id=d.organization_id WHERE d.organization_id=$1 AND d.layout_id=$2 AND d.id=$3`, org, col, id).Scan(&item.ID, &item.CollectionID, &item.Type, &item.Name, &item.Description, &item.Instructions, &item.Content, &item.Position)
	return item, err
}

func (h *Handler) listItemRows(ctx context.Context, org, col uuid.UUID, limit, offset int) ([]Item, error) {
	var exists bool
	if err := h.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lmsapp.layouts WHERE organization_id=$1 AND id=$2)`, org, col).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, core_postgres_pool.ErrNoRows
	}
	rows, err := h.db.Query(ctx, `SELECT id,layout_id,item_type,name,description,cooking_method,components,position FROM lmsapp.dishes WHERE organization_id=$1 AND layout_id=$2 ORDER BY position,id LIMIT $3 OFFSET $4`, org, col, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Item{}
	for rows.Next() {
		var item Item
		if err = rows.Scan(&item.ID, &item.CollectionID, &item.Type, &item.Name, &item.Description, &item.Instructions, &item.Content, &item.Position); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func lockCollection(ctx context.Context, tx core_postgres_pool.Tx, org, col uuid.UUID) error {
	var active bool
	if err := tx.QueryRow(ctx, `SELECT is_active FROM lmsapp.layouts WHERE organization_id=$1 AND id=$2 FOR UPDATE`, org, col).Scan(&active); err != nil {
		return err
	}
	if !active {
		return fmt.Errorf("collection is archived: %w", errConflict)
	}
	return nil
}

func (h *Handler) saveItem(ctx context.Context, org, col, id uuid.UUID, input ItemInput, create bool) (Item, error) {
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return Item{}, err
	}
	defer tx.Rollback(ctx)
	if err = lockCollection(ctx, tx, org, col); err != nil {
		return Item{}, err
	}
	if create {
		err = tx.QueryRow(ctx, `INSERT INTO lmsapp.dishes(organization_id,layout_id,item_type,name,description,cooking_method,components,position) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, org, col, input.Type, strings.TrimSpace(input.Name), input.Description, input.Instructions, []byte(input.Content), input.Position).Scan(&id)
	} else {
		err = tx.QueryRow(ctx, `UPDATE lmsapp.dishes SET item_type=$4,name=$5,description=$6,cooking_method=$7,components=$8,position=$9 WHERE organization_id=$1 AND layout_id=$2 AND id=$3 RETURNING id`, org, col, id, input.Type, strings.TrimSpace(input.Name), input.Description, input.Instructions, []byte(input.Content), input.Position).Scan(&id)
	}
	if err != nil {
		return Item{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return Item{}, err
	}
	return h.loadItem(ctx, org, col, id)
}

func (h *Handler) deleteItemRow(ctx context.Context, org, col, id uuid.UUID) error {
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = lockCollection(ctx, tx, org, col); err != nil {
		return err
	}
	err = tx.QueryRow(ctx, `DELETE FROM lmsapp.dishes WHERE organization_id=$1 AND layout_id=$2 AND id=$3 RETURNING id`, org, col, id).Scan(&id)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
