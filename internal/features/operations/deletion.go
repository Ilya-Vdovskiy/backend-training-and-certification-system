package operations

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type deletion struct {
	ID             uuid.UUID `json:"id"`
	OrganizationID uuid.UUID `json:"organization_id"`
	Name           string    `json:"organization_name"`
	RequestedBy    uuid.UUID `json:"requested_by"`
	Reason         string    `json:"reason"`
	RequestedAt    time.Time `json:"requested_at"`
	EligibleAt     time.Time `json:"eligible_at"`
	Status         string    `json:"status"`
}

const deletionSelect = `SELECT d.id,d.organization_id,o.name,d.requested_by,d.reason,d.requested_at,d.eligible_at,d.status FROM lmsapp.organization_deletion_requests d JOIN lmsapp.organizations o ON o.id=d.organization_id`

func scanDeletion(row interface{ Scan(...any) error }) (deletion, error) {
	var v deletion
	err := row.Scan(&v.ID, &v.OrganizationID, &v.Name, &v.RequestedBy, &v.Reason, &v.RequestedAt, &v.EligibleAt, &v.Status)
	return v, err
}
func (h *Handler) deletionRequest(w http.ResponseWriter, r *http.Request) {
	p, ok := owner(r)
	if !ok {
		adminapi.Error(w, 403, "direct owner session required")
		return
	}
	ctx, cancel := h.ctx(r)
	defer cancel()
	v, err := scanDeletion(h.db.QueryRow(ctx, deletionSelect+` WHERE d.organization_id=$1 AND d.status='pending'`, p.OrganizationID))
	if errors.Is(err, pool.ErrNoRows) {
		adminapi.JSON(w, 200, map[string]any{"request": nil})
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	adminapi.JSON(w, 200, map[string]any{"request": v})
}
func (h *Handler) requestDeletion(w http.ResponseWriter, r *http.Request) {
	p, ok := owner(r)
	if !ok {
		adminapi.Error(w, 403, "direct owner session required")
		return
	}
	var in struct {
		Reason      string `json:"reason"`
		ConfirmName string `json:"confirm_name"`
	}
	if adminapi.Decode(r, &in) != nil || len([]rune(strings.TrimSpace(in.Reason))) < 5 || len([]rune(in.Reason)) > 1000 {
		adminapi.Error(w, 400, "reason must contain 5..1000 characters")
		return
	}
	ctx, cancel := h.ctx(r)
	defer cancel()
	var name string
	if err := h.db.QueryRow(ctx, `SELECT name FROM lmsapp.organizations WHERE id=$1`, p.OrganizationID).Scan(&name); err != nil {
		databaseError(w, err)
		return
	}
	if in.ConfirmName != name {
		adminapi.Error(w, 400, "organization name does not match")
		return
	}
	var id uuid.UUID
	err := h.db.QueryRow(ctx, `INSERT INTO lmsapp.organization_deletion_requests(organization_id,requested_by,reason) VALUES($1,$2,$3) ON CONFLICT(organization_id) WHERE status='pending' DO NOTHING RETURNING id`, p.OrganizationID, p.UserID, strings.TrimSpace(in.Reason)).Scan(&id)
	if errors.Is(err, pool.ErrNoRows) {
		adminapi.Error(w, 409, "a deletion request is already pending")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	v, err := scanDeletion(h.db.QueryRow(ctx, deletionSelect+` WHERE d.id=$1`, id))
	if err != nil {
		databaseError(w, err)
		return
	}
	adminapi.JSON(w, 201, v)
}
func (h *Handler) cancelDeletion(w http.ResponseWriter, r *http.Request) {
	p, ok := owner(r)
	if !ok {
		adminapi.Error(w, 403, "direct owner session required")
		return
	}
	ctx, cancel := h.ctx(r)
	defer cancel()
	tag, err := h.db.Exec(ctx, `UPDATE lmsapp.organization_deletion_requests SET status='cancelled',decided_by=$2,decided_at=NOW() WHERE organization_id=$1 AND status='pending'`, p.OrganizationID, p.UserID)
	if err != nil {
		databaseError(w, err)
		return
	}
	if tag.RowsAffected() != 1 {
		adminapi.Error(w, 409, "no pending deletion request")
		return
	}
	w.WriteHeader(204)
}
func (h *Handler) deletionRequests(w http.ResponseWriter, r *http.Request) {
	if _, ok := platform(r); !ok {
		adminapi.Error(w, 403, "platform access required")
		return
	}
	limit, offset, err := adminapi.Page(r)
	if err != nil {
		adminapi.Error(w, 400, "invalid pagination")
		return
	}
	ctx, cancel := h.ctx(r)
	defer cancel()
	rows, err := h.db.Query(ctx, deletionSelect+` WHERE d.status='pending' ORDER BY d.requested_at LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	items := []deletion{}
	for rows.Next() {
		v, e := scanDeletion(rows)
		if e != nil {
			databaseError(w, e)
			return
		}
		items = append(items, v)
	}
	if rows.Err() != nil {
		databaseError(w, rows.Err())
		return
	}
	adminapi.JSON(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
}

func (h *Handler) approveDeletion(w http.ResponseWriter, r *http.Request) {
	p, ok := platform(r)
	if !ok {
		adminapi.Error(w, 403, "direct platform session required")
		return
	}
	id, err := adminapi.ID(r)
	if err != nil || id == uuid.Nil {
		adminapi.Error(w, 400, "invalid request id")
		return
	}
	var in struct {
		ConfirmName string `json:"confirm_name"`
		Password    string `json:"current_password"`
	}
	if adminapi.Decode(r, &in) != nil || len(in.Password) < 1 || len(in.Password) > 1024 {
		adminapi.Error(w, 400, "current password and organization name are required")
		return
	}
	// A small verification semaphore bounds password hashing work for this rare,
	// privileged operation; requests are additionally limited by the reverse proxy.
	select {
	case h.exportSlots <- struct{}{}:
		defer func() { <-h.exportSlots }()
	default:
		adminapi.Error(w, 429, "operation capacity reached")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	var hash string
	if err = h.db.QueryRow(ctx, `SELECT password_hash FROM lmsapp.auth_details WHERE user_id=$1`, p.UserID).Scan(&hash); err != nil {
		databaseError(w, err)
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Password)) != nil {
		adminapi.Error(w, 403, "current password does not match")
		return
	}
	tx, err := h.db.Begin(ctx)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	var org uuid.UUID
	if err = tx.QueryRow(ctx, `SELECT organization_id FROM lmsapp.organization_deletion_requests WHERE id=$1`, id).Scan(&org); err != nil {
		databaseError(w, err)
		return
	}
	var name string
	if err = tx.QueryRow(ctx, `SELECT name FROM lmsapp.organizations WHERE id=$1 FOR UPDATE`, org).Scan(&name); err != nil {
		databaseError(w, err)
		return
	}
	var eligible bool
	if err = tx.QueryRow(ctx, `SELECT status='pending' AND eligible_at<=NOW() FROM lmsapp.organization_deletion_requests WHERE id=$1 FOR UPDATE`, id).Scan(&eligible); err != nil {
		databaseError(w, err)
		return
	}
	if !eligible {
		adminapi.Error(w, 409, "retention period has not ended or request is not pending")
		return
	}
	if name != in.ConfirmName {
		adminapi.Error(w, 400, "organization name does not match")
		return
	}
	var protected bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lmsapp.users WHERE organization_id=$1 AND role='super_admin')`, org).Scan(&protected); err != nil {
		databaseError(w, err)
		return
	}
	if protected {
		adminapi.Error(w, 409, "platform operator organization cannot be deleted")
		return
	}
	files := []uuid.UUID{}
	rows, err := tx.Query(ctx, `SELECT storage_key FROM lmsapp.media_assets WHERE organization_id=$1 AND storage_key IS NOT NULL`, org)
	if err != nil {
		databaseError(w, err)
		return
	}
	for rows.Next() {
		var key string
		if err = rows.Scan(&key); err != nil {
			break
		}
		if uid, e := uuid.Parse(key); e == nil && uid != uuid.Nil && uid.String() == key {
			files = append(files, uid)
		}
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		databaseError(w, err)
		return
	}
	if _, err = tx.Exec(ctx, `SELECT set_config('lmsapp.data_purge','true',true)`); err != nil {
		databaseError(w, err)
		return
	}
	if _, err = tx.Exec(ctx, `DELETE FROM lmsapp.auth_details WHERE user_id IN(SELECT id FROM lmsapp.users WHERE organization_id=$1)`, org); err != nil {
		databaseError(w, err)
		return
	}
	// user_sessions deliberately has no tenant column. Include it in the graph
	// explicitly and delete it before its referenced users.
	tables, err := tenantDeletionOrder(ctx, tx)
	if err != nil {
		adminapi.Error(w, 409, "organization data dependency cannot be safely deleted")
		return
	}
	for _, table := range tables {
		quoted, e := safeTable(table)
		if e != nil {
			databaseError(w, e)
			return
		}
		statement := `DELETE FROM ` + quoted + ` WHERE organization_id=$1`
		if table == "user_sessions" {
			statement = `DELETE FROM ` + quoted + ` WHERE user_id IN(SELECT id FROM lmsapp.users WHERE organization_id=$1)`
		}
		if _, err = tx.Exec(ctx, statement, org); err != nil {
			databaseError(w, err)
			return
		}
	}
	if _, err = tx.Exec(ctx, `DELETE FROM lmsapp.organizations WHERE id=$1`, org); err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	unremoved := 0
	for _, key := range files {
		if e := removeMediaFile(key.String()); e != nil {
			unremoved++
		} else {
			// A worker can always retry an unlink successfully even if the request
			// ends after the file is removed and before this deletion commits.
			_, _ = h.db.Exec(ctx, `DELETE FROM lmsapp.media_cleanup_jobs WHERE storage_key=$1`, key)
		}
	}
	status := "completed"
	if unremoved > 0 {
		status = "cleanup_pending"
	}
	adminapi.JSON(w, 200, map[string]any{"status": status, "organization_id": org, "unremoved_media_files": unremoved})
}

func tenantDeletionOrder(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pool.Rows, error)
}) ([]string, error) {
	rows, err := q.Query(ctx, `SELECT DISTINCT table_name FROM information_schema.columns WHERE table_schema='lmsapp' AND column_name='organization_id' UNION SELECT 'user_sessions' ORDER BY 1`)
	if err != nil {
		return nil, err
	}
	names := []string{}
	known := map[string]bool{}
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			break
		}
		if !sqlIdentifier.MatchString(name) {
			err = errors.New("invalid table")
			break
		}
		names = append(names, name)
		known[name] = true
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return nil, err
	}
	edges := map[string]map[string]bool{}
	refs, err := q.Query(ctx, `SELECT child.relname,parent.relname FROM pg_constraint c JOIN pg_class child ON child.oid=c.conrelid JOIN pg_namespace n ON n.oid=child.relnamespace JOIN pg_class parent ON parent.oid=c.confrelid WHERE n.nspname='lmsapp' AND c.contype='f'`)
	if err != nil {
		return nil, err
	}
	for refs.Next() {
		var child, parent string
		if err = refs.Scan(&child, &parent); err != nil {
			break
		}
		if child != parent && known[child] && known[parent] {
			if edges[parent] == nil {
				edges[parent] = map[string]bool{}
			}
			edges[parent][child] = true
		}
	}
	if err == nil {
		err = refs.Err()
	}
	refs.Close()
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	result := []string{}
	done := map[string]bool{}
	for len(result) < len(names) {
		progress := false
		for _, name := range names {
			if done[name] {
				continue
			}
			ready := true
			for child := range edges[name] {
				if !done[child] {
					ready = false
					break
				}
			}
			if ready {
				result = append(result, name)
				done[name] = true
				progress = true
			}
		}
		if !progress {
			return nil, errors.New("cyclic tenant dependencies")
		}
	}
	return result, nil
}
