package settings

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	_ "time/tzdata"

	core_http_server "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/server"
	core_http_types "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/types"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	core_postgres_pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
	"golang.org/x/text/language"
)

type Handler struct{ pool core_postgres_pool.Pool }

func NewHandler(pool core_postgres_pool.Pool) *Handler { return &Handler{pool: pool} }
func (h *Handler) Routes() []core_http_server.Route {
	return []core_http_server.Route{
		{Method: http.MethodGet, Path: "/admin/settings", Handler: h.Get},
		{Method: http.MethodPatch, Path: "/admin/settings", Handler: h.Patch},
	}
}

type Settings struct {
	OrganizationID     uuid.UUID `json:"organization_id"`
	Locale             string    `json:"locale"`
	Timezone           string    `json:"timezone"`
	EmailNotifications bool      `json:"email_notifications"`
	InAppNotifications bool      `json:"in_app_notifications"`
}

func scan(s interface{ Scan(...any) error }) (Settings, error) {
	var v Settings
	err := s.Scan(&v.OrganizationID, &v.Locale, &v.Timezone, &v.EmailNotifications, &v.InAppNotifications)
	return v, err
}

var localePattern = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8}){0,3}$`)

func localeValue(s string) (string, bool) {
	if len(s) > 35 || !localePattern.MatchString(s) {
		return "", false
	}
	tag, err := language.Parse(s)
	if err != nil || tag == language.Und {
		return "", false
	}
	return tag.String(), true
}
func timezoneOK(s string) bool {
	if len(s) == 0 || len(s) > 64 || strings.EqualFold(s, "Local") {
		return false
	}
	_, err := time.LoadLocation(s)
	return err == nil
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	p, ok := adminapi.Principal(r)
	if !ok {
		adminapi.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	v, err := scan(h.pool.QueryRow(ctx, `SELECT v.id,COALESCE(s.locale,'ru-RU'),COALESCE(s.timezone,'UTC'),COALESCE(s.email_notifications,true),COALESCE(s.in_app_notifications,true)
		FROM lmsapp.organizations v LEFT JOIN lmsapp.organization_settings s ON s.organization_id=v.id
		WHERE v.id=$1 AND v.is_active=true AND v.archived_at IS NULL`, p.OrganizationID))
	if errors.Is(err, core_postgres_pool.ErrNoRows) {
		adminapi.Error(w, http.StatusNotFound, "organization not found")
		return
	}
	if err != nil {
		adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	adminapi.JSON(w, http.StatusOK, v)
}

type patchRequest struct {
	Locale             core_http_types.Nullable[string] `json:"locale"`
	Timezone           core_http_types.Nullable[string] `json:"timezone"`
	EmailNotifications core_http_types.Nullable[bool]   `json:"email_notifications"`
	InAppNotifications core_http_types.Nullable[bool]   `json:"in_app_notifications"`
}

func (p *patchRequest) validate() bool {
	if !p.Locale.Set && !p.Timezone.Set && !p.EmailNotifications.Set && !p.InAppNotifications.Set {
		return false
	}
	if p.Locale.Set {
		if p.Locale.Value == nil {
			return false
		}
		locale, ok := localeValue(*p.Locale.Value)
		if !ok {
			return false
		}
		p.Locale.Value = &locale
	}
	if p.Timezone.Set && (p.Timezone.Value == nil || !timezoneOK(*p.Timezone.Value)) {
		return false
	}
	if p.EmailNotifications.Set && p.EmailNotifications.Value == nil {
		return false
	}
	if p.InAppNotifications.Set && p.InAppNotifications.Value == nil {
		return false
	}
	return true
}

func (h *Handler) Patch(w http.ResponseWriter, r *http.Request) {
	p, ok := adminapi.Principal(r)
	if !ok {
		adminapi.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if p.Role != "admin" && p.Role != "super_admin" {
		adminapi.Error(w, http.StatusForbidden, "forbidden")
		return
	}
	var v patchRequest
	if adminapi.Decode(r, &v) != nil || !v.validate() {
		adminapi.Error(w, http.StatusBadRequest, "invalid request")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.pool.OpTimeout())
	defer cancel()
	s, err := scan(h.pool.QueryRow(ctx, `INSERT INTO lmsapp.organization_settings(organization_id,locale,timezone,email_notifications,in_app_notifications)
		SELECT o.id,COALESCE($2,'ru-RU'),COALESCE($3,'UTC'),COALESCE($4,true),COALESCE($5,true)
		FROM lmsapp.organizations o WHERE o.id=$1 AND o.is_active=true AND o.archived_at IS NULL
		ON CONFLICT (organization_id) DO UPDATE SET locale=COALESCE($2,lmsapp.organization_settings.locale),
		timezone=COALESCE($3,lmsapp.organization_settings.timezone),
		email_notifications=COALESCE($4,lmsapp.organization_settings.email_notifications),
		in_app_notifications=COALESCE($5,lmsapp.organization_settings.in_app_notifications),updated_at=now()
		RETURNING organization_id,locale,timezone,email_notifications,in_app_notifications`, p.OrganizationID, v.Locale.Value, v.Timezone.Value, v.EmailNotifications.Value, v.InAppNotifications.Value))
	if errors.Is(err, core_postgres_pool.ErrNoRows) {
		adminapi.Error(w, http.StatusNotFound, "organization not found")
		return
	}
	if err != nil {
		adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	adminapi.JSON(w, http.StatusOK, s)
}
