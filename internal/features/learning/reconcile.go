package learning

import (
	"context"
	"errors"
	"log/slog"
	"time"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/maintenance"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
)

func cancelAttempt(ctx context.Context, tx pool.Tx, p coreauth.Principal, a Attempt) (Attempt, error) {
	if _, err := tx.Exec(ctx, `UPDATE lmsapp.exam_attempts SET status='cancelled',finished_at=NOW(),score_points=NULL,score_percent=NULL,is_final=true WHERE organization_id=$1 AND user_id=$2 AND id=$3 AND status='in_progress'`, p.OrganizationID, p.UserID, a.ID); err != nil {
		return a, err
	}
	return loadAttempt(ctx, tx, p, a.ID, false)
}
func (h *Handler) reconcileAttempt(ctx context.Context, p coreauth.Principal, id uuid.UUID) error {
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	a, err := loadAttempt(ctx, tx, p, id, false)
	if err != nil {
		return err
	}
	if a.Status != "in_progress" {
		return nil
	}
	if a.CourseID != nil {
		var locked uuid.UUID
		if err = tx.QueryRow(ctx, `SELECT id FROM lmsapp.courses WHERE organization_id=$1 AND id=$2 FOR UPDATE`, p.OrganizationID, a.CourseID).Scan(&locked); err != nil {
			return err
		}
	}
	var locked uuid.UUID
	if err = tx.QueryRow(ctx, `SELECT id FROM lmsapp.exams WHERE organization_id=$1 AND id=$2 FOR UPDATE`, p.OrganizationID, a.ExamID).Scan(&locked); err != nil {
		return err
	}
	a, err = loadAttempt(ctx, tx, p, id, true)
	if err != nil {
		return err
	}
	if a.Status != "in_progress" {
		return nil
	}
	if err = checkExam(ctx, tx, p, a.ExamID); errors.Is(err, pool.ErrNoRows) {
		_, err = cancelAttempt(ctx, tx, p, a)
	} else if err == nil {
		var superseded bool
		a, superseded, err = h.cancelSupersededAttempt(ctx, tx, p, a)
		if err == nil && !superseded && isExpired(a, time.Now()) {
			_, err = finalizeAttempt(ctx, tx, p, a, true)
		}
	}
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func (h *Handler) reconcileEmployee(ctx context.Context, p coreauth.Principal) error {
	release, ok := maintenance.Default.Enter()
	if !ok {
		return nil // Lists can still show the last persisted state during a backup.
	}
	defer release()
	rows, err := h.db.Query(ctx, `SELECT id FROM lmsapp.exam_attempts WHERE organization_id=$1 AND user_id=$2 AND status='in_progress' ORDER BY started_at LIMIT 100`, p.OrganizationID, p.UserID)
	if err != nil {
		return err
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
		return err
	}
	for _, id := range ids {
		if err = h.reconcileAttempt(ctx, p, id); err != nil {
			return err
		}
	}
	return nil
}

// Run reconciles elapsed timers and revoked grants even after a phone has closed
// the app. Every operation uses the same locks and server grading as submission.
func (h *Handler) Run(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			h.sweep(ctx)
		}
	}
}
func (h *Handler) sweep(parent context.Context) {
	release, ok := maintenance.Default.Enter()
	if !ok {
		return
	}
	defer release()
	ctx, cancel := context.WithTimeout(parent, h.db.OpTimeout())
	rows, err := h.db.Query(ctx, `SELECT organization_id,user_id,id FROM lmsapp.exam_attempts WHERE status='in_progress' AND (deadline_at<=NOW() OR id>$1) ORDER BY CASE WHEN deadline_at<=NOW() THEN 0 ELSE 1 END,id LIMIT 100`, h.sweepAfter)
	if err != nil {
		cancel()
		if parent.Err() == nil {
			slog.Error("list unfinished employee attempts", "error", err)
		}
		return
	}
	type entry struct{ org, user, id uuid.UUID }
	entries := []entry{}
	for rows.Next() {
		var e entry
		if err = rows.Scan(&e.org, &e.user, &e.id); err != nil {
			break
		}
		entries = append(entries, e)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	cancel()
	if err != nil {
		if parent.Err() == nil {
			slog.Error("iterate unfinished employee attempts", "error", err)
		}
		return
	}
	if len(entries) == 0 {
		h.sweepAfter = uuid.Nil
	}
	for _, e := range entries {
		h.sweepAfter = e.id
		if parent.Err() != nil {
			return
		}
		ctx, cancel := context.WithTimeout(parent, h.db.OpTimeout())
		err = h.reconcileAttempt(ctx, coreauth.Principal{OrganizationID: e.org, UserID: e.user, Role: "employee"}, e.id)
		cancel()
		if err != nil && !errors.Is(err, pool.ErrNoRows) && parent.Err() == nil {
			slog.Error("reconcile employee attempt", "attempt_id", e.id, "error", err)
		}
	}
}
