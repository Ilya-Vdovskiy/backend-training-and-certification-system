package onboarding

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	coreauth "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/auth"
	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

type fakeRow func(...any) error

func (f fakeRow) Scan(dst ...any) error { return f(dst...) }

type fakeTag int64

func (f fakeTag) RowsAffected() int64 { return int64(f) }

type onboardingPool struct {
	mu                                 sync.Mutex
	org, user, invite                  uuid.UUID
	token                              []byte
	expires                            time.Time
	accepted                           bool
	passwordHash                       string
	imported, failAt, begins, capacity int
}
type onboardingTx struct {
	p            *onboardingPool
	delta        int
	accepted     bool
	passwordHash string
	done         bool
	orgLocked    bool
}

func (p *onboardingPool) OpTimeout() time.Duration                                 { return 3 * time.Second }
func (p *onboardingPool) Close()                                                   {}
func (p *onboardingPool) Query(context.Context, string, ...any) (pool.Rows, error) { panic("unused") }
func (p *onboardingPool) Exec(context.Context, string, ...any) (pool.CommandTag, error) {
	panic("unused")
}
func (p *onboardingPool) Begin(context.Context) (pool.Tx, error) {
	p.mu.Lock()
	p.begins++
	return &onboardingTx{p: p}, nil
}
func (p *onboardingPool) QueryRow(_ context.Context, sql string, args ...any) pool.Row {
	return fakeRow(func(dst ...any) error {
		p.mu.Lock()
		defer p.mu.Unlock()
		return (&onboardingTx{p: p}).scan(sql, args, dst)
	})
}
func (tx *onboardingTx) QueryRow(_ context.Context, sql string, args ...any) pool.Row {
	return fakeRow(func(dst ...any) error { return tx.scan(sql, args, dst) })
}
func (tx *onboardingTx) Query(context.Context, string, ...any) (pool.Rows, error) { panic("unused") }
func (tx *onboardingTx) scan(sql string, args, dst []any) error {
	switch {
	case strings.Contains(sql, "FROM lmsapp.organizations WHERE"):
		tx.orgLocked = true
		*dst[0].(*uuid.UUID) = tx.p.org
		return nil
	case strings.Contains(sql, "SELECT max_users"):
		*dst[0].(*int) = tx.p.capacity
		*dst[1].(*int) = tx.p.imported
		return nil
	case strings.Contains(sql, "SELECT count(*) FROM lmsapp.subdivisions"):
		*dst[0].(*int) = len(args[1].([]uuid.UUID))
		return nil
	case strings.HasPrefix(sql, "SELECT EXISTS"):
		*dst[0].(*bool) = false
		return nil
	case strings.HasPrefix(sql, "INSERT INTO lmsapp.users"):
		if !tx.orgLocked {
			return fmt.Errorf("organization not locked before insert")
		}
		tx.delta++
		if tx.p.failAt == tx.delta {
			return &pgconn.PgError{Code: "23505"}
		}
		*dst[0].(*uuid.UUID) = uuid.New()
		return nil
	case strings.Contains(sql, "FROM lmsapp.user_invitations i JOIN"):
		if tx.p.accepted || tx.accepted || !bytes.Equal(args[0].([]byte), tx.p.token) || !tx.p.expires.After(time.Now()) {
			return pool.ErrNoRows
		}
		if strings.HasPrefix(sql, "SELECT i.organization_id") {
			*dst[0].(*uuid.UUID) = tx.p.org
			return nil
		}
		if strings.HasPrefix(sql, "SELECT u.id,i.id") {
			*dst[0].(*uuid.UUID) = tx.p.user
			*dst[1].(*uuid.UUID) = tx.p.invite
			return nil
		}
		*dst[0].(*string) = "Команда"
		*dst[1].(*time.Time) = tx.p.expires
		return nil
	default:
		return fmt.Errorf("unexpected SQL: %s", sql)
	}
}
func (tx *onboardingTx) Exec(_ context.Context, sql string, args ...any) (pool.CommandTag, error) {
	if strings.HasPrefix(sql, "UPDATE lmsapp.user_invitations") {
		if tx.p.accepted || tx.accepted {
			return fakeTag(0), nil
		}
		tx.accepted = true
	}
	if strings.HasPrefix(sql, "UPDATE lmsapp.auth_details") {
		tx.passwordHash = args[1].(string)
	}
	return fakeTag(1), nil
}
func (tx *onboardingTx) Commit(context.Context) error {
	tx.p.imported += tx.delta
	tx.p.accepted = tx.accepted || tx.p.accepted
	if tx.passwordHash != "" {
		tx.p.passwordHash = tx.passwordHash
	}
	tx.done = true
	tx.p.mu.Unlock()
	return nil
}
func (tx *onboardingTx) Rollback(context.Context) error {
	if !tx.done {
		tx.done = true
		tx.p.mu.Unlock()
	}
	return nil
}
func jsonRequest(path string, body any, p *coreauth.Principal) *http.Request {
	b, _ := json.Marshal(body)
	r := httptest.NewRequest("POST", path, bytes.NewReader(b))
	r.Header.Set("Content-Type", "application/json")
	if p != nil {
		r = r.WithContext(coreauth.WithPrincipal(r.Context(), *p))
	}
	return r
}
func csvRows(sub uuid.UUID, count int) string {
	var b strings.Builder
	b.WriteString(csvHeader + "\n")
	for i := 0; i < count; i++ {
		fmt.Fprintf(&b, "Петров,Иван,p%d@example.test,person%d,%s,employee,training,Специалист\n", i, i, sub)
	}
	return b.String()
}
func TestCSVRejectsEscalationDuplicatesAndOversize(t *testing.T) {
	sub := uuid.New()
	owner := coreauth.Principal{Role: "owner"}
	admin := coreauth.Principal{Role: "admin", SubdivisionIDs: []uuid.UUID{sub}}
	for _, tc := range []struct {
		name, raw string
		p         coreauth.Principal
	}{{"owner escalation", strings.Replace(csvRows(sub, 1), "employee", "owner", 1), owner}, {"admin escalation", strings.Replace(csvRows(sub, 1), "employee", "admin", 1), admin}, {"scope", csvRows(uuid.New(), 1), admin}, {"duplicates", csvHeader + "\n" + strings.Repeat(strings.Split(csvRows(sub, 1), "\n")[1]+"\n", 2), owner}, {"limit", csvRows(sub, 501), owner}, {"header", "email,password\nsecret,secret", owner}} {
		t.Run(tc.name, func(t *testing.T) {
			if _, errs := parseCSV(tc.raw, tc.p); len(errs) == 0 {
				t.Fatal("invalid CSV accepted")
			}
		})
	}
	if records, errs := parseCSV(csvRows(sub, 2), admin); len(errs) != 0 || len(records) != 2 {
		t.Fatalf("valid scoped CSV rejected: %v", errs)
	}
}
func TestImportDryRunAtomicFailureAndConfirmation(t *testing.T) {
	p := coreauth.Principal{UserID: uuid.New(), OrganizationID: uuid.New(), Role: "owner"}
	sub := uuid.New()
	db := &onboardingPool{org: p.OrganizationID, capacity: 1000}
	h := NewHandler(db)
	raw := csvRows(sub, 2)
	w := httptest.NewRecorder()
	h.Import(w, jsonRequest("/admin/onboarding/import", map[string]any{"csv": raw, "dry_run": true}, &p))
	if w.Code != 200 || db.imported != 0 {
		t.Fatalf("dryrun wrote data: %d %s", w.Code, w.Body.String())
	}
	var report importReport
	if json.Unmarshal(w.Body.Bytes(), &report) != nil || !report.Valid || report.Confirmation == "" {
		t.Fatal("missing validated preview")
	}
	w = httptest.NewRecorder()
	h.Import(w, jsonRequest("/admin/onboarding/import", map[string]any{"csv": raw + "\n", "dry_run": false, "confirmation": report.Confirmation}, &p))
	if w.Code != 409 {
		t.Fatal("changed CSV confirmed")
	}
	db.failAt = 2
	w = httptest.NewRecorder()
	h.Import(w, jsonRequest("/admin/onboarding/import", map[string]any{"csv": raw, "dry_run": false, "confirmation": report.Confirmation}, &p))
	if w.Code != 409 || db.imported != 0 {
		t.Fatalf("failed import partially committed: %d rows %d", w.Code, db.imported)
	}
	db.failAt = 0
	w = httptest.NewRecorder()
	h.Import(w, jsonRequest("/admin/onboarding/import", map[string]any{"csv": raw, "dry_run": false, "confirmation": report.Confirmation}, &p))
	if w.Code != 201 || db.imported != 2 {
		t.Fatalf("valid import failed: %d %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "password") || strings.Contains(w.Body.String(), "token") {
		t.Fatal("import leaked credentials")
	}
}
func TestImportQuotaAndRowValidationPreventWrites(t *testing.T) {
	p := coreauth.Principal{UserID: uuid.New(), OrganizationID: uuid.New(), Role: "owner"}
	db := &onboardingPool{org: p.OrganizationID, capacity: 1}
	h := NewHandler(db)
	w := httptest.NewRecorder()
	h.Import(w, jsonRequest("/admin/onboarding/import", map[string]any{"csv": csvRows(uuid.New(), 2), "dry_run": true}, &p))
	var report importReport
	_ = json.Unmarshal(w.Body.Bytes(), &report)
	if w.Code != 200 || report.Valid || len(report.Errors) != 1 || report.Errors[0].Row != 3 || db.imported != 0 {
		t.Fatalf("quota not previewed: %s", w.Body.String())
	}
}
func TestInvitationSingleUseConcurrentAcceptanceAndNoSecretEcho(t *testing.T) {
	token, hash, _ := secret()
	db := &onboardingPool{org: uuid.New(), user: uuid.New(), invite: uuid.New(), token: hash, expires: time.Now().Add(time.Hour)}
	h := NewHandler(db)
	w := httptest.NewRecorder()
	h.InspectInvitation(w, jsonRequest("/auth/invitations/inspect", map[string]any{"token": token}, nil))
	if w.Code != 200 || strings.Contains(w.Body.String(), token) || strings.Contains(w.Body.String(), "email") {
		t.Fatal("inspect leaked invitation or identity")
	}
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := httptest.NewRecorder()
			h.AcceptInvitation(w, jsonRequest("/auth/invitations/accept", map[string]any{"token": token, "new_password": "my-new-long-password"}, nil))
			if strings.Contains(w.Body.String(), token) || strings.Contains(w.Body.String(), "my-new-long-password") {
				t.Error("accept leaked secrets")
			}
			codes <- w.Code
		}()
	}
	wg.Wait()
	close(codes)
	success, gone := 0, 0
	for code := range codes {
		if code == 200 {
			success++
		}
		if code == 410 {
			gone++
		}
	}
	if success != 1 || gone != 1 {
		t.Fatalf("single-use race: success %d gone %d", success, gone)
	}
	if bcrypt.CompareHashAndPassword([]byte(db.passwordHash), []byte("my-new-long-password")) != nil {
		t.Fatal("password not hashed")
	}
}
func TestInvitationExpiryRotationAndPublicRateLimits(t *testing.T) {
	old, _, _ := secret()
	current, hash, _ := secret()
	db := &onboardingPool{token: hash, expires: time.Now().Add(time.Hour)}
	h := NewHandler(db)
	for _, token := range []string{old, current} {
		if token == current {
			db.expires = time.Now().Add(-time.Minute)
		}
		w := httptest.NewRecorder()
		h.InspectInvitation(w, jsonRequest("/auth/invitations/inspect", map[string]any{"token": token}, nil))
		if w.Code != 410 {
			t.Fatalf("expired/rotated link accepted: %d", w.Code)
		}
	}
	bad := jsonRequest("/auth/invitations/inspect", map[string]any{"token": current}, nil)
	bad.Header.Set("Origin", "https://evil.test")
	bad.Header.Set("X-CSRF-Guard", "1")
	w := httptest.NewRecorder()
	h.InspectInvitation(w, bad)
	if w.Code != 403 {
		t.Fatal("cross-origin invite accepted")
	}
	limiter := NewHandler(nil)
	for i := 0; i < 31; i++ {
		w := httptest.NewRecorder()
		limiter.InspectInvitation(w, jsonRequest("/auth/invitations/inspect", map[string]any{"token": "bad"}, nil))
		if i == 30 && w.Code != 429 {
			t.Fatalf("rate limit missing: %d", w.Code)
		}
	}
}
