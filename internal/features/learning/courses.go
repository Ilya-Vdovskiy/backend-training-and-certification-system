package learning

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/media"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
)

type CourseSummary struct {
	PublishedAt        *time.Time  `json:"published_at"`
	ID                 uuid.UUID   `json:"id"`
	Title              string      `json:"title"`
	Description        *string     `json:"description"`
	Category           string      `json:"category"`
	Duration           *int        `json:"duration"`
	ProgressPercent    int         `json:"progress_percent"`
	ProgressStatus     string      `json:"progress_status"`
	DueAt              *time.Time  `json:"due_at"`
	CompletedAt        *time.Time  `json:"completed_at"`
	CompletedBlocks    int         `json:"completed_blocks"`
	TotalBlocks        int         `json:"total_blocks"`
	NextBlockID        *uuid.UUID  `json:"next_block_id"`
	LinkedExamIDs      []uuid.UUID `json:"linked_exam_ids"`
	CompletedExams     int         `json:"completed_exams"`
	TotalExams         int         `json:"total_exams"`
	MaterialsCompleted bool        `json:"materials_completed"`
}
type Block struct {
	ID           uuid.UUID       `json:"id"`
	Type         string          `json:"type"`
	Position     int             `json:"position"`
	Content      json.RawMessage `json:"content"`
	MediaAssetID *uuid.UUID      `json:"media_asset_id"`
	MediaURL     *string         `json:"media_url"`
	Completed    bool            `json:"completed"`
}
type Module struct {
	ID              uuid.UUID `json:"id"`
	Title           string    `json:"title"`
	Description     *string   `json:"description"`
	Position        int       `json:"position"`
	ProgressStatus  string    `json:"progress_status"`
	ProgressPercent int       `json:"progress_percent"`
	Blocks          []Block   `json:"blocks"`
}
type CourseDetail struct {
	CourseSummary
	Modules             []Module   `json:"modules"`
	ProgramEnrollmentID *uuid.UUID `json:"program_enrollment_id,omitempty"`
}

const courseSummarySelect = `SELECT c.id,c.title,c.description,c.category::text,c.duration,c.published_at,COALESCE(p.progress_percent,0),COALESCE(p.status::text,'not_started'),
 (SELECT min(a.due_at) FROM assigned a LEFT JOIN lmsapp.exams e ON e.id=a.exam_id AND e.organization_id=$1 WHERE a.course_id=c.id OR e.course_id=c.id),p.completed_at,
 (SELECT count(*)::int FROM lmsapp.user_course_progress done JOIN lmsapp.active_lesson_blocks b ON b.id=done.lesson_block_id AND b.organization_id=$1 JOIN lmsapp.active_course_modules m ON m.id=b.course_module_id AND m.organization_id=$1 WHERE done.organization_id=$1 AND done.user_id=$2 AND done.course_id=c.id AND done.status='completed' AND m.course_id=c.id),
 (SELECT count(*)::int FROM lmsapp.active_lesson_blocks b JOIN lmsapp.active_course_modules m ON m.id=b.course_module_id AND m.organization_id=$1 WHERE b.organization_id=$1 AND m.course_id=c.id),
 (SELECT b.id FROM lmsapp.active_lesson_blocks b JOIN lmsapp.active_course_modules m ON m.id=b.course_module_id AND m.organization_id=$1 WHERE b.organization_id=$1 AND m.course_id=c.id AND NOT EXISTS(SELECT 1 FROM lmsapp.user_course_progress done WHERE done.organization_id=$1 AND done.user_id=$2 AND done.lesson_block_id=b.id AND done.status='completed') ORDER BY m.position,b.position,b.id LIMIT 1),
 ARRAY(SELECT e.id FROM visible_exams e WHERE e.course_id=c.id ORDER BY e.id),
 (SELECT count(*)::int FROM visible_exams e WHERE e.course_id=c.id AND EXISTS(SELECT 1 FROM lmsapp.exam_attempts a WHERE a.organization_id=$1 AND a.user_id=$2 AND a.exam_id=e.id AND a.status='passed'))
 FROM visible_courses c LEFT JOIN lmsapp.user_course_progress p ON p.organization_id=$1 AND p.user_id=$2 AND p.course_id=c.id AND p.module_id IS NULL AND p.lesson_block_id IS NULL`

func scanCourse(row pool.Row) (CourseSummary, error) {
	var c CourseSummary
	err := row.Scan(&c.ID, &c.Title, &c.Description, &c.Category, &c.Duration, &c.PublishedAt, &c.ProgressPercent, &c.ProgressStatus, &c.DueAt, &c.CompletedAt, &c.CompletedBlocks, &c.TotalBlocks, &c.NextBlockID, &c.LinkedExamIDs, &c.CompletedExams)
	c.TotalExams = len(c.LinkedExamIDs)
	c.MaterialsCompleted = c.TotalBlocks > 0 && c.CompletedBlocks == c.TotalBlocks
	return c, err
}
func (h *Handler) courses(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	page, err := pagination(r)
	if err != nil {
		respond(w, err)
		return
	}
	q, err := search(r)
	if err != nil {
		respond(w, err)
		return
	}
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "all"
	}
	if status != "all" && status != "not_started" && status != "in_progress" && status != "completed" {
		respond(w, invalid("invalid course status"))
		return
	}
	category := r.URL.Query().Get("category")
	if category != "" && category != "mandatory" && category != "urgent" && category != "additional" {
		respond(w, invalid("invalid category"))
		return
	}
	ctx, cancel := h.requestContext(r)
	defer cancel()
	const filter = ` WHERE ($3='' OR strpos(lower(c.title||' '||COALESCE(c.description,'')),lower($3))>0) AND ($4='all' OR COALESCE(p.status::text,'not_started')=$4) AND ($5='' OR c.category::text=$5)`
	var total int
	if err = h.db.QueryRow(ctx, accessCTE+` SELECT count(*) FROM visible_courses c LEFT JOIN lmsapp.user_course_progress p ON p.organization_id=$1 AND p.user_id=$2 AND p.course_id=c.id AND p.module_id IS NULL AND p.lesson_block_id IS NULL`+filter, p.OrganizationID, p.UserID, q, status, category).Scan(&total); err != nil {
		respond(w, err)
		return
	}
	rows, err := h.db.Query(ctx, accessCTE+courseSummarySelect+filter+` ORDER BY c.created_at DESC,c.id LIMIT $6 OFFSET $7`, p.OrganizationID, p.UserID, q, status, category, page.Size, page.Offset)
	if err != nil {
		respond(w, err)
		return
	}
	defer rows.Close()
	items := []CourseSummary{}
	for rows.Next() {
		c, e := scanCourse(rows)
		if e != nil {
			respond(w, e)
			return
		}
		items = append(items, c)
	}
	if err = rows.Err(); err != nil {
		respond(w, err)
		return
	}
	listJSON(w, items, total, page)
}
func (h *Handler) loadCourse(ctx context.Context, q queryer, p coreauth.Principal, id uuid.UUID) (CourseDetail, error) {
	c, err := scanCourse(q.QueryRow(ctx, accessCTE+courseSummarySelect+` WHERE c.id=$3`, p.OrganizationID, p.UserID, id))
	out := CourseDetail{CourseSummary: c, Modules: []Module{}}
	if err != nil {
		return out, err
	}
	out.ProgramEnrollmentID, err = h.courseCycle(ctx, q, p, id)
	if err != nil {
		return out, err
	}
	rows, err := q.Query(ctx, `SELECT m.id,m.title,m.description,m.position,COALESCE(p.status::text,'not_started'),COALESCE(p.progress_percent,0) FROM lmsapp.active_course_modules m LEFT JOIN lmsapp.user_course_progress p ON p.organization_id=m.organization_id AND p.user_id=$2 AND p.module_id=m.id AND p.lesson_block_id IS NULL WHERE m.organization_id=$1 AND m.course_id=$3 ORDER BY m.position,m.id`, p.OrganizationID, p.UserID, id)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var m Module
		if err = rows.Scan(&m.ID, &m.Title, &m.Description, &m.Position, &m.ProgressStatus, &m.ProgressPercent); err != nil {
			break
		}
		m.Blocks = []Block{}
		out.Modules = append(out.Modules, m)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return out, err
	}
	blocks, err := q.Query(ctx, accessCTE+`
		SELECT b.course_module_id,b.id,b.block_type::text,b.position,b.content,m.id,
			CASE WHEN m.storage_key IS NOT NULL THEN '/api/v1/employee/media/' || m.id || '/content' ELSE m.url END,
			EXISTS(SELECT 1 FROM lmsapp.user_course_progress p WHERE p.organization_id=$1 AND p.user_id=$2 AND p.lesson_block_id=b.id AND p.status='completed')
		FROM lmsapp.active_lesson_blocks b
		JOIN lmsapp.active_course_modules cm ON cm.id=b.course_module_id AND cm.organization_id=b.organization_id
		CROSS JOIN me
		LEFT JOIN lmsapp.media_assets m ON m.id=b.media_asset_id AND m.organization_id=b.organization_id
			AND (cardinality(m.subdivision_ids)=0 OR me.subdivision_id=ANY(m.subdivision_ids))
		WHERE b.organization_id=$1 AND cm.course_id=$3 AND cm.course_id IN (SELECT id FROM visible_courses)
		ORDER BY cm.position,b.position,b.id`, p.OrganizationID, p.UserID, id)
	if err != nil {
		return out, err
	}
	defer blocks.Close()
	for blocks.Next() {
		var mid uuid.UUID
		var b Block
		if err = blocks.Scan(&mid, &b.ID, &b.Type, &b.Position, &b.Content, &b.MediaAssetID, &b.MediaURL, &b.Completed); err != nil {
			return out, err
		}
		if b.MediaURL != nil && !validEmployeeMediaLink(*b.MediaURL, b.MediaAssetID) {
			b.MediaURL = nil
			b.MediaAssetID = nil
		}
		for i := range out.Modules {
			if out.Modules[i].ID == mid {
				out.Modules[i].Blocks = append(out.Modules[i].Blocks, b)
				break
			}
		}
	}
	return out, blocks.Err()
}

func validEmployeeMediaLink(link string, assetID *uuid.UUID) bool {
	return assetID != nil && (link == "/api/v1/employee/media/"+assetID.String()+"/content" || media.ValidHTTPSURL(link))
}
func (h *Handler) course(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := idParam(w, r, "id")
	if !ok {
		return
	}
	ctx, cancel := h.requestContext(r)
	defer cancel()
	value, err := h.loadCourse(ctx, h.db, p, id)
	if err != nil {
		respond(w, err)
		return
	}
	adminapi.JSON(w, 200, value)
}
func (h *Handler) startCourse(w http.ResponseWriter, r *http.Request)   { h.courseProgress(w, r, false) }
func (h *Handler) completeBlock(w http.ResponseWriter, r *http.Request) { h.courseProgress(w, r, true) }
func (h *Handler) courseProgress(w http.ResponseWriter, r *http.Request, complete bool) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	id, ok := idParam(w, r, "id")
	if !ok {
		return
	}
	var bid uuid.UUID
	if complete {
		bid, ok = idParam(w, r, "block_id")
		if !ok {
			return
		}
	}
	ctx, cancel := h.requestContext(r)
	defer cancel()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		respond(w, err)
		return
	}
	defer tx.Rollback(ctx)
	// Course row serializes progress and linked exam mutation with administration.
	var locked uuid.UUID
	if err = tx.QueryRow(ctx, `SELECT id FROM lmsapp.courses WHERE organization_id=$1 AND id=$2 FOR UPDATE`, p.OrganizationID, id).Scan(&locked); err != nil {
		respond(w, err)
		return
	}
	if err = checkCourse(ctx, tx, p, id); err != nil {
		respond(w, err)
		return
	}
	if complete {
		if err = recordCompletedBlock(ctx, tx, p, id, bid); err != nil {
			respond(w, err)
			return
		}
	}
	if err = refreshCourseProgress(ctx, tx, p, id); err != nil {
		respond(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		respond(w, err)
		return
	}
	value, err := h.loadCourse(ctx, h.db, p, id)
	if err != nil {
		respond(w, err)
		return
	}
	adminapi.JSON(w, 200, value)
}

// RecordProgramMaterial records the same baseline progress as the course page.
// The program caller records evidence for its own step in the same transaction.
func RecordProgramMaterial(ctx context.Context, tx pool.Tx, p coreauth.Principal, course, block uuid.UUID) error {
	var locked uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM lmsapp.courses WHERE organization_id=$1 AND id=$2 FOR UPDATE`, p.OrganizationID, course).Scan(&locked); err != nil {
		return err
	}
	if err := checkCourse(ctx, tx, p, course); err != nil {
		return err
	}
	if err := recordCompletedBlock(ctx, tx, p, course, block); err != nil {
		return err
	}
	return refreshCourseProgress(ctx, tx, p, course)
}

func recordCompletedBlock(ctx context.Context, tx pool.Tx, p coreauth.Principal, id, bid uuid.UUID) error {
	var mid uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT m.id FROM lmsapp.active_course_modules m JOIN lmsapp.active_lesson_blocks b ON b.course_module_id=m.id AND b.organization_id=m.organization_id WHERE m.organization_id=$1 AND m.course_id=$2 AND b.id=$3`, p.OrganizationID, id, bid).Scan(&mid); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO lmsapp.user_course_progress(organization_id,user_id,course_id,module_id,lesson_block_id,status,progress_percent,started_at,completed_at) VALUES($1,$2,$3,$4,$5,'completed',100,NOW(),NOW()) ON CONFLICT(user_id,course_id,module_id,lesson_block_id) WHERE lesson_block_id IS NOT NULL DO NOTHING`, p.OrganizationID, p.UserID, id, mid, bid)
	return err
}

func refreshCourseProgress(ctx context.Context, tx pool.Tx, p coreauth.Principal, id uuid.UUID) error {
	_, err := tx.Exec(ctx, `WITH counts AS(SELECT m.id,count(b.id)::int AS total,count(done.id)::int AS completed FROM lmsapp.active_course_modules m LEFT JOIN lmsapp.active_lesson_blocks b ON b.course_module_id=m.id AND b.organization_id=m.organization_id LEFT JOIN lmsapp.user_course_progress done ON done.organization_id=$1 AND done.user_id=$2 AND done.lesson_block_id=b.id AND done.status='completed' WHERE m.organization_id=$1 AND m.course_id=$3 GROUP BY m.id) INSERT INTO lmsapp.user_course_progress(organization_id,user_id,course_id,module_id,status,progress_percent,started_at,completed_at) SELECT $1,$2,$3,id,CASE WHEN completed=total AND total>0 THEN 'completed'::lmsapp.progress_status ELSE 'in_progress'::lmsapp.progress_status END,CASE WHEN completed=total AND total>0 THEN 100 ELSE greatest(1,least(99,completed*100/greatest(total,1))) END,NOW(),CASE WHEN completed=total AND total>0 THEN NOW() END FROM counts WHERE completed>0 ON CONFLICT(user_id,course_id,module_id) WHERE module_id IS NOT NULL AND lesson_block_id IS NULL DO UPDATE SET status=EXCLUDED.status,progress_percent=EXCLUDED.progress_percent,completed_at=COALESCE(lmsapp.user_course_progress.completed_at,EXCLUDED.completed_at)`, p.OrganizationID, p.UserID, id)
	if err != nil {
		return err
	}
	var total, done int
	err = tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM lmsapp.active_lesson_blocks b JOIN lmsapp.active_course_modules m ON m.id=b.course_module_id AND m.organization_id=$1 WHERE b.organization_id=$1 AND m.course_id=$3)+(SELECT count(*) FROM lmsapp.exams e WHERE e.organization_id=$1 AND e.course_id=$3 AND e.is_active), (SELECT count(*) FROM lmsapp.user_course_progress p JOIN lmsapp.active_lesson_blocks b ON b.organization_id=p.organization_id AND b.id=p.lesson_block_id WHERE p.organization_id=$1 AND p.user_id=$2 AND p.course_id=$3 AND p.status='completed')+(SELECT count(*) FROM lmsapp.exams e WHERE e.organization_id=$1 AND e.course_id=$3 AND e.is_active AND EXISTS(SELECT 1 FROM lmsapp.exam_attempts a WHERE a.organization_id=$1 AND a.user_id=$2 AND a.exam_id=e.id AND a.status='passed'))`, p.OrganizationID, p.UserID, id).Scan(&total, &done)
	if err != nil {
		return err
	}
	status, percent := progressState(done, total, true)
	_, err = tx.Exec(ctx, `INSERT INTO lmsapp.user_course_progress(organization_id,user_id,course_id,status,progress_percent,started_at,completed_at) VALUES($1,$2,$3,$4::text::lmsapp.progress_status,$5,NOW(),CASE WHEN $4::text='completed' THEN NOW() END) ON CONFLICT(user_id,course_id) WHERE module_id IS NULL AND lesson_block_id IS NULL DO UPDATE SET status=EXCLUDED.status,progress_percent=EXCLUDED.progress_percent,completed_at=CASE WHEN EXCLUDED.status='completed' THEN COALESCE(lmsapp.user_course_progress.completed_at,NOW()) END WHERE lmsapp.user_course_progress.status<>'completed'`, p.OrganizationID, p.UserID, id, status, percent)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE lmsapp.course_assignments SET status=CASE WHEN $4::text='completed' THEN 'completed'::lmsapp.assignment_status ELSE 'in_progress'::lmsapp.assignment_status END,started_at=COALESCE(started_at,NOW()),completed_at=CASE WHEN $4::text='completed' THEN COALESCE(completed_at,NOW()) END WHERE organization_id=$1 AND user_id=$2 AND course_id=$3 AND status NOT IN('cancelled','completed')`, p.OrganizationID, p.UserID, id, status)
	return err
}
func progressState(done, total int, started bool) (string, int) {
	if total > 0 && done >= total {
		return "completed", 100
	}
	if !started && done == 0 {
		return "not_started", 0
	}
	percent := 0
	if total > 0 {
		percent = done * 100 / total
	}
	if percent < 1 {
		percent = 1
	}
	if percent > 99 {
		percent = 99
	}
	return "in_progress", percent
}
