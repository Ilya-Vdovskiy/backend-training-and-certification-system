package course

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

func (h *Handler) load(ctx context.Context, org, id uuid.UUID) (Course, error) {
	var c Course
	err := h.db.QueryRow(ctx, `SELECT id,title,description,category::text,status::text,duration,created_at,updated_at FROM lmsapp.courses WHERE organization_id=$1 AND id=$2`, org, id).Scan(&c.ID, &c.Title, &c.Description, &c.Category, &c.Status, &c.Duration, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return c, err
	}
	c.Modules = []Module{}
	rows, err := h.db.Query(ctx, `SELECT id,title,description,position FROM lmsapp.course_modules WHERE organization_id=$1 AND course_id=$2 ORDER BY position`, org, id)
	if err != nil {
		return c, err
	}
	for rows.Next() {
		var m Module
		if err = rows.Scan(&m.ID, &m.Title, &m.Description, &m.Position); err != nil {
			break
		}
		c.Modules = append(c.Modules, m)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return c, err
	}
	for i := range c.Modules {
		c.Modules[i].Blocks = []Block{}
		br, e := h.db.Query(ctx, `SELECT id,media_asset_id,block_type::text,position,content FROM lmsapp.lesson_blocks WHERE organization_id=$1 AND course_module_id=$2 ORDER BY position`, org, c.Modules[i].ID)
		if e != nil {
			return c, e
		}
		for br.Next() {
			var b Block
			if e = br.Scan(&b.ID, &b.MediaAssetID, &b.Type, &b.Position, &b.Content); e != nil {
				break
			}
			c.Modules[i].Blocks = append(c.Modules[i].Blocks, b)
		}
		if e == nil {
			e = br.Err()
		}
		br.Close()
		if e != nil {
			return c, e
		}
	}
	return c, nil
}

func (h *Handler) listRows(ctx context.Context, org uuid.UUID, limit, offset int) ([]Course, error) {
	rows, err := h.db.Query(ctx, `SELECT id,title,description,category::text,status::text,duration,created_at,updated_at FROM lmsapp.courses WHERE organization_id=$1 ORDER BY created_at DESC,id DESC LIMIT $2 OFFSET $3`, org, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Course{}
	for rows.Next() {
		var c Course
		if err := rows.Scan(&c.ID, &c.Title, &c.Description, &c.Category, &c.Status, &c.Duration, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, c)
	}
	return items, rows.Err()
}

func (h *Handler) save(ctx context.Context, org uuid.UUID, id uuid.UUID, input Input, create bool) (Course, error) {
	input.Title = strings.TrimSpace(input.Title)
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return Course{}, err
	}
	defer tx.Rollback(ctx)
	if create {
		err = tx.QueryRow(ctx, `INSERT INTO lmsapp.courses(organization_id,title,description,category,duration) VALUES($1,$2,$3,$4,$5) RETURNING id`, org, input.Title, input.Description, input.Category, input.Duration).Scan(&id)
	} else {
		var status string
		err = tx.QueryRow(ctx, `SELECT status::text FROM lmsapp.courses WHERE organization_id=$1 AND id=$2 FOR UPDATE`, org, id).Scan(&status)
		if err != nil {
			return Course{}, err
		}
		if status == "archived" {
			return Course{}, fmt.Errorf("archived course cannot be edited: %w", errConflict)
		}
		if status == "published" {
			var referenced bool
			err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lmsapp.course_assignments WHERE organization_id=$1 AND course_id=$2) OR EXISTS(SELECT 1 FROM lmsapp.user_course_progress WHERE organization_id=$1 AND course_id=$2) OR EXISTS(SELECT 1 FROM lmsapp.exam_attempts WHERE organization_id=$1 AND course_id=$2)`, org, id).Scan(&referenced)
			if err != nil {
				return Course{}, err
			}
			if referenced {
				return Course{}, fmt.Errorf("published course has assignments or progress: %w", errConflict)
			}
		}
		_, err = tx.Exec(ctx, `UPDATE lmsapp.courses SET title=$3,description=$4,category=$5,duration=$6 WHERE organization_id=$1 AND id=$2`, org, id, input.Title, input.Description, input.Category, input.Duration)
		if err == nil {
			_, err = tx.Exec(ctx, `DELETE FROM lmsapp.course_modules WHERE organization_id=$1 AND course_id=$2`, org, id)
		}
	}
	if err != nil {
		return Course{}, err
	}
	for _, m := range input.Modules {
		var mid uuid.UUID
		err = tx.QueryRow(ctx, `INSERT INTO lmsapp.course_modules(organization_id,course_id,title,description,position) VALUES($1,$2,$3,$4,$5) RETURNING id`, org, id, strings.TrimSpace(m.Title), m.Description, m.Position).Scan(&mid)
		if err != nil {
			return Course{}, err
		}
		for _, b := range m.Blocks {
			_, err = tx.Exec(ctx, `INSERT INTO lmsapp.lesson_blocks(organization_id,course_module_id,media_asset_id,block_type,position,content) VALUES($1,$2,$3,$4,$5,$6)`, org, mid, b.MediaAssetID, b.Type, b.Position, []byte(b.Content))
			if err != nil {
				return Course{}, err
			}
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return Course{}, err
	}
	return h.load(ctx, org, id)
}

func (h *Handler) changeStatus(ctx context.Context, org, id uuid.UUID, status string) (Course, error) {
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return Course{}, err
	}
	defer tx.Rollback(ctx)
	var old string
	if err = tx.QueryRow(ctx, `SELECT status::text FROM lmsapp.courses WHERE organization_id=$1 AND id=$2 FOR UPDATE`, org, id).Scan(&old); err != nil {
		return Course{}, err
	}
	if old == "archived" {
		return Course{}, fmt.Errorf("course already archived: %w", errConflict)
	}
	if status == "published" {
		if old != "draft" {
			return Course{}, fmt.Errorf("only draft course can be published: %w", errConflict)
		}
		var count int
		if err = tx.QueryRow(ctx, `SELECT COUNT(*) FROM lmsapp.course_modules WHERE organization_id=$1 AND course_id=$2`, org, id).Scan(&count); err != nil {
			return Course{}, err
		}
		if count == 0 {
			return Course{}, fmt.Errorf("course requires at least one module: %w", errInvalid)
		}
	}
	var archivedAt any
	if status == "archived" {
		archivedAt = time.Now().UTC()
	}
	_, err = tx.Exec(ctx, `UPDATE lmsapp.courses SET status=$3,archived_at=$4 WHERE organization_id=$1 AND id=$2`, org, id, status, archivedAt)
	if err != nil {
		return Course{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return Course{}, err
	}
	return h.load(ctx, org, id)
}
