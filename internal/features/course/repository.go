package course

import (
	"context"
	"fmt"
	"strings"
	"time"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/resourcescope"
	"github.com/google/uuid"
)

func (h *Handler) load(ctx context.Context, p coreauth.Principal, id uuid.UUID) (Course, error) {
	org := p.OrganizationID
	var c Course
	err := h.db.QueryRow(ctx, `SELECT id,title,description,category::text,status::text,duration,created_at,updated_at FROM lmsapp.courses WHERE organization_id=$1 AND id=$2`, org, id).Scan(&c.ID, &c.Title, &c.Description, &c.Category, &c.Status, &c.Duration, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return c, err
	}
	c.SubdivisionIDs, err = resourcescope.IDs(ctx, h.db, org, id, "course_subdivisions", "course_id")
	if err != nil {
		return c, err
	}
	if !resourcescope.CanRead(p, c.SubdivisionIDs) {
		return c, resourcescope.ErrForbidden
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

func (h *Handler) listRows(ctx context.Context, p coreauth.Principal, limit, offset int) ([]Course, error) {
	org := p.OrganizationID
	rows, err := h.db.Query(ctx, `SELECT c.id,c.title,c.description,c.category::text,c.status::text,c.duration,c.created_at,c.updated_at,ARRAY(SELECT s.subdivision_id FROM lmsapp.course_subdivisions s WHERE s.organization_id=c.organization_id AND s.course_id=c.id ORDER BY s.subdivision_id) FROM lmsapp.courses c WHERE c.organization_id=$1`+resourcescope.ReadFilter("course_subdivisions", "course_id", "c", 4, 5)+` ORDER BY c.created_at DESC,c.id DESC LIMIT $2 OFFSET $3`, org, limit, offset, p.Role == "admin", p.ScopeIDs())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Course{}
	for rows.Next() {
		var c Course
		if err := rows.Scan(&c.ID, &c.Title, &c.Description, &c.Category, &c.Status, &c.Duration, &c.CreatedAt, &c.UpdatedAt, &c.SubdivisionIDs); err != nil {
			return nil, err
		}
		items = append(items, c)
	}
	return items, rows.Err()
}

func (h *Handler) save(ctx context.Context, p coreauth.Principal, id uuid.UUID, input Input, create bool) (Course, error) {
	org := p.OrganizationID
	input.Title = strings.TrimSpace(input.Title)
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return Course{}, err
	}
	defer tx.Rollback(ctx)
	if err = resourcescope.Validate(ctx, tx, p, input.SubdivisionIDs); err != nil {
		return Course{}, err
	}
	if create {
		err = tx.QueryRow(ctx, `INSERT INTO lmsapp.courses(organization_id,title,description,category,duration) VALUES($1,$2,$3,$4,$5) RETURNING id`, org, input.Title, input.Description, input.Category, input.Duration).Scan(&id)
	} else {
		var status string
		err = tx.QueryRow(ctx, `SELECT status::text FROM lmsapp.courses WHERE organization_id=$1 AND id=$2 FOR UPDATE`, org, id).Scan(&status)
		if err != nil {
			return Course{}, err
		}
		if err = resourcescope.Check(ctx, tx, p, id, "course_subdivisions", "course_id", true); err != nil {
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
	if err = resourcescope.Replace(ctx, tx, org, id, input.SubdivisionIDs, "course_subdivisions", "course_id"); err != nil {
		return Course{}, err
	}
	// Linked tests follow the course's visibility when its scope changes.
	if _, err = tx.Exec(ctx, `DELETE FROM lmsapp.exam_subdivisions s USING lmsapp.exams e WHERE s.organization_id=$1 AND e.organization_id=s.organization_id AND e.id=s.exam_id AND e.course_id=$2`, org, id); err != nil {
		return Course{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO lmsapp.exam_subdivisions(organization_id,exam_id,subdivision_id) SELECT e.organization_id,e.id,s.subdivision_id FROM lmsapp.exams e JOIN lmsapp.course_subdivisions s ON s.organization_id=e.organization_id AND s.course_id=e.course_id WHERE e.organization_id=$1 AND e.course_id=$2`, org, id); err != nil {
		return Course{}, err
	}
	for _, m := range input.Modules {
		var mid uuid.UUID
		err = tx.QueryRow(ctx, `INSERT INTO lmsapp.course_modules(organization_id,course_id,title,description,position) VALUES($1,$2,$3,$4,$5) RETURNING id`, org, id, strings.TrimSpace(m.Title), m.Description, m.Position).Scan(&mid)
		if err != nil {
			return Course{}, err
		}
		for _, b := range m.Blocks {
			if b.MediaAssetID != nil {
				kind := b.Type
				if kind != "video" && kind != "image" && kind != "file" {
					kind = ""
				}
				if err = resourcescope.Media(ctx, tx, p, *b.MediaAssetID, input.SubdivisionIDs, kind); err != nil {
					return Course{}, err
				}
			}
			_, err = tx.Exec(ctx, `INSERT INTO lmsapp.lesson_blocks(organization_id,course_module_id,media_asset_id,block_type,position,content) VALUES($1,$2,$3,$4,$5,$6)`, org, mid, b.MediaAssetID, b.Type, b.Position, []byte(b.Content))
			if err != nil {
				return Course{}, err
			}
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return Course{}, err
	}
	return h.load(ctx, p, id)
}

func (h *Handler) changeStatus(ctx context.Context, p coreauth.Principal, id uuid.UUID, status string) (Course, error) {
	org := p.OrganizationID
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return Course{}, err
	}
	defer tx.Rollback(ctx)
	var old string
	if err = tx.QueryRow(ctx, `SELECT status::text FROM lmsapp.courses WHERE organization_id=$1 AND id=$2 FOR UPDATE`, org, id).Scan(&old); err != nil {
		return Course{}, err
	}
	if err = resourcescope.Check(ctx, tx, p, id, "course_subdivisions", "course_id", true); err != nil {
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
		var emptyModules bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lmsapp.course_modules m WHERE m.organization_id=$1 AND m.course_id=$2 AND NOT EXISTS(SELECT 1 FROM lmsapp.lesson_blocks b WHERE b.organization_id=m.organization_id AND b.course_module_id=m.id))`, org, id).Scan(&emptyModules); err != nil {
			return Course{}, err
		}
		if emptyModules {
			return Course{}, fmt.Errorf("every module requires at least one block: %w", errInvalid)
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
	return h.load(ctx, p, id)
}
