package course

import (
	"context"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/resourcescope"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
)

var errCloneLoaded = errors.New("clone completed and load requested")

type cloneTestPool struct {
	pool.TransactionalPool
	tx *cloneTestTx
}

func (p cloneTestPool) Begin(context.Context) (pool.Tx, error) { return p.tx, nil }
func (p cloneTestPool) QueryRow(context.Context, string, ...any) pool.Row {
	return cloneTestRow(func(...any) error { return errCloneLoaded })
}

type cloneTestTx struct {
	pool.Tx
	family, module, exam, question uuid.UUID
	draft, published, committed    bool
	writes                         []cloneWrite
}
type cloneWrite struct {
	query string
	args  []any
}
type cloneTestRow func(...any) error

func (r cloneTestRow) Scan(v ...any) error { return r(v...) }

type cloneRows struct {
	ids   []uuid.UUID
	index int
}

func (r *cloneRows) Next() bool          { return r.index < len(r.ids) }
func (r *cloneRows) Scan(v ...any) error { *v[0].(*uuid.UUID) = r.ids[r.index]; r.index++; return nil }
func (r *cloneRows) Close()              {}
func (r *cloneRows) Err() error          { return nil }
func (tx *cloneTestTx) Query(_ context.Context, q string, _ ...any) (pool.Rows, error) {
	ids := []uuid.UUID{}
	switch {
	case strings.Contains(q, "FROM lmsapp.course_modules"):
		ids = append(ids, tx.module)
	case strings.Contains(q, "FROM lmsapp.exams"):
		ids = append(ids, tx.exam)
	case strings.Contains(q, "FROM lmsapp.questions"):
		ids = append(ids, tx.question)
	}
	return &cloneRows{ids: ids}, nil
}
func (tx *cloneTestTx) QueryRow(_ context.Context, q string, _ ...any) pool.Row {
	return cloneTestRow(func(v ...any) error {
		if strings.Contains(q, "SELECT family_id") {
			*v[0].(*uuid.UUID) = tx.family
			*v[1].(*string) = "published"
			*v[2].(*string) = "Safety"
			*v[3].(*bool) = tx.published
		} else {
			*v[0].(*int) = 2
			*v[1].(*bool) = tx.draft
		}
		return nil
	})
}
func (tx *cloneTestTx) Exec(_ context.Context, q string, args ...any) (pool.CommandTag, error) {
	tx.writes = append(tx.writes, cloneWrite{q, args})
	return nil, nil
}
func (tx *cloneTestTx) Commit(context.Context) error   { tx.committed = true; return nil }
func (tx *cloneTestTx) Rollback(context.Context) error { return nil }
func TestRevisionAndIndependentCopyAllocateFreshStructuralIDsWithoutLearnerWrites(t *testing.T) {
	for _, independent := range []bool{false, true} {
		t.Run(map[bool]string{false: "revision", true: "independent"}[independent], func(t *testing.T) {
			tx := &cloneTestTx{family: uuid.New(), module: uuid.New(), exam: uuid.New(), question: uuid.New(), published: true}
			h := New(cloneTestPool{tx: tx})
			_, err := h.clone(context.Background(), coreauth.Principal{Role: "owner", OrganizationID: uuid.New(), UserID: uuid.New()}, uuid.New(), independent, cloneInput{})
			if !errors.Is(err, errCloneLoaded) || !tx.committed {
				t.Fatalf("clone did not commit: %v", err)
			}
			fresh := map[string]uuid.UUID{}
			for _, write := range tx.writes {
				q := write.query
				if strings.Contains(q, "course_assignments") || strings.Contains(q, "user_course_progress") || strings.Contains(q, "exam_attempts") {
					t.Fatal("clone modified learner history")
				}
				for _, table := range []string{"courses", "course_modules", "exams", "questions"} {
					if strings.HasPrefix(q, "INSERT INTO lmsapp."+table+"(") {
						id := write.args[2].(uuid.UUID)
						if id == uuid.Nil || id == tx.module || id == tx.exam || id == tx.question {
							t.Fatal("source structural identity reused")
						}
						fresh[table] = id
					}
				}
				if strings.HasPrefix(q, "INSERT INTO lmsapp.courses(") {
					family := write.args[4].(uuid.UUID)
					version := write.args[5].(int)
					if independent && (family == tx.family || version != 1 || write.args[6] != nil) {
						t.Fatal("independent copy retained lineage")
					}
					if !independent && (family != tx.family || version != 2 || write.args[6] == nil) {
						t.Fatal("revision lost lineage")
					}
				}
				if strings.Contains(q, "INSERT INTO lmsapp.lesson_blocks") && (!strings.Contains(q, "gen_random_uuid()") || write.args[2] != fresh["course_modules"]) {
					t.Fatal("blocks not remapped to fresh module")
				}
				if strings.Contains(q, "INSERT INTO lmsapp.question_options") && (!strings.Contains(q, "gen_random_uuid()") || write.args[2] != fresh["questions"]) {
					t.Fatal("options not remapped to fresh question")
				}
			}
			if len(fresh) != 4 {
				t.Fatalf("cloned structural tables=%d", len(fresh))
			}
		})
	}
}
func TestRevisionRejectsExistingDraftAndReadOnlyScope(t *testing.T) {
	for _, tc := range []struct {
		name, role       string
		draft, published bool
		want             error
	}{{"family draft exists", "owner", true, true, errConflict}, {"source not published", "owner", false, false, errConflict}, {"admin global read only", "admin", false, true, resourcescope.ErrForbidden}} {
		t.Run(tc.name, func(t *testing.T) {
			tx := &cloneTestTx{family: uuid.New(), draft: tc.draft, published: tc.published}
			h := New(cloneTestPool{tx: tx})
			_, err := h.clone(context.Background(), coreauth.Principal{Role: tc.role, OrganizationID: uuid.New(), UserID: uuid.New(), SubdivisionIDs: []uuid.UUID{uuid.New()}}, uuid.New(), false, cloneInput{})
			if !errors.Is(err, tc.want) || tx.committed {
				t.Fatalf("error=%v committed=%v", err, tx.committed)
			}
		})
	}
}
func TestCloneTitlesFitDatabaseLimitWithUnicode(t *testing.T) {
	title := strings.Repeat("Я", 100)
	for _, independent := range []bool{false, true} {
		result := cloneTitle(title, 20, independent, uuid.New())
		if utf8.RuneCountInString(result) > 100 || !strings.HasPrefix(result, "Я") {
			t.Fatalf("invalid clone title %q", result)
		}
	}
}
