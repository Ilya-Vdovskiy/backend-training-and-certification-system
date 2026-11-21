package user

import (
	"context"
	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
	"strings"
)

// BulkRecord contains account metadata only. Credentials never appear in import reports.
type BulkRecord struct {
	SubdivisionID uuid.UUID `json:"subdivision_id"`
	LastName      string    `json:"last_name"`
	FirstName     string    `json:"first_name"`
	Email         string    `json:"email"`
	Login         string    `json:"login"`
	Role          string    `json:"role"`
	Status        string    `json:"status"`
	Position      string    `json:"position"`
}

func (v BulkRecord) Valid(p coreauth.Principal) bool {
	if v.Role == "owner" || v.Role == "super_admin" {
		return false
	}
	return (createRequest{SubdivisionID: v.SubdivisionID, LastName: v.LastName, FirstName: v.FirstName, Email: v.Email, Login: v.Login, Role: v.Role, Status: v.Status, Position: v.Position, Password: "placeholder-credential"}).valid(p) && p.CanAccessSubdivision(v.SubdivisionID)
}
func InsertBulk(ctx context.Context, tx pool.Tx, p coreauth.Principal, v BulkRecord, hash string) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `INSERT INTO lmsapp.users(organization_id,subdivision_id,last_name,first_name,role,status,position,email) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, p.OrganizationID, v.SubdivisionID, strings.TrimSpace(v.LastName), strings.TrimSpace(v.FirstName), v.Role, v.Status, strings.TrimSpace(v.Position), strings.ToLower(v.Email)).Scan(&id)
	if err == nil {
		_, err = tx.Exec(ctx, `INSERT INTO lmsapp.auth_details(user_id,login,password_hash,must_change_password) VALUES($1,$2,$3,true)`, id, strings.ToLower(v.Login), hash)
	}
	if err == nil && v.Role == "admin" {
		err = replaceScopes(ctx, tx, p.OrganizationID, id, []uuid.UUID{v.SubdivisionID})
	}
	return id, err
}
