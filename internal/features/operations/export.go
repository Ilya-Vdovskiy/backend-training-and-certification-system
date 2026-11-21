package operations

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	"github.com/google/uuid"
)

var sqlIdentifier = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func (h *Handler) export(w http.ResponseWriter, r *http.Request) {
	p, ok := owner(r)
	if !ok {
		adminapi.Error(w, 403, "direct owner session required")
		return
	}
	select {
	case h.exportSlots <- struct{}{}:
		defer func() { <-h.exportSlots }()
	default:
		adminapi.Error(w, 429, "export capacity reached")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(5 * time.Minute))
	tx, err := h.db.Begin(ctx)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SET TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY`); err != nil {
		databaseError(w, err)
		return
	}
	// Explicit exclusions prevent credentials or active authorization artifacts
	// from becoming part of an owner-downloadable company export.
	rows, err := tx.Query(ctx, `SELECT table_name FROM information_schema.columns WHERE table_schema='lmsapp' AND column_name='organization_id' AND table_name NOT IN('user_invitations','organization_deletion_requests') ORDER BY table_name`)
	if err != nil {
		databaseError(w, err)
		return
	}
	tables := []string{}
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			break
		}
		if sqlIdentifier.MatchString(name) {
			tables = append(tables, name)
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
	type asset struct {
		ID  uuid.UUID
		Key string
	}
	files := []asset{}
	fr, err := tx.Query(ctx, `SELECT id,storage_key FROM lmsapp.media_assets WHERE organization_id=$1 AND storage_key IS NOT NULL ORDER BY id`, p.OrganizationID)
	if err != nil {
		databaseError(w, err)
		return
	}
	for fr.Next() {
		var f asset
		if err = fr.Scan(&f.ID, &f.Key); err != nil {
			break
		}
		if id, e := uuid.Parse(f.Key); e == nil && id.String() == f.Key {
			files = append(files, f)
		}
	}
	if err == nil {
		err = fr.Err()
	}
	fr.Close()
	if err != nil {
		databaseError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="organization-export.zip"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	z := zip.NewWriter(w)
	defer z.Close()
	manifest := map[string]any{"format": "ploshchadka-organization-export/v1", "organization_id": p.OrganizationID, "created_at": time.Now().UTC(), "credential_data_included": false}
	for _, name := range tables {
		out, e := z.Create("data/" + name + ".jsonl")
		if e != nil {
			return
		}
		q := `SELECT to_jsonb(t)-'security_revision'-'must_change_password' FROM lmsapp.` + name + ` t WHERE organization_id=$1`
		data, e := tx.Query(ctx, q, p.OrganizationID)
		if e != nil {
			return
		}
		for data.Next() {
			var raw []byte
			if e = data.Scan(&raw); e != nil {
				break
			}
			if _, e = out.Write(append(raw, '\n')); e != nil {
				break
			}
		}
		if e == nil {
			e = data.Err()
		}
		data.Close()
		if e != nil {
			return
		}
	}
	root := os.Getenv("MEDIA_STORAGE_PATH")
	if root == "" {
		root = "./out/uploads"
	}
	missing := []uuid.UUID{}
	for _, f := range files {
		input, e := os.Open(filepath.Join(root, f.Key))
		if e != nil {
			missing = append(missing, f.ID)
			continue
		}
		info, e := input.Stat()
		if e != nil || !info.Mode().IsRegular() {
			input.Close()
			missing = append(missing, f.ID)
			continue
		}
		output, e := z.Create("media/" + f.Key)
		if e != nil {
			input.Close()
			return
		}
		_, e = io.Copy(output, input)
		input.Close()
		if e != nil {
			return
		}
	}
	manifest["missing_media_ids"] = missing
	manifest["complete"] = len(missing) == 0
	out, e := z.Create("manifest.json")
	if e == nil {
		_ = json.NewEncoder(out).Encode(manifest)
	}
	_ = tx.Commit(ctx)
}

func safeTable(name string) (string, error) {
	if !sqlIdentifier.MatchString(name) {
		return "", fmt.Errorf("invalid table name")
	}
	return `lmsapp."` + name + `"`, nil
}
