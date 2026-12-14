package learning

import (
	"context"
	"net/http"
	"regexp"
	"unicode"
	"unicode/utf8"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	nullable "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/types"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	"github.com/google/uuid"
)

type Profile struct {
	ID               uuid.UUID `json:"id"`
	OrganizationID   uuid.UUID `json:"organization_id"`
	OrganizationName string    `json:"organization_name"`
	SubdivisionID    uuid.UUID `json:"subdivision_id"`
	SubdivisionName  string    `json:"subdivision_name"`
	FirstName        string    `json:"first_name"`
	LastName         string    `json:"last_name"`
	MiddleName       *string   `json:"middle_name"`
	Position         string    `json:"position"`
	Email            string    `json:"email"`
	AvatarURL        *string   `json:"avatar_url"`
	PhoneNumber      *string   `json:"phone_number"`
	Telegram         *string   `json:"telegram"`
	Whatsapp         *string   `json:"whatsapp"`
	VK               *string   `json:"vk"`
	HiredAt          *string   `json:"hired_at"`
	Status           string    `json:"status"`
	RequiresReauth   bool      `json:"requires_reauth,omitempty"`
}

func loadProfile(ctx context.Context, q queryer, p coreauth.Principal) (Profile, error) {
	var v Profile
	err := q.QueryRow(ctx, accessCTE+` SELECT u.id,u.organization_id,o.name,u.subdivision_id,s.name,u.first_name,u.last_name,u.middle_name,u.position,COALESCE(u.email,''),u.avatar_url,u.phone_number,u.telegram,u.whatsapp,u.vk,u.hired_at::text,u.status::text FROM me JOIN lmsapp.users u ON u.id=me.id JOIN lmsapp.organizations o ON o.id=u.organization_id JOIN lmsapp.subdivisions s ON s.id=u.subdivision_id AND s.organization_id=u.organization_id`, p.OrganizationID, p.UserID).Scan(&v.ID, &v.OrganizationID, &v.OrganizationName, &v.SubdivisionID, &v.SubdivisionName, &v.FirstName, &v.LastName, &v.MiddleName, &v.Position, &v.Email, &v.AvatarURL, &v.PhoneNumber, &v.Telegram, &v.Whatsapp, &v.VK, &v.HiredAt, &v.Status)
	return v, err
}
func (h *Handler) profile(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	ctx, cancel := h.requestContext(r)
	defer cancel()
	v, err := loadProfile(ctx, h.db, p)
	if err != nil {
		respond(w, err)
		return
	}
	adminapi.JSON(w, 200, v)
}

var phonePattern = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

func contactOK(value *string) bool {
	if value == nil {
		return true
	}
	if n := utf8.RuneCountInString(*value); n < 1 || n > 255 {
		return false
	}
	for _, r := range *value {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
func (h *Handler) patchProfile(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	var input struct {
		Phone    nullable.Nullable[string] `json:"phone_number"`
		Telegram nullable.Nullable[string] `json:"telegram"`
		Whatsapp nullable.Nullable[string] `json:"whatsapp"`
		VK       nullable.Nullable[string] `json:"vk"`
	}
	if !decode(w, r, &input) {
		return
	}
	if !input.Phone.Set && !input.Telegram.Set && !input.Whatsapp.Set && !input.VK.Set || input.Phone.Value != nil && !phonePattern.MatchString(*input.Phone.Value) || !contactOK(input.Telegram.Value) || !contactOK(input.Whatsapp.Value) || !contactOK(input.VK.Value) {
		respond(w, invalid("invalid contact fields"))
		return
	}
	ctx, cancel := h.requestContext(r)
	defer cancel()
	tag, err := h.db.Exec(ctx, accessCTE+` UPDATE lmsapp.users SET phone_number=CASE WHEN $3 THEN $4 ELSE phone_number END,telegram=CASE WHEN $5 THEN $6 ELSE telegram END,whatsapp=CASE WHEN $7 THEN $8 ELSE whatsapp END,vk=CASE WHEN $9 THEN $10 ELSE vk END WHERE organization_id=$1 AND id IN(SELECT id FROM me)`, p.OrganizationID, p.UserID, input.Phone.Set, input.Phone.Value, input.Telegram.Set, input.Telegram.Value, input.Whatsapp.Set, input.Whatsapp.Value, input.VK.Set, input.VK.Value)
	if err != nil {
		respond(w, err)
		return
	}
	if tag.RowsAffected() != 1 {
		respond(w, errForbidden)
		return
	}
	v, err := loadProfile(ctx, h.db, p)
	if err != nil {
		respond(w, err)
		return
	}
	v.RequiresReauth = false
	adminapi.JSON(w, 200, v)
}
