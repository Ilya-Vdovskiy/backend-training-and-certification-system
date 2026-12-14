package course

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

type deleteTestPool struct {
	pool.TransactionalPool
	tx *deleteTestTx
}

func (p deleteTestPool) Begin(context.Context) (pool.Tx, error) { return p.tx, nil }

type deleteTestTx struct {
	pool.Tx
	history   bool
	deletes   []string
	committed bool
}
type deleteTestRow struct {
	history bool
	locked  bool
}

func (r deleteTestRow) Scan(dest ...any) error {
	if r.locked {
		*dest[0].(*uuid.UUID) = uuid.New()
	} else {
		*dest[0].(*bool) = r.history
	}
	return nil
}

type emptyDeleteRows struct{ pool.Rows }

func (emptyDeleteRows) Next() bool { return false }
func (emptyDeleteRows) Err() error { return nil }
func (emptyDeleteRows) Close()     {}
func (t *deleteTestTx) Query(context.Context, string, ...any) (pool.Rows, error) {
	return emptyDeleteRows{}, nil
}
func (t *deleteTestTx) QueryRow(_ context.Context, query string, _ ...any) pool.Row {
	return deleteTestRow{history: t.history, locked: strings.HasPrefix(query, "SELECT id FROM")}
}
func (t *deleteTestTx) Exec(_ context.Context, query string, _ ...any) (pool.CommandTag, error) {
	t.deletes = append(t.deletes, query)
	return nil, nil
}
func (t *deleteTestTx) Commit(context.Context) error   { t.committed = true; return nil }
func (t *deleteTestTx) Rollback(context.Context) error { return nil }
func TestPhysicalCourseDeleteProtectsHistoryAndDepartmentScope(t *testing.T) {
	for _, tc := range []struct {
		name, role string
		history    bool
		want       error
		deletes    int
	}{{"history preserved", "owner", true, errConflict, 0}, {"unused course and linked tests removed", "owner", false, nil, 2}, {"global course read only for admin", "admin", false, resourcescope.ErrForbidden, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			tx := &deleteTestTx{history: tc.history}
			h := New(deleteTestPool{tx: tx})
			p := coreauth.Principal{OrganizationID: uuid.New(), UserID: uuid.New(), Role: tc.role, SubdivisionIDs: []uuid.UUID{uuid.New()}}
			err := h.deleteRow(context.Background(), p, uuid.New())
			if !errors.Is(err, tc.want) {
				t.Fatalf("error=%v,want%v", err, tc.want)
			}
			if len(tx.deletes) != tc.deletes {
				t.Fatalf("destructive queries=%d,want%d", len(tx.deletes), tc.deletes)
			}
			if tx.committed != (tc.want == nil) {
				t.Fatalf("commit=%v", tx.committed)
			}
		})
	}
}
