package adminauth

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	core_postgres_pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
)

type tokenPool struct {
	org       uuid.UUID
	role      string
	hash      string
	updatedAt time.Time
	missing   bool
	scope     []uuid.UUID
	actorID   uuid.UUID
	actor     *tokenPool
}
type tokenRow struct{ pool *tokenPool }

func (r tokenRow) Scan(dst ...any) error {
	if r.pool.missing {
		return core_postgres_pool.ErrNoRows
	}
	if len(dst) == 1 {
		*dst[0].(*[]uuid.UUID) = append([]uuid.UUID{}, r.pool.scope...)
		return nil
	}
	*dst[0].(*uuid.UUID) = r.pool.org
	*dst[1].(*string) = r.pool.role
	*dst[2].(*string) = r.pool.hash
	*dst[3].(*time.Time) = r.pool.updatedAt
	return nil
}
func (p *tokenPool) QueryRow(_ context.Context, _ string, args ...any) core_postgres_pool.Row {
	if len(args) > 0 && args[0] == p.actorID && p.actor != nil {
		return tokenRow{p.actor}
	}
	return tokenRow{p}
}
func (p *tokenPool) Query(context.Context, string, ...any) (core_postgres_pool.Rows, error) {
	panic("unused")
}
func (p *tokenPool) Exec(context.Context, string, ...any) (core_postgres_pool.CommandTag, error) {
	panic("unused")
}
func (p *tokenPool) Close()                   {}
func (p *tokenPool) OpTimeout() time.Duration { return time.Second }

func TestVerifyTokenRejectsRoleChangeAndTampering(t *testing.T) {
	p := &tokenPool{org: uuid.New(), role: "owner", hash: "bcrypt-hash", updatedAt: time.Now().UTC().Truncate(time.Microsecond)}
	h, err := NewHandler(p, []byte(strings.Repeat("k", 32)), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	token, err := h.sign(claims{Subject: id, Expires: time.Now().Add(time.Hour).Unix(), PasswordDigest: passwordDigest(p.hash), Role: p.role, Revision: p.updatedAt.UnixNano()})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := h.VerifyToken(context.Background(), token)
	if err != nil || principal.UserID != id || principal.OrganizationID != p.org {
		t.Fatalf("valid token rejected: %+v, %v", principal, err)
	}
	p.role = "admin"
	if _, err = h.VerifyToken(context.Background(), token); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("role change accepted: %v", err)
	}
	p.role = "owner"
	p.updatedAt = p.updatedAt.Add(time.Microsecond)
	if _, err = h.VerifyToken(context.Background(), token); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("restored role reactivated old token: %v", err)
	}
	if _, err = h.VerifyToken(context.Background(), token+"x"); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("tampered signature accepted: %v", err)
	}
	p.missing = true
	if _, err = h.VerifyToken(context.Background(), token); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("disabled account accepted: %v", err)
	}
}

func TestLoginAdmissionLimitsDistinctNamesPerAddress(t *testing.T) {
	h, err := NewHandler(&tokenPool{}, []byte(strings.Repeat("k", 32)), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 30; i++ {
		login := uuid.NewString()
		if !h.admitLogin("127.0.0.1", login) {
			t.Fatalf("attempt %d was prematurely rejected", i)
		}
		h.finishLogin("127.0.0.1", login, false)
	}
	if h.admitLogin("127.0.0.1", uuid.NewString()) {
		t.Fatal("distinct logins bypassed address-wide limit")
	}
	if !h.admitLogin("127.0.0.2", "admin") {
		t.Fatal("other address was limited")
	}
	h.finishLogin("127.0.0.2", "admin", false)
}

func TestLoginAdmissionBoundsConcurrentChecks(t *testing.T) {
	h, err := NewHandler(&tokenPool{}, []byte(strings.Repeat("k", 32)), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < cap(h.verifySlots); i++ {
		if !h.admitLogin(uuid.NewString(), "admin") {
			t.Fatal("verification slot unexpectedly unavailable")
		}
	}
	if h.admitLogin(uuid.NewString(), "admin") {
		t.Fatal("concurrent verification limit bypassed")
	}
}

func TestClientIPTrustsOnlyConfiguredProxy(t *testing.T) {
	h, err := NewHandler(&tokenPool{}, []byte(strings.Repeat("k", 32)), time.Hour, "127.0.0.1/32")
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "/auth/login", nil)
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("X-Real-IP", "192.0.2.10")
	if got := h.clientIP(r); got != "192.0.2.10" {
		t.Fatalf("trusted proxy address = %q", got)
	}
	r.RemoteAddr = "198.51.100.5:1234"
	if got := h.clientIP(r); got != "198.51.100.5" {
		t.Fatalf("untrusted header overrode peer address: %q", got)
	}
}

func TestImpersonationChecksOperatorStateOnEveryRequest(t *testing.T) {
	actorID := uuid.New()
	actor := &tokenPool{org: uuid.New(), role: "super_admin", hash: "operator-hash", updatedAt: time.Now().UTC().Truncate(time.Microsecond)}
	target := &tokenPool{org: uuid.New(), role: "owner", hash: "leader-hash", updatedAt: actor.updatedAt, actorID: actorID, actor: actor}
	h, err := NewHandler(target, []byte(strings.Repeat("k", 32)), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	token, err := h.sign(claims{Subject: uuid.New(), Expires: time.Now().Add(time.Minute).Unix(), Role: "owner", Revision: target.updatedAt.UnixNano(), PasswordDigest: passwordDigest(target.hash), Actor: actorID, ActorRevision: actor.updatedAt.UnixNano(), ActorPasswordDigest: passwordDigest(actor.hash)})
	if err != nil {
		t.Fatal(err)
	}
	p, err := h.VerifyToken(context.Background(), token)
	if err != nil || p.ActorID != actorID {
		t.Fatalf("valid delegated session rejected: %v", err)
	}
	actor.role = "admin"
	if _, err = h.VerifyToken(context.Background(), token); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("demoted operator kept delegated access")
	}
	actor.role = "super_admin"
	actor.hash = "changed-password"
	if _, err = h.VerifyToken(context.Background(), token); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("operator password reset did not revoke session")
	}
	actor.hash = "operator-hash"
	actor.missing = true
	if _, err = h.VerifyToken(context.Background(), token); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("disabled operator kept delegated access")
	}
}

func TestAdminScopesAreLoadedFromCurrentDatabaseState(t *testing.T) {
	scope := uuid.New()
	p := &tokenPool{org: uuid.New(), role: "admin", hash: "hash", updatedAt: time.Now().UTC().Truncate(time.Microsecond), scope: []uuid.UUID{scope}}
	h, err := NewHandler(p, []byte(strings.Repeat("k", 32)), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	token, err := h.sign(claims{Subject: uuid.New(), Expires: time.Now().Add(time.Minute).Unix(), Role: "admin", Revision: p.updatedAt.UnixNano(), PasswordDigest: passwordDigest(p.hash)})
	if err != nil {
		t.Fatal(err)
	}
	got, err := h.VerifyToken(context.Background(), token)
	if err != nil || !got.CanAccessSubdivision(scope) {
		t.Fatal("assigned scope missing")
	}
	p.scope = nil
	got, err = h.VerifyToken(context.Background(), token)
	if err != nil || got.CanAccessSubdivision(scope) || got.ScopeIDs() == nil {
		t.Fatal("revoked scope became organization-wide access")
	}
}
