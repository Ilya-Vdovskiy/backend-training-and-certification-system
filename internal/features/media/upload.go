package media

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/resourcescope"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
)

const maxUploadBytes int64 = 25 << 20

func scopeError(w http.ResponseWriter, err error) {
	if errors.Is(err, resourcescope.ErrForbidden) {
		writeError(w, 403, "resource outside permitted subdivisions")
	} else if errors.Is(err, resourcescope.ErrInvalid) {
		writeError(w, 400, "invalid subdivision_ids")
	} else {
		internalError(w, "validate media scope", err)
	}
}

// Upload accepts exactly one file; clients never supply storage paths or URLs.
func (h *Handler) Upload(w http.ResponseWriter, r *http.Request) {
	p, ok := adminPrincipal(w, r)
	if !ok {
		return
	}
	if h.uploadSlots != nil {
		select {
		case h.uploadSlots <- struct{}{}:
			defer func() { <-h.uploadSlots }()
		default:
			w.Header().Set("Retry-After", "5")
			writeError(w, http.StatusTooManyRequests, "upload capacity reached; retry shortly")
			return
		}
	}
	controller := http.NewResponseController(w)
	_ = controller.SetReadDeadline(time.Now().Add(5 * time.Minute))
	_ = controller.SetWriteDeadline(time.Now().Add(5 * time.Minute))
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
		writeError(w, 400, "invalid multipart body or file exceeds 25 MiB")
		return
	}
	defer r.MultipartForm.RemoveAll()
	for key := range r.MultipartForm.Value {
		if key != "title" && key != "kind" && key != "subdivision_ids" {
			writeError(w, 400, "unknown multipart field")
			return
		}
		if len(r.MultipartForm.Value[key]) != 1 {
			writeError(w, 400, "multipart fields must occur once")
			return
		}
	}
	if len(r.MultipartForm.File) != 1 || len(r.MultipartForm.File["file"]) != 1 {
		writeError(w, 400, "exactly one file is required")
		return
	}
	title := strings.TrimSpace(r.FormValue("title"))
	if utf8.RuneCountInString(title) > 50 {
		writeError(w, 400, "title must contain at most 50 characters")
		return
	}
	ids := []uuid.UUID{}
	if raw := r.FormValue("subdivision_ids"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &ids); err != nil {
			writeError(w, 400, "subdivision_ids must be a JSON UUID array")
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	if err := resourcescope.Validate(ctx, h.pool, p, ids); err != nil {
		scopeError(w, err)
		return
	}
	header := r.MultipartForm.File["file"][0]
	if header.Size <= 0 || header.Size > maxUploadBytes {
		writeError(w, 400, "file must contain 1 byte to 25 MiB")
		return
	}
	input, err := header.Open()
	if err != nil {
		internalError(w, "open upload", err)
		return
	}
	defer input.Close()
	payload, err := io.ReadAll(io.LimitReader(input, maxUploadBytes+1))
	if err != nil {
		writeError(w, 400, "cannot read uploaded file")
		return
	}
	if len(payload) == 0 || int64(len(payload)) > maxUploadBytes {
		writeError(w, 400, "file must contain 1 byte to 25 MiB")
		return
	}
	kind, mimeType, err := detectUpload(payload)
	if err != nil {
		writeError(w, 415, err.Error())
		return
	}
	if requested := r.FormValue("kind"); requested != "" && requested != kind {
		writeError(w, 400, "file does not match selected media type")
		return
	}
	filename := safeFilename(header.Filename)
	if err = os.MkdirAll(h.storagePath, 0700); err != nil {
		internalError(w, "create media storage", err)
		return
	}
	id := uuid.New()
	key := uuid.NewString()
	path := filepath.Join(h.storagePath, key)
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		internalError(w, "create uploaded file", err)
		return
	}
	saved := false
	defer func() {
		if !saved {
			_ = os.Remove(path)
		}
	}()
	_, err = out.Write(payload)
	closeErr := out.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		internalError(w, "write uploaded file", err)
		return
	}
	var titleArg *string
	if title != "" {
		titleArg = &title
	}
	assetURL := "/api/v1/admin/media/" + id.String() + "/content"
	asset, err := scanAsset(h.pool.QueryRow(ctx, `INSERT INTO lmsapp.media_assets(id,organization_id,kind,url,storage_key,title,mime_type,size_bytes,original_filename,subdivision_ids) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING `+columns, id, p.OrganizationID, kind, assetURL, key, titleArg, mimeType, len(payload), filename, ids))
	if err != nil {
		internalError(w, "save uploaded media", err)
		return
	}
	saved = true
	writeJSON(w, 201, asset)
}

func validStorageKey(key string) bool {
	id, err := uuid.Parse(key)
	return err == nil && id != uuid.Nil && id.String() == key
}
func safeFilename(raw string) string {
	raw = filepath.Base(strings.ReplaceAll(raw, "\\", "/"))
	raw = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, raw)
	if raw == "" || raw == "." || raw == ".." {
		return "download"
	}
	for len(raw) > 240 {
		_, size := utf8.DecodeLastRuneInString(raw)
		raw = raw[:len(raw)-size]
	}
	return raw
}

func (h *Handler) Content(w http.ResponseWriter, r *http.Request) {
	// Large downloads on mobile connections may exceed the server-wide write timeout.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(5 * time.Minute))
	p, ok := adminPrincipal(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil || id == uuid.Nil {
		writeError(w, 400, "invalid media id")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	var key, mimeType, filename *string
	var ids []uuid.UUID
	err = h.pool.QueryRow(ctx, `SELECT storage_key,mime_type,original_filename,subdivision_ids FROM lmsapp.media_assets WHERE organization_id=$1 AND id=$2`, p.OrganizationID, id).Scan(&key, &mimeType, &filename, &ids)
	if errors.Is(err, pool.ErrNoRows) || err == nil && (key == nil || !validStorageKey(*key)) {
		writeError(w, 404, "uploaded file not found")
		return
	}
	if err != nil {
		internalError(w, "get uploaded media", err)
		return
	}
	if !resourcescope.CanRead(p, ids) {
		writeError(w, 403, "resource outside permitted subdivisions")
		return
	}
	file, err := os.Open(filepath.Join(h.storagePath, *key))
	if errors.Is(err, os.ErrNotExist) {
		writeError(w, 404, "uploaded file not found")
		return
	}
	if err != nil {
		internalError(w, "open uploaded media", err)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		writeError(w, 404, "uploaded file not found")
		return
	}
	name := "download"
	if filename != nil {
		name = safeFilename(*filename)
	}
	contentType := "application/octet-stream"
	if mimeType != nil {
		contentType = *mimeType
	}
	disposition := "attachment"
	if strings.HasPrefix(contentType, "image/") || strings.HasPrefix(contentType, "video/") || strings.HasPrefix(contentType, "audio/") {
		disposition = "inline"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": name}))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	http.ServeContent(w, r, name, info.ModTime(), file)
}

func detectUpload(data []byte) (kind, contentType string, err error) {
	prefix := data
	if len(prefix) > 4096 {
		prefix = prefix[:4096]
	}
	lower := strings.ToLower(string(prefix))
	for _, tag := range []string{"<svg", "<?xml", "<!doctype html", "<html", "<script", "<iframe", "<body", "<head"} {
		if strings.Contains(lower, tag) {
			return "", "", fmt.Errorf("active HTML, XML and SVG files are not supported")
		}
	}
	contentType = strings.Split(http.DetectContentType(data), ";")[0]
	switch contentType {
	case "image/png", "image/jpeg", "image/gif":
		config, _, e := image.DecodeConfig(bytes.NewReader(data))
		if e != nil || config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > 40_000_000 {
			return "", "", fmt.Errorf("invalid image or image exceeds 40 megapixels")
		}
		return "image", contentType, nil
	case "image/webp":
		return "image", contentType, nil
	case "video/mp4", "video/webm":
		return "video", contentType, nil
	case "audio/mpeg", "audio/wave", "audio/x-wav", "audio/ogg", "application/ogg", "audio/midi":
		return "audio", contentType, nil
	case "application/pdf", "text/plain":
		return "file", contentType, nil
	case "application/zip":
		z, e := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if e != nil || len(z.File) > 2000 {
			return "", "", fmt.Errorf("unsupported or invalid document")
		}
		var size uint64
		hasTypes := false
		doc := ""
		for _, f := range z.File {
			size += f.UncompressedSize64
			if size > 100<<20 || strings.HasPrefix(f.Name, "/") || strings.Contains(f.Name, "..") || strings.Contains(strings.ToLower(f.Name), "vbaproject") {
				return "", "", fmt.Errorf("unsafe document archive")
			}
			if f.Name == "[Content_Types].xml" {
				hasTypes = true
			}
			switch f.Name {
			case "word/document.xml":
				doc = "wordprocessingml.document"
			case "xl/workbook.xml":
				doc = "spreadsheetml.sheet"
			case "ppt/presentation.xml":
				doc = "presentationml.presentation"
			}
		}
		if hasTypes && doc != "" {
			return "file", "application/vnd.openxmlformats-officedocument." + doc, nil
		}
	}
	return "", "", fmt.Errorf("unsupported file type; use PNG, JPEG, GIF, WebP, PDF, TXT, DOCX, XLSX, PPTX, MP4, WebM or audio")
}
