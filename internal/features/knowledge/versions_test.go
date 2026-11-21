package knowledge

import (
	"context"
	"errors"
	"strings"
	"testing"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/resourcescope"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
)

type versionTestPool struct {
	pool.TransactionalPool
	tx *versionTestTx
}

func (p versionTestPool) Begin(context.Context) (pool.Tx, error) { return p.tx, nil }

type versionTestTx struct {
	pool.Tx
	current   int
	scope     []uuid.UUID
	calls     []string
	committed bool
}
type versionTestRow func(...any) error

func (r versionTestRow) Scan(v ...any) error { return r(v...) }

type scopeRows struct {
	ids   []uuid.UUID
	index int
}

func (r *scopeRows) Next() bool          { return r.index < len(r.ids) }
func (r *scopeRows) Scan(v ...any) error { *v[0].(*uuid.UUID) = r.ids[r.index]; r.index++; return nil }
func (r *scopeRows) Err() error          { return nil }
func (r *scopeRows) Close()              {}
func (tx *versionTestTx) Query(context.Context, string, ...any) (pool.Rows, error) {
	return &scopeRows{ids: tx.scope}, nil
}
func (tx *versionTestTx) QueryRow(_ context.Context, q string, _ ...any) pool.Row {
	tx.calls = append(tx.calls, q)
	return versionTestRow(func(v ...any) error {
		switch {
		case strings.Contains(q, "SELECT is_active"):
			*v[0].(*bool) = true
		case strings.Contains(q, "SELECT published_version"):
			*v[0].(*int) = tx.current
		default:
			return errors.New("unexpected query after rejected publication")
		}
		return nil
	})
}
func (tx *versionTestTx) Commit(context.Context) error   { tx.committed = true; return nil }
func (tx *versionTestTx) Rollback(context.Context) error { return nil }
func TestPublicationRejectsStaleVersionAndPartialScopeBeforeSnapshot(t *testing.T) {
	own, other := uuid.New(), uuid.New()
	for _, tc := range []struct {
		name, role string
		scope      []uuid.UUID
		expected   int
		want       error
	}{{"stale publication", "owner", nil, 1, errConflict}, {"admin cannot publish multi-department collection", "admin", []uuid.UUID{own, other}, 2, resourcescope.ErrForbidden}, {"admin cannot publish organization-wide collection", "admin", nil, 2, resourcescope.ErrForbidden}} {
		t.Run(tc.name, func(t *testing.T) {
			tx := &versionTestTx{current: 2, scope: tc.scope}
			h := New(versionTestPool{tx: tx})
			_, err := h.publishSnapshot(context.Background(), coreauth.Principal{Role: tc.role, UserID: uuid.New(), OrganizationID: uuid.New(), SubdivisionIDs: []uuid.UUID{own}}, uuid.New(), publishInput{ExpectedVersion: tc.expected})
			if !errors.Is(err, tc.want) {
				t.Fatalf("error=%v want=%v", err, tc.want)
			}
			if tx.committed {
				t.Fatal("rejected publication committed")
			}
		})
	}
}
