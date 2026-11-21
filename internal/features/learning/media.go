package learning

import (
	"errors"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
)

func (h *Handler) mediaContent(w http.ResponseWriter, r *http.Request) {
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
	var key, mimeType, filename *string
	err := h.db.QueryRow(ctx, accessCTE+` SELECT m.storage_key,m.mime_type,m.original_filename FROM lmsapp.media_assets m CROSS JOIN me WHERE m.organization_id=$1 AND m.id=$3 AND (cardinality(m.subdivision_ids)=0 OR me.subdivision_id=ANY(m.subdivision_ids)) AND (EXISTS(SELECT 1 FROM lmsapp.lesson_blocks b JOIN lmsapp.course_modules cm ON cm.id=b.course_module_id AND cm.organization_id=b.organization_id WHERE b.organization_id=$1 AND b.media_asset_id=m.id AND cm.course_id IN(SELECT id FROM visible_courses)) OR EXISTS(SELECT 1 FROM lmsapp.collection_versions v JOIN visible_collections l ON l.id=v.collection_id CROSS JOIN LATERAL jsonb_array_elements(v.snapshot->'items') d WHERE v.organization_id=$1 AND (v.version=l.published_version OR EXISTS(SELECT 1 FROM lmsapp.standard_acknowledgments a WHERE a.organization_id=$1 AND a.user_id=$2 AND a.version_id=v.id)) AND (jsonb_array_length(v.snapshot->'subdivision_ids')=0 OR v.snapshot->'subdivision_ids' @> to_jsonb(ARRAY[me.subdivision_id]::uuid[])) AND (d->'content'->'attachments' @> jsonb_build_array(jsonb_build_object('media_asset_id',m.id::text)) OR d->'content'->>'media_asset_id'=m.id::text)) OR EXISTS(SELECT 1 FROM lmsapp.users own_avatar WHERE own_avatar.organization_id=$1 AND own_avatar.id=$2 AND own_avatar.avatar_url='/api/v1/admin/media/'||m.id::text||'/content'))`, p.OrganizationID, p.UserID, id).Scan(&key, &mimeType, &filename)
	if err != nil {
		respond(w, err)
		return
	}
	if key == nil {
		respond(w, pool.ErrNoRows)
		return
	}
	storageID, err := uuid.Parse(*key)
	if err != nil || storageID == uuid.Nil || storageID.String() != *key {
		respond(w, pool.ErrNoRows)
		return
	}
	root := os.Getenv("MEDIA_STORAGE_PATH")
	if root == "" {
		root = "./out/uploads"
	}
	file, err := os.Open(filepath.Join(root, *key))
	if errors.Is(err, os.ErrNotExist) {
		respond(w, pool.ErrNoRows)
		return
	}
	if err != nil {
		respond(w, err)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		respond(w, pool.ErrNoRows)
		return
	}
	name := "download"
	if filename != nil {
		name = filepath.Base(strings.ReplaceAll(*filename, "\\", "/"))
		name = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, name)
	}
	kind := "application/octet-stream"
	if mimeType != nil {
		kind = *mimeType
	}
	disposition := "attachment"
	if strings.HasPrefix(kind, "image/") || strings.HasPrefix(kind, "video/") || strings.HasPrefix(kind, "audio/") {
		disposition = "inline"
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(5 * time.Minute))
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": name}))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	http.ServeContent(w, r, name, info.ModTime(), file)
}
