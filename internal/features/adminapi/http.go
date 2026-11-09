package adminapi

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"

	core_auth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/google/uuid"
)

var ErrInvalid = errors.New("invalid request")

func Decode(r *http.Request, dst any) error {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return ErrInvalid
	}
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return ErrInvalid
	}
	if err := dec.Decode(new(any)); !errors.Is(err, io.EOF) {
		return ErrInvalid
	}
	return nil
}

func JSON(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(value)
}

func Error(w http.ResponseWriter, code int, message string) {
	JSON(w, code, map[string]string{"message": message})
}

func Principal(r *http.Request) (core_auth.Principal, bool) {
	p, ok := core_auth.FromContext(r.Context())
	if !ok || p.UserID == uuid.Nil || p.OrganizationID == uuid.Nil || (p.Role != "owner" && p.Role != "admin") {
		return core_auth.Principal{}, false
	}
	return p, true
}

func ID(r *http.Request) (uuid.UUID, error) {
	return uuid.Parse(r.PathValue("id"))
}

func Page(r *http.Request) (int, int, error) {
	limit, offset := 50, 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 100 {
			return 0, 0, ErrInvalid
		}
		limit = v
	}
	if raw := r.URL.Query().Get("offset"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 || v > 1000000 {
			return 0, 0, ErrInvalid
		}
		offset = v
	}
	return limit, offset, nil
}
