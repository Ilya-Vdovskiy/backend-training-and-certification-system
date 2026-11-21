package course

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/resourcescope"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
)

type cloneInput struct {
	Title string `json:"title"`
	Notes string `json:"notes"`
}

func (h *Handler) revision(w http.ResponseWriter, r *http.Request)   { h.cloneHTTP(w, r, false) }
func (h *Handler) copyCourse(w http.ResponseWriter, r *http.Request) { h.cloneHTTP(w, r, true) }
func (h *Handler) cloneHTTP(w http.ResponseWriter, r *http.Request, independent bool) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	var input cloneInput
	if r.Body != nil && r.ContentLength != 0 {
		if err := adminapi.Decode(r, &input); err != nil {
			writeError(w, 400, "invalid JSON body")
			return
		}
	}
	if utf8.RuneCountInString(input.Notes) > 4000 || utf8.RuneCountInString(strings.TrimSpace(input.Title)) > 100 || !independent && input.Title != "" {
		writeError(w, 400, "invalid title or notes")
		return
	}
	ctx, cancel := contextTimeout(r)
	defer cancel()
	c, err := h.clone(ctx, p, id, independent, input)
	if err != nil {
		respondDB(w, err)
		return
	}
	writeJSON(w, 201, c)
}
func cloneTitle(title string, version int, independent bool, id uuid.UUID) string {
	suffix := fmt.Sprintf(" · v%d", version)
	if independent {
		suffix = " · копия " + id.String()[:8]
	}
	runes := []rune(strings.TrimSpace(title))
	limit := 100 - utf8.RuneCountInString(suffix)
	if len(runes) > limit {
		runes = runes[:limit]
	}
	return string(runes) + suffix
}
func sourceIDs(ctx context.Context, tx pool.Tx, query string, args ...any) ([]uuid.UUID, error) {
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// Every structural identity is allocated by the server. Media is intentionally shared;
// learners, assignments, progress and attempt snapshots are never copied or rewritten.
func (h *Handler) clone(ctx context.Context, p coreauth.Principal, source uuid.UUID, independent bool, input cloneInput) (Course, error) {
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return Course{}, err
	}
	defer tx.Rollback(ctx)
	var family uuid.UUID
	var oldStatus, title string
	var published bool
	if err = tx.QueryRow(ctx, `SELECT family_id,status::text,title,published_at IS NOT NULL FROM lmsapp.courses WHERE organization_id=$1 AND id=$2 FOR UPDATE`, p.OrganizationID, source).Scan(&family, &oldStatus, &title, &published); err != nil {
		return Course{}, err
	}
	if err = resourcescope.Check(ctx, tx, p, source, "course_subdivisions", "course_id", true); err != nil {
		return Course{}, err
	}
	if !independent && !published {
		return Course{}, fmt.Errorf("revision requires a published version: %w", errConflict)
	}
	// Serialize family allocation across different source versions as well as duplicate clicks.
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, p.OrganizationID.String()+family.String()); err != nil {
		return Course{}, err
	}
	version := 1
	id := uuid.New()
	var previous any = source
	if independent {
		family = uuid.New()
		previous = nil
	} else {
		var draft bool
		if err = tx.QueryRow(ctx, `SELECT COALESCE(max(version),0)+1,COALESCE(bool_or(status='draft'),false) FROM lmsapp.courses WHERE organization_id=$1 AND family_id=$2`, p.OrganizationID, family).Scan(&version, &draft); err != nil {
			return Course{}, err
		}
		if draft {
			return Course{}, fmt.Errorf("family already has a draft version: %w", errConflict)
		}
	}
	if input.Title != "" {
		title = strings.TrimSpace(input.Title)
	} else {
		title = cloneTitle(title, version, independent, id)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO lmsapp.courses(id,organization_id,title,description,category,duration,family_id,version,previous_version_id,version_notes) SELECT $3,organization_id,$4,description,category,duration,$5,$6,$7,$8 FROM lmsapp.courses WHERE organization_id=$1 AND id=$2`, p.OrganizationID, source, id, title, family, version, previous, strings.TrimSpace(input.Notes)); err != nil {
		return Course{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO lmsapp.course_subdivisions(organization_id,course_id,subdivision_id) SELECT organization_id,$3,subdivision_id FROM lmsapp.course_subdivisions WHERE organization_id=$1 AND course_id=$2`, p.OrganizationID, source, id); err != nil {
		return Course{}, err
	}
	modules, err := sourceIDs(ctx, tx, `SELECT id FROM lmsapp.course_modules WHERE organization_id=$1 AND course_id=$2 ORDER BY position`, p.OrganizationID, source)
	if err != nil {
		return Course{}, err
	}
	for _, old := range modules {
		fresh := uuid.New()
		if _, err = tx.Exec(ctx, `INSERT INTO lmsapp.course_modules(id,organization_id,course_id,title,description,position) SELECT $3,organization_id,$4,title,description,position FROM lmsapp.course_modules WHERE organization_id=$1 AND id=$2`, p.OrganizationID, old, fresh, id); err != nil {
			return Course{}, err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO lmsapp.lesson_blocks(id,organization_id,course_module_id,media_asset_id,block_type,position,content) SELECT gen_random_uuid(),organization_id,$3,media_asset_id,block_type,position,content FROM lmsapp.lesson_blocks WHERE organization_id=$1 AND course_module_id=$2`, p.OrganizationID, old, fresh); err != nil {
			return Course{}, err
		}
	}
	exams, err := sourceIDs(ctx, tx, `SELECT id FROM lmsapp.exams WHERE organization_id=$1 AND course_id=$2 ORDER BY id`, p.OrganizationID, source)
	if err != nil {
		return Course{}, err
	}
	for _, old := range exams {
		fresh := uuid.New()
		if _, err = tx.Exec(ctx, `INSERT INTO lmsapp.exams(id,organization_id,course_id,title,description,passing_score_percent,max_attempts,time_limit_minutes,is_active,shuffle_questions,shuffle_options) SELECT $3,organization_id,$4,title,description,passing_score_percent,max_attempts,time_limit_minutes,is_active,shuffle_questions,shuffle_options FROM lmsapp.exams WHERE organization_id=$1 AND id=$2`, p.OrganizationID, old, fresh, id); err != nil {
			return Course{}, err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO lmsapp.exam_subdivisions(organization_id,exam_id,subdivision_id) SELECT organization_id,$3,subdivision_id FROM lmsapp.exam_subdivisions WHERE organization_id=$1 AND exam_id=$2`, p.OrganizationID, old, fresh); err != nil {
			return Course{}, err
		}
		questions, e := sourceIDs(ctx, tx, `SELECT id FROM lmsapp.questions WHERE organization_id=$1 AND exam_id=$2 ORDER BY position`, p.OrganizationID, old)
		if e != nil {
			return Course{}, e
		}
		for _, oldQ := range questions {
			newQ := uuid.New()
			if _, err = tx.Exec(ctx, `INSERT INTO lmsapp.questions(id,organization_id,exam_id,type,question_text,explanation,position,points) SELECT $3,organization_id,$4,type,question_text,explanation,position,points FROM lmsapp.questions WHERE organization_id=$1 AND id=$2`, p.OrganizationID, oldQ, newQ, fresh); err != nil {
				return Course{}, err
			}
			if _, err = tx.Exec(ctx, `INSERT INTO lmsapp.question_options(id,organization_id,question_id,option_text,position,is_correct) SELECT gen_random_uuid(),organization_id,$3,option_text,position,is_correct FROM lmsapp.question_options WHERE organization_id=$1 AND question_id=$2`, p.OrganizationID, oldQ, newQ); err != nil {
				return Course{}, err
			}
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return Course{}, err
	}
	return h.load(ctx, p, id)
}
func (h *Handler) versions(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	ctx, cancel := contextTimeout(r)
	defer cancel()
	c, err := h.load(ctx, p, id)
	if err != nil {
		respondDB(w, err)
		return
	}
	rows, err := h.db.Query(ctx, `SELECT id FROM lmsapp.courses WHERE organization_id=$1 AND family_id=$2 ORDER BY version DESC`, p.OrganizationID, c.FamilyID)
	if err != nil {
		respondDB(w, err)
		return
	}
	ids := []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		if err = rows.Scan(&id); err != nil {
			break
		}
		ids = append(ids, id)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		respondDB(w, err)
		return
	}
	out := []Course{}
	for _, id := range ids {
		c, e := h.load(ctx, p, id)
		if e == resourcescope.ErrForbidden {
			continue
		}
		if e != nil {
			respondDB(w, e)
			return
		}
		c.Modules = nil
		out = append(out, c)
	}
	writeJSON(w, 200, map[string]any{"items": out})
}
