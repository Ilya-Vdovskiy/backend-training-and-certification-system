package media

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	core_auth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	core_http_server "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/server"
	core_postgres_pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

type Handler struct{ pool core_postgres_pool.Pool }

func NewHandler(pool core_postgres_pool.Pool) *Handler { return &Handler{pool: pool} }

func (h *Handler) Routes() []core_http_server.Route {
	return []core_http_server.Route{
		{Method: http.MethodGet, Path: "/admin/media", Handler: h.List},
		{Method: http.MethodPost, Path: "/admin/media", Handler: h.Create},
		{Method: http.MethodGet, Path: "/admin/media/{id}", Handler: h.Get},
		{Method: http.MethodDelete, Path: "/admin/media/{id}", Handler: h.Delete},
	}
}

type Asset struct {
	ID        string  `json:"id"`
	Kind      string  `json:"kind"`
	URL       string  `json:"url"`
	Title     *string `json:"title"`
	MimeType  *string `json:"mime_type"`
	SizeBytes *int64  `json:"size_bytes"`
	PosterURL *string `json:"poster_url"`
}

type createRequest struct {
	Kind      string  `json:"kind"`
	URL       string  `json:"url"`
	Title     *string `json:"title"`
	MimeType  *string `json:"mime_type"`
	SizeBytes *int64  `json:"size_bytes"`
	PosterURL *string `json:"poster_url"`
}

func validKind(kind string) bool {
	switch kind {
	case "video", "image", "file", "audio":
		return true
	default:
		return false
	}
}

func validHTTPSURL(raw string) bool {
	if raw == "" || len(raw) > 2048 || strings.TrimSpace(raw) != raw {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Opaque != "" || u.Host == "" || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawFragment != "" {
		return false
	}
	if strings.ContainsAny(raw, "\r\n\t\\") {
		return false
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return false
		}
	}
	host := u.Hostname()
	if ip := net.ParseIP(host); ip != nil {
		return !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() && !ip.IsUnspecified() && !ip.IsMulticast()
	}
	return validDNSName(host)
}

func validDNSName(host string) bool {
	if len(host) > 253 || !strings.Contains(host, ".") || strings.HasSuffix(host, ".") {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, char := range label {
			if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || char == '-' {
				continue
			}
			return false
		}
	}
	return true
}

func (r createRequest) validate() bool {
	if !validKind(r.Kind) || !validHTTPSURL(r.URL) {
		return false
	}
	if r.PosterURL != nil && !validHTTPSURL(*r.PosterURL) {
		return false
	}
	if r.Title != nil {
		if *r.Title != strings.TrimSpace(*r.Title) || utf8.RuneCountInString(*r.Title) < 1 || utf8.RuneCountInString(*r.Title) > 50 {
			return false
		}
	}
	if r.MimeType != nil {
		if len(*r.MimeType) == 0 || len(*r.MimeType) > 50 {
			return false
		}
		mediaType, params, err := mime.ParseMediaType(*r.MimeType)
		if err != nil || len(params) != 0 || mediaType != *r.MimeType {
			return false
		}
		switch r.Kind {
		case "video":
			if !strings.HasPrefix(mediaType, "video/") {
				return false
			}
		case "image":
			if !strings.HasPrefix(mediaType, "image/") {
				return false
			}
		case "audio":
			if !strings.HasPrefix(mediaType, "audio/") {
				return false
			}
		}
	}
	return r.SizeBytes == nil || *r.SizeBytes >= 0
}

const columns = `id::text, kind::text, url, title, mime_type, size_bytes, poster_url`

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	p, ok := adminPrincipal(w, r)
	if !ok {
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	var req createRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if decoder.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusBadRequest, "expected one JSON object")
		return
	}
	if !req.validate() {
		writeError(w, http.StatusBadRequest, "invalid media metadata")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	asset, err := scanAsset(h.pool.QueryRow(ctx,
		`INSERT INTO lmsapp.media_assets (organization_id, kind, url, title, mime_type, size_bytes, poster_url)
		 VALUES ($1::uuid, $2::lmsapp.media_kind, $3, $4, $5, $6, $7) RETURNING `+columns,
		p.OrganizationID.String(), req.Kind, req.URL, req.Title, req.MimeType, req.SizeBytes, req.PosterURL))
	if err != nil {
		internalError(w, "create media", err)
		return
	}
	writeJSON(w, http.StatusCreated, asset)
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	p, ok := adminPrincipal(w, r)
	if !ok {
		return
	}
	limit, offset, ok := pagination(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid limit or offset")
		return
	}
	kind := r.URL.Query().Get("kind")
	if kind != "" && !validKind(kind) {
		writeError(w, http.StatusBadRequest, "invalid media kind")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	const filter = ` WHERE organization_id = $1::uuid AND ($2::text = '' OR kind::text = $2::text)`
	var total int
	if err := h.pool.QueryRow(ctx, `SELECT count(*)::int FROM lmsapp.media_assets`+filter, p.OrganizationID.String(), kind).Scan(&total); err != nil {
		internalError(w, "count media", err)
		return
	}
	rows, err := h.pool.Query(ctx, `SELECT `+columns+` FROM lmsapp.media_assets`+filter+` ORDER BY id DESC LIMIT $3 OFFSET $4`, p.OrganizationID.String(), kind, limit, offset)
	if err != nil {
		internalError(w, "list media", err)
		return
	}
	defer rows.Close()
	items := make([]Asset, 0)
	for rows.Next() {
		item, err := scanAsset(rows)
		if err != nil {
			internalError(w, "scan media", err)
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		internalError(w, "iterate media", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "limit": limit, "offset": offset})
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	p, ok := adminPrincipal(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil || id == uuid.Nil {
		writeError(w, http.StatusBadRequest, "invalid media id")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	asset, err := scanAsset(h.pool.QueryRow(ctx, `SELECT `+columns+` FROM lmsapp.media_assets WHERE id = $1::uuid AND organization_id = $2::uuid`, id.String(), p.OrganizationID.String()))
	if errors.Is(err, core_postgres_pool.ErrNoRows) {
		writeError(w, http.StatusNotFound, "media not found")
		return
	}
	if err != nil {
		internalError(w, "get media", err)
		return
	}
	writeJSON(w, http.StatusOK, asset)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	p, ok := adminPrincipal(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil || id == uuid.Nil {
		writeError(w, http.StatusBadRequest, "invalid media id")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	const query = `DELETE FROM lmsapp.media_assets m
		WHERE m.id = $1::uuid AND m.organization_id = $2::uuid
			AND NOT EXISTS (SELECT 1 FROM lmsapp.lesson_blocks b
				WHERE b.media_asset_id = m.id AND b.organization_id = m.organization_id)
		RETURNING m.id::text`
	var deletedID string
	err = h.pool.QueryRow(ctx, query, id.String(), p.OrganizationID.String()).Scan(&deletedID)
	if err == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var pgerr *pgconn.PgError
	if errors.As(err, &pgerr) && pgerr.Code == "23503" {
		writeError(w, http.StatusConflict, "media is used by lesson blocks")
		return
	}
	if !errors.Is(err, core_postgres_pool.ErrNoRows) {
		internalError(w, "delete media", err)
		return
	}
	var exists bool
	if err := h.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lmsapp.media_assets WHERE id = $1::uuid AND organization_id = $2::uuid)`, id.String(), p.OrganizationID.String()).Scan(&exists); err != nil {
		internalError(w, "check media reference", err)
		return
	}
	if exists {
		writeError(w, http.StatusConflict, "media is used by lesson blocks")
	} else {
		writeError(w, http.StatusNotFound, "media not found")
	}
}

func scanAsset(row interface{ Scan(...any) error }) (Asset, error) {
	var asset Asset
	var title, mimeType, posterURL sql.NullString
	var size sql.NullInt64
	err := row.Scan(&asset.ID, &asset.Kind, &asset.URL, &title, &mimeType, &size, &posterURL)
	if err != nil {
		return Asset{}, err
	}
	if title.Valid {
		asset.Title = &title.String
	}
	if mimeType.Valid {
		asset.MimeType = &mimeType.String
	}
	if size.Valid {
		asset.SizeBytes = &size.Int64
	}
	if posterURL.Valid {
		asset.PosterURL = &posterURL.String
	}
	return asset, nil
}

func adminPrincipal(w http.ResponseWriter, r *http.Request) (core_auth.Principal, bool) {
	p, ok := core_auth.FromContext(r.Context())
	if !ok || p.UserID == uuid.Nil || p.OrganizationID == uuid.Nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return core_auth.Principal{}, false
	}
	if !core_auth.CanManage(p.Role) {
		writeError(w, http.StatusForbidden, "insufficient permissions")
		return core_auth.Principal{}, false
	}
	return p, true
}

func pagination(r *http.Request) (int, int, bool) {
	limit, offset := 50, 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 200 {
			return 0, 0, false
		}
		limit = n
	}
	if raw := r.URL.Query().Get("offset"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > 1000000 {
			return 0, 0, false
		}
		offset = n
	}
	return limit, offset, true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
func internalError(w http.ResponseWriter, operation string, err error) {
	slog.Error(operation, "error", err)
	writeError(w, http.StatusInternalServerError, "internal server error")
}
