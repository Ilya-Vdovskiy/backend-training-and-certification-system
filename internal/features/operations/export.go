package operations

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"time"

	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	"github.com/google/uuid"
)

var sqlIdentifier = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
var errIncompleteExport = errors.New("organization export is incomplete; contact support")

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
	file, err := os.CreateTemp(os.Getenv("EXPORT_STAGING_PATH"), "lms-org-export-*")
	if err != nil {
		databaseError(w, err)
		return
	}
	defer file.Close()
	// Linux keeps the open inode available after unlink. This avoids leaving
	// sensitive staging files behind if the process is killed mid-export.
	if err := os.Remove(file.Name()); err != nil {
		databaseError(w, err)
		return
	}
	if err := h.buildExport(ctx, p.OrganizationID, file); err != nil {
		if errors.Is(err, errIncompleteExport) {
			adminapi.Error(w, http.StatusConflict, errIncompleteExport.Error())
		} else {
			databaseError(w, err)
		}
		return
	}
	size, err := file.Seek(0, io.SeekCurrent)
	if err != nil {
		databaseError(w, err)
		return
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		databaseError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="organization-export.zip"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	_, _ = io.Copy(w, file)
}

func (h *Handler) buildExport(ctx context.Context, org uuid.UUID, sink io.Writer) error {
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// Lock the metadata of included files until it has all been copied. Media
	// deletion removes files only after the referenced rows have been deleted.
	if _, err = tx.Exec(ctx, `SET TRANSACTION ISOLATION LEVEL REPEATABLE READ`); err != nil {
		return err
	}
	// Explicit exclusions prevent credentials or active authorization artifacts
	// from becoming part of an owner-downloadable company export.
	rows, err := tx.Query(ctx, `SELECT table_name FROM information_schema.columns WHERE table_schema='lmsapp' AND column_name='organization_id' AND table_name NOT IN('user_invitations','organization_deletion_requests') ORDER BY table_name`)
	if err != nil {
		return err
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
		return err
	}
	type asset struct {
		ID  uuid.UUID
		Key string
	}
	files := []asset{}
	fr, err := tx.Query(ctx, `SELECT id,storage_key FROM lmsapp.media_assets WHERE organization_id=$1 AND storage_key IS NOT NULL ORDER BY id FOR SHARE`, org)
	if err != nil {
		return err
	}
	for fr.Next() {
		var f asset
		if err = fr.Scan(&f.ID, &f.Key); err != nil {
			break
		}
		if id, e := uuid.Parse(f.Key); e != nil || id == uuid.Nil || id.String() != f.Key {
			err = errIncompleteExport
			break
		}
		files = append(files, f)
	}
	if err == nil {
		err = fr.Err()
	}
	fr.Close()
	if err != nil {
		return err
	}
	z := zip.NewWriter(sink)
	manifest := map[string]any{"format": "ploshchadka-organization-export/v1", "organization_id": org, "created_at": time.Now().UTC(), "credential_data_included": false}
	for _, name := range tables {
		out, e := z.Create("data/" + name + ".jsonl")
		if e != nil {
			return e
		}
		q := `SELECT to_jsonb(t)-'security_revision'-'must_change_password' FROM lmsapp."` + name + `" t WHERE organization_id=$1`
		data, e := tx.Query(ctx, q, org)
		if e != nil {
			return e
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
			return e
		}
	}
	root := os.Getenv("MEDIA_STORAGE_PATH")
	if root == "" {
		root = "./out/uploads"
	}
	media := make(map[string]string, len(files))
	for _, f := range files {
		digest, e := archiveMedia(ctx, z, root, f.Key)
		if e != nil {
			return fmt.Errorf("archive media %s: %w", f.ID, e)
		}
		media["media/"+f.Key] = digest
	}
	manifest["missing_media_ids"] = []uuid.UUID{}
	manifest["media_sha256"] = media
	manifest["complete"] = true
	out, e := z.Create("manifest.json")
	if e != nil {
		return e
	}
	if e = json.NewEncoder(out).Encode(manifest); e != nil {
		return e
	}
	if e = z.Close(); e != nil {
		return e
	}
	return tx.Commit(ctx)
}

func archiveMedia(ctx context.Context, z *zip.Writer, root, key string) (string, error) {
	mediaDir, err := os.OpenRoot(root)
	if err != nil {
		if os.IsNotExist(err) {
			return "", errIncompleteExport
		}
		return "", err
	}
	defer mediaDir.Close()
	info, err := mediaDir.Lstat(key)
	if err != nil {
		if os.IsNotExist(err) {
			return "", errIncompleteExport
		}
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errIncompleteExport
	}
	input, err := mediaDir.Open(key)
	if err != nil {
		if os.IsNotExist(err) {
			return "", errIncompleteExport
		}
		return "", err
	}
	defer input.Close()
	out, err := z.Create("media/" + key)
	if err != nil {
		return "", err
	}
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, sum), exportReader{ctx: ctx, input: input})
	if err != nil {
		return "", err
	}
	if n != info.Size() {
		return "", errIncompleteExport
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

type exportReader struct {
	ctx   context.Context
	input io.Reader
}

func (r exportReader) Read(buffer []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.input.Read(buffer)
}

func safeTable(name string) (string, error) {
	if !sqlIdentifier.MatchString(name) {
		return "", fmt.Errorf("invalid table name")
	}
	return `lmsapp."` + name + `"`, nil
}
