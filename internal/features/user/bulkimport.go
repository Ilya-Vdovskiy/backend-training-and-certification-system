package user

import (
	"context"
	"errors"
	"strconv"
	"strings"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
)

// BulkRecord contains a new employee's details. Allocation of login suffixes
// takes place transactionally against the same unique index as direct creation.
type BulkRecord struct {
	SubdivisionID uuid.UUID
	LastName      string
	FirstName     string
	Email         string
	Login         string
	Position      string
	PhoneNumber   *string
	Telegram      *string
	Whatsapp      *string
	VK            *string
	HiredAt       *string
}

func (v BulkRecord) Valid(p coreauth.Principal) bool {
	return (createRequest{
		SubdivisionID: v.SubdivisionID, LastName: v.LastName, FirstName: v.FirstName,
		Email: v.Email, Login: v.Login, Position: v.Position, Role: "employee", Status: "active",
		PhoneNumber: v.PhoneNumber, HiredAt: v.HiredAt, Telegram: v.Telegram, Whatsapp: v.Whatsapp,
		VK: v.VK, Password: "placeholder-credential",
	}).valid(p) && p.CanAccessSubdivision(v.SubdivisionID)
}

var ErrBulkLoginUnavailable = errors.New("could not allocate employee login")

// InsertBulk reserves the first available login at or after suffix. The caller
// owns the transaction and rolls it back if any row in the import fails.
func InsertBulk(ctx context.Context, tx pool.Tx, p coreauth.Principal, v BulkRecord, hash string, suffix int) (id uuid.UUID, login string, nextSuffix int, err error) {
	var hiredAt any
	if v.HiredAt != nil {
		date, _ := parseHiredAt(*v.HiredAt)
		hiredAt = date
	}
	err = tx.QueryRow(ctx, `INSERT INTO lmsapp.users
		(organization_id,subdivision_id,last_name,first_name,role,status,position,email,phone_number,telegram,whatsapp,vk,hired_at)
		VALUES($1,$2,$3,$4,'employee','active',$5,NULLIF($6,''),$7,$8,$9,$10,$11) RETURNING id`,
		p.OrganizationID, v.SubdivisionID, strings.TrimSpace(v.LastName), strings.TrimSpace(v.FirstName),
		strings.TrimSpace(v.Position), strings.ToLower(v.Email), v.PhoneNumber, v.Telegram, v.Whatsapp, v.VK, hiredAt).Scan(&id)
	if err != nil {
		return uuid.Nil, "", suffix, err
	}
	for index := 0; index < 1000; index++ {
		login = v.Login
		if suffix > 1 {
			login += strconv.Itoa(suffix)
		}
		suffix++
		tag, err := tx.Exec(ctx, `INSERT INTO lmsapp.auth_details(user_id,login,password_hash,must_change_password)
			VALUES($1,$2,$3,true) ON CONFLICT (lower(login)) DO NOTHING`, id, login, hash)
		if err != nil {
			return uuid.Nil, "", suffix, err
		}
		if tag.RowsAffected() == 1 {
			return id, login, suffix, nil
		}
	}
	return uuid.Nil, "", suffix, ErrBulkLoginUnavailable
}
