package operations

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"time"

	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/maintenance"
	"github.com/google/uuid"
)

// RunMediaCleanup retries file removal after a committed metadata deletion.
func (h *Handler) RunMediaCleanup(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		if release, ok := maintenance.Default.Enter(); ok {
			h.runMediaCleanupBatch(ctx)
			release()
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (h *Handler) runMediaCleanupBatch(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, h.db.OpTimeout())
	defer cancel()
	if err := h.cleanupMediaBatch(ctx); err != nil && ctx.Err() == nil {
		slog.Warn("media cleanup batch failed")
	}
}

func (h *Handler) cleanupMediaBatch(ctx context.Context) error {
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `SELECT j.storage_key FROM lmsapp.media_cleanup_jobs j
		WHERE j.next_attempt_at<=now() AND NOT EXISTS(SELECT 1 FROM lmsapp.media_assets m WHERE m.storage_key=j.storage_key::text)
		ORDER BY j.next_attempt_at,j.storage_key FOR UPDATE SKIP LOCKED LIMIT 100`)
	if err != nil {
		return err
	}
	keys := []uuid.UUID{}
	for rows.Next() {
		var key uuid.UUID
		if err = rows.Scan(&key); err != nil {
			break
		}
		keys = append(keys, key)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return err
	}
	for _, key := range keys {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err = removeMediaFile(key.String()); err != nil {
			slog.Warn("media cleanup pending")
			_, err = tx.Exec(ctx, `UPDATE lmsapp.media_cleanup_jobs SET next_attempt_at=now()+interval '10 minutes' WHERE storage_key=$1`, key)
		} else {
			_, err = tx.Exec(ctx, `DELETE FROM lmsapp.media_cleanup_jobs WHERE storage_key=$1`, key)
		}
		if err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func removeMediaFile(key string) error {
	root := os.Getenv("MEDIA_STORAGE_PATH")
	if root == "" {
		root = "./out/uploads"
	}
	mediaDir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer mediaDir.Close()
	info, err := mediaDir.Lstat(key)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("media cleanup path is not a regular file")
	}
	err = mediaDir.Remove(key)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
