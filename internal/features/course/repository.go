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
	err := h.db.QueryRow(ctx, `SELECT id,title,description,category::text,status::text,duration,created_at,updated_at,family_id,version,previous_version_id,published_at,published_by,version_notes,(SELECT u.last_name||' '||u.first_name FROM lmsapp.users u WHERE u.organization_id=c.organization_id AND u.id=c.published_by) FROM lmsapp.courses c WHERE c.organization_id=$1 AND c.id=$2`, org, id).Scan(&c.ID, &c.Title, &c.Description, &c.Category, &c.Status, &c.Duration, &c.CreatedAt, &c.UpdatedAt, &c.FamilyID, &c.Version, &c.PreviousVersionID, &c.PublishedAt, &c.PublishedBy, &c.VersionNotes, &c.PublishedByName)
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

func (h *Handler) listRows(ctx context.Context, p coreauth.Principal, limit, offset int, status string) ([]Course, error) {
	org := p.OrganizationID
	rows, err := h.db.Query(ctx, `SELECT c.id,c.title,c.description,c.category::text,c.status::text,c.duration,c.created_at,c.updated_at,c.family_id,c.version,c.previous_version_id,c.published_at,c.published_by,c.version_notes,(SELECT u.last_name||' '||u.first_name FROM lmsapp.users u WHERE u.organization_id=c.organization_id AND u.id=c.published_by),ARRAY(SELECT s.subdivision_id FROM lmsapp.course_subdivisions s WHERE s.organization_id=c.organization_id AND s.course_id=c.id ORDER BY s.subdivision_id) FROM lmsapp.courses c WHERE c.organization_id=$1 AND ($6='all' OR $6='active' AND c.status<>'archived' OR c.status::text=$6)`+resourcescope.ReadFilter("course_subdivisions", "course_id", "c", 4, 5)+` ORDER BY c.created_at DESC,c.id DESC LIMIT $2 OFFSET $3`, org, limit, offset, p.Role == "admin", p.ScopeIDs(), status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Course{}
	for rows.Next() {
		var c Course
		if err := rows.Scan(&c.ID, &c.Title, &c.Description, &c.Category, &c.Status, &c.Duration, &c.CreatedAt, &c.UpdatedAt, &c.FamilyID, &c.Version, &c.PreviousVersionID, &c.PublishedAt, &c.PublishedBy, &c.VersionNotes, &c.PublishedByName, &c.SubdivisionIDs); err != nil {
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
	if create {
		if input.SubdivisionIDs == nil {
			input.SubdivisionIDs = automaticCourseScope(p)
		}
		if err = resourcescope.Validate(ctx, tx, p, input.SubdivisionIDs); err != nil {
			return Course{}, err
		}
		err = tx.QueryRow(ctx, `INSERT INTO lmsapp.courses(organization_id,title,description,category,duration,version_notes) VALUES($1,$2,$3,$4,$5,COALESCE($6,'')) RETURNING id`, org, input.Title, input.Description, input.Category, input.Duration, input.VersionNotes).Scan(&id)
	} else {
		var status string
		err = tx.QueryRow(ctx, `SELECT status::text FROM lmsapp.courses WHERE organization_id=$1 AND id=$2 FOR UPDATE`, org, id).Scan(&status)
		if err != nil {
			return Course{}, err
		}
		if err = resourcescope.Check(ctx, tx, p, id, "course_subdivisions", "course_id", true); err != nil {
			return Course{}, err
		}
		if input.SubdivisionIDs == nil {
			input.SubdivisionIDs, err = resourcescope.IDs(ctx, tx, org, id, "course_subdivisions", "course_id")
			if err != nil {
				return Course{}, err
			}
		}
		if err = resourcescope.Validate(ctx, tx, p, input.SubdivisionIDs); err != nil {
			return Course{}, err
		}
		if status != "draft" {
			return Course{}, fmt.Errorf("published and archived courses are immutable; create a revision: %w", errConflict)
		}
		var published bool
		if err = tx.QueryRow(ctx, `SELECT published_at IS NOT NULL FROM lmsapp.courses WHERE organization_id=$1 AND id=$2`, org, id).Scan(&published); err != nil {
			return Course{}, err
		}
		if published {
			return Course{}, fmt.Errorf("published course is immutable; create a revision: %w", errConflict)
		}
		if status != "archived" {
			var referenced bool
			err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lmsapp.course_assignments WHERE organization_id=$1 AND (course_id=$2 OR exam_id IN(SELECT id FROM lmsapp.exams WHERE organization_id=$1 AND course_id=$2))) OR EXISTS(SELECT 1 FROM lmsapp.user_course_progress WHERE organization_id=$1 AND course_id=$2) OR EXISTS(SELECT 1 FROM lmsapp.exam_attempts WHERE organization_id=$1 AND course_id=$2)`, org, id).Scan(&referenced)
			if err != nil {
				return Course{}, err
			}
			if referenced {
				return Course{}, fmt.Errorf("course has assignments or learning history: %w", errConflict)
			}
		}
		_, err = tx.Exec(ctx, `UPDATE lmsapp.courses SET title=$3,description=$4,category=$5,duration=$6,version_notes=COALESCE($7,version_notes) WHERE organization_id=$1 AND id=$2`, org, id, input.Title, input.Description, input.Category, input.Duration, input.VersionNotes)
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

func (h *Handler) changeStatus(ctx context.Context, p coreauth.Principal, id uuid.UUID, status string, notes ...string) (Course, error) {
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
	if status == "draft" {
		if old != "archived" {
			return Course{}, fmt.Errorf("only archived course can be restored: %w", errConflict)
		}
	} else if old == "archived" {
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
	if status == "archived" {
		var active bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lmsapp.course_assignments a WHERE a.organization_id=$1 AND (a.course_id=$2 OR a.exam_id IN(SELECT id FROM lmsapp.exams WHERE organization_id=$1 AND course_id=$2)) AND a.status IN('assigned','in_progress','overdue')) OR EXISTS(SELECT 1 FROM lmsapp.exam_attempts WHERE organization_id=$1 AND course_id=$2 AND status IN('in_progress','pending_review'))`, org, id).Scan(&active); err != nil {
			return Course{}, err
		}
		if active {
			return Course{}, fmt.Errorf("course has active learning assignments: %w", errConflict)
		}
	}
	var publicationNotes any
	if len(notes) > 0 {
		publicationNotes = notes[0]
	}
	var archivedAt any
	if status == "archived" {
		archivedAt = time.Now().UTC()
	}
	_, err = tx.Exec(ctx, `UPDATE lmsapp.courses SET status=CASE WHEN $3='draft' AND published_at IS NOT NULL THEN 'published'::lmsapp.course_status ELSE $3::lmsapp.course_status END,archived_at=$4,published_at=CASE WHEN $3='published' THEN COALESCE(published_at,NOW()) ELSE published_at END,published_by=CASE WHEN $3='published' THEN COALESCE(published_by,$5) ELSE published_by END,version_notes=COALESCE($6::text,version_notes) WHERE organization_id=$1 AND id=$2`, org, id, status, archivedAt, p.UserID, publicationNotes)
	if err != nil {
		return Course{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return Course{}, err
	}
	return h.load(ctx, p, id)
}

func automaticCourseScope(p coreauth.Principal) []uuid.UUID {
	if p.Role == "admin" {
		return append([]uuid.UUID{}, p.ScopeIDs()...)
	}
	return []uuid.UUID{}
}
func (h *Handler) deleteRow(ctx context.Context, p coreauth.Principal, id uuid.UUID) error {
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var locked uuid.UUID
	if err = tx.QueryRow(ctx, `SELECT id FROM lmsapp.courses WHERE organization_id=$1 AND id=$2 FOR UPDATE`, p.OrganizationID, id).Scan(&locked); err != nil {
		return err
	}
	if err = resourcescope.Check(ctx, tx, p, id, "course_subdivisions", "course_id", true); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT id FROM lmsapp.exams WHERE organization_id=$1 AND course_id=$2 ORDER BY id FOR UPDATE`, p.OrganizationID, id)
	if err != nil {
		return err
	}
	for rows.Next() {
		var exam uuid.UUID
		if err = rows.Scan(&exam); err != nil {
			break
		}
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return err
	}
	var used bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lmsapp.courses WHERE organization_id=$1 AND id=$2 AND published_at IS NOT NULL) OR EXISTS(SELECT 1 FROM lmsapp.course_assignments WHERE organization_id=$1 AND (course_id=$2 OR exam_id IN(SELECT id FROM lmsapp.exams WHERE organization_id=$1 AND course_id=$2))) OR EXISTS(SELECT 1 FROM lmsapp.user_course_progress WHERE organization_id=$1 AND course_id=$2) OR EXISTS(SELECT 1 FROM lmsapp.exam_attempts WHERE organization_id=$1 AND (course_id=$2 OR exam_id IN(SELECT id FROM lmsapp.exams WHERE organization_id=$1 AND course_id=$2))) OR EXISTS(SELECT 1 FROM lmsapp.activity_events WHERE organization_id=$1 AND (course_id=$2 OR exam_id IN(SELECT id FROM lmsapp.exams WHERE organization_id=$1 AND course_id=$2)))`, p.OrganizationID, id).Scan(&used); err != nil {
		return err
	}
	if used {
		return fmt.Errorf("course has learning history or assignments; archive it instead: %w", errConflict)
	}
	if _, err = tx.Exec(ctx, `DELETE FROM lmsapp.exams WHERE organization_id=$1 AND course_id=$2`, p.OrganizationID, id); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM lmsapp.courses WHERE organization_id=$1 AND id=$2`, p.OrganizationID, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
