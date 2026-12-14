package auth

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

var ErrStorageUnavailable = errors.New("authentication storage unavailable")

type Principal struct {
	SessionID          uuid.UUID
	ActorSessionID     uuid.UUID
	MustChangePassword bool
	UserID             uuid.UUID
	OrganizationID     uuid.UUID
	Role               string
	SubdivisionIDs     []uuid.UUID
	ActorID            uuid.UUID
}

type principalKey struct{}

func WithPrincipal(ctx context.Context, principal Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, principal)
}

func FromContext(ctx context.Context) (Principal, bool) {
	principal, ok := ctx.Value(principalKey{}).(Principal)
	return principal, ok
}

func CanManage(role string) bool {
	switch role {
	case "owner", "admin", "super_admin":
		return true
	default:
		return false
	}
}

// CanAuthenticate is deliberately separate from administrative permissions.
// Signing in as an employee never grants access to management routes.
func CanAuthenticate(role string) bool {
	return role == "employee" || CanManage(role)
}

func (p Principal) OrganizationWide() bool { return p.Role == "owner" }

func (p Principal) CanAccessSubdivision(id uuid.UUID) bool {
	if p.OrganizationWide() {
		return true
	}
	if p.Role != "admin" {
		return false
	}
	for _, allowed := range p.SubdivisionIDs {
		if allowed == id {
			return true
		}
	}
	return false
}

// ScopeIDs returns nil only for an organization owner. An empty, non-nil slice
// deliberately gives a department administrator access to no subdivisions.
func (p Principal) ScopeIDs() []uuid.UUID {
	if p.OrganizationWide() {
		return nil
	}
	if p.SubdivisionIDs == nil {
		return []uuid.UUID{}
	}
	return p.SubdivisionIDs
}
