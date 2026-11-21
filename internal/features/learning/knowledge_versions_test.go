package learning

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
)

type ackTestPool struct {
	pool.TransactionalPool
	tx *ackTestTx
}

func (p ackTestPool) Begin(context.Context) (pool.Tx, error) { return p.tx, nil }
func (p ackTestPool) OpTimeout() time.Duration               { return time.Second }

type ackTestTx struct {
	pool.Tx
	version, collection uuid.UUID
	denied, committed   bool
	inserts             int
}
type ackTestRow func(...any) error

func (r ackTestRow) Scan(v ...any) error { return r(v...) }
func (tx *ackTestTx) QueryRow(_ context.Context, q string, args ...any) pool.Row {
	return ackTestRow(func(v ...any) error {
		switch {
		case strings.HasPrefix(q, "SELECT id FROM"):
			*v[0].(*uuid.UUID) = tx.collection
		case strings.HasPrefix(q, "WITH me"):
			if tx.denied {
				return pool.ErrNoRows
			}
			if !strings.Contains(q, "v.version=l.published_version OR a.user_id IS NOT NULL") || !strings.Contains(q, "snapshot->'subdivision_ids'") {
				panic("historical snapshot scope guard missing")
			}
			*v[0].(*uuid.UUID) = tx.version
			*v[1].(*int) = 2
			*v[2].(*json.RawMessage) = json.RawMessage(`{"id":"` + tx.collection.String() + `","title":"Published","items":[]}`)
			*v[3].(*time.Time) = time.Unix(1, 0)
			*v[4].(**time.Time) = nil
		case strings.HasPrefix(q, "INSERT INTO lmsapp.standard_acknowledgments"):
			if args[1] != tx.version {
				panic("foreign version inserted")
			}
			tx.inserts++
			*v[0].(*time.Time) = time.Unix(2, 0)
		}
		return nil
	})
}
func (tx *ackTestTx) Commit(context.Context) error   { tx.committed = true; return nil }
func (tx *ackTestTx) Rollback(context.Context) error { return nil }
func TestAcknowledgmentPinsCurrentPublishedVersionAndRejectsUnauthorizedCollections(t *testing.T) {
	for _, tc := range []struct {
		name            string
		foreign, denied bool
		status, inserts int
	}{{"current version", false, false, 200, 1}, {"arbitrary version", true, false, 409, 0}, {"outside employee scope", false, true, 404, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			tx := &ackTestTx{version: uuid.New(), collection: uuid.New(), denied: tc.denied}
			version := tx.version
			if tc.foreign {
				version = uuid.New()
			}
			h := New(ackTestPool{tx: tx})
			r := httptest.NewRequest("POST", "/employee/collections/x/acknowledge", strings.NewReader(`{"version_id":"`+version.String()+`"}`))
			r.Header.Set("Content-Type", "application/json")
			r.SetPathValue("id", tx.collection.String())
			r = r.WithContext(coreauth.WithPrincipal(r.Context(), coreauth.Principal{UserID: uuid.New(), OrganizationID: uuid.New(), Role: "employee", SubdivisionIDs: []uuid.UUID{uuid.New()}}))
			w := httptest.NewRecorder()
			h.acknowledge(w, r)
			if w.Code != tc.status || tx.inserts != tc.inserts {
				t.Fatalf("status=%d inserts=%d body=%s", w.Code, tx.inserts, w.Body.String())
			}
			if tx.committed != (tc.status == 200) {
				t.Fatal("incorrect transaction commit")
			}
		})
	}
}
func TestVersionQueryRejectsMalformedAndNonpositiveValues(t *testing.T) {
	for _, value := range []string{"-1", "0", "abc", "1.5"} {
		r := httptest.NewRequest("GET", "/?version="+value, nil)
		if _, err := requestedVersion(r); err == nil {
			t.Errorf("accepted version %q", value)
		}
	}
}
