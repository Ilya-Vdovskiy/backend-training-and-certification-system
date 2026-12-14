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

type fakeRows struct {
	rows []fakeRow
	next int
}

func (r *fakeRows) Close()     {}
func (r *fakeRows) Err() error { return nil }
func (r *fakeRows) Next() bool {
	r.next++
	return r.next <= len(r.rows)
}
func (r *fakeRows) Scan(dst ...any) error { return r.rows[r.next-1](dst...) }

type storedImport struct {
	id                 uuid.UUID
	first, last, login string
	expires            time.Time
}

type onboardingPool struct {
	mu                                 sync.Mutex
	org, user, invite                  uuid.UUID
	token                              []byte
	expires                            time.Time
	accepted                           bool
	passwordHash                       string
	imported, failAt, begins, capacity int
	subdivision                        uuid.UUID
	invitations                        map[string]storedImport
	loginTaken                         map[string]bool
}
type onboardingTx struct {
	p            *onboardingPool
	delta        int
	accepted     bool
	passwordHash string
	done         bool
	orgLocked    bool
	users        map[uuid.UUID]storedImport
	invitations  map[string]storedImport
	loginTaken   map[string]bool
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
	return &onboardingTx{p: p, users: map[uuid.UUID]storedImport{}, invitations: map[string]storedImport{}, loginTaken: map[string]bool{}}, nil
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
func (tx *onboardingTx) Query(_ context.Context, sql string, args ...any) (pool.Rows, error) {
	switch {
	case strings.HasPrefix(sql, "SELECT d.id,d.name"):
		return &fakeRows{rows: []fakeRow{func(dst ...any) error {
			*dst[0].(*uuid.UUID) = tx.p.subdivision
			*dst[1].(*string) = "Зал"
			return nil
		}}}, nil
	case strings.Contains(sql, "FROM unnest"):
		rows := &fakeRows{}
		for i, hash := range args[2].([][]byte) {
			if item, ok := tx.p.invitations[string(hash)]; ok {
				rows.rows = append(rows.rows, func(dst ...any) error {
					*dst[0].(*int) = i + 1
					*dst[1].(*uuid.UUID) = item.id
					*dst[2].(*string) = item.first
					*dst[3].(*string) = item.last
					*dst[4].(*string) = item.login
					*dst[5].(*time.Time) = item.expires
					*dst[6].(*bool) = true
					return nil
				})
			}
		}
		return rows, nil
	default:
		return nil, fmt.Errorf("unexpected query: %s", sql)
	}
}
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
	case strings.Contains(sql, "role::text=$3"):
		*dst[0].(*bool) = true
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
		id := uuid.New()
		*dst[0].(*uuid.UUID) = id
		tx.users[id] = storedImport{id: id, last: args[2].(string), first: args[3].(string)}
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
	if strings.HasPrefix(sql, "INSERT INTO lmsapp.auth_details") {
		id, login := args[0].(uuid.UUID), args[1].(string)
		if tx.p.loginTaken[login] || tx.loginTaken[login] {
			return fakeTag(0), nil
		}
		tx.loginTaken[login] = true
		item := tx.users[id]
		item.login = login
		tx.users[id] = item
	}
	if strings.HasPrefix(sql, "INSERT INTO lmsapp.user_invitations") {
		item := tx.users[args[0].(uuid.UUID)]
		item.expires = args[3].(time.Time)
		tx.invitations[string(args[2].([]byte))] = item
	}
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
	if len(tx.invitations) > 0 {
		if tx.p.invitations == nil {
			tx.p.invitations = map[string]storedImport{}
		}
		for hash, item := range tx.invitations {
			tx.p.invitations[hash] = item
		}
		if tx.p.loginTaken == nil {
			tx.p.loginTaken = map[string]bool{}
		}
		for login := range tx.loginTaken {
			tx.p.loginTaken[login] = true
		}
	}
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
func csvRows(count int) string {
	return strings.Join(csvHeader, ";") + "\n" + strings.Repeat("Петров;Иван;Специалист;Зал;;;;;;\n", count)
}

func TestCSVImportsHumanReadableRows(t *testing.T) {
	data := "\ufeff" + strings.Join(csvHeader, ";") + "\r\n" +
		"Иванов;Иван;Бариста;Зал;8 (912) 345-67-89;I@EXAMPLE.TEST;@t;79999999999;vk.test;09.12.2026\r\n" +
		"Иванов;Игорь;Бариста;Зал;;;;;;\r\n"
	rows, errs := parseCSV(data)
	if len(errs) != 0 || len(rows) != 2 {
		t.Fatalf("valid spreadsheet rejected: %v", errs)
	}
	v := rows[0].User
	if rows[0].Subdivision != "Зал" || v.Login != "ivanov.i" || rows[1].User.Login != v.Login || v.Email != "i@example.test" || rows[1].User.Email != "" || *v.PhoneNumber != "+79123456789" || *v.HiredAt != "2026-12-09" || *v.Telegram != "@t" || *v.Whatsapp != "79999999999" || *v.VK != "vk.test" {
		t.Fatal("fields were not parsed correctly")
	}
	if rows, errs := parseCSV("Подразделения,Должность,Имя,Фамилия\nЗал,Бариста,Юрий,Щербаков"); len(errs) != 0 || len(rows) != 1 || rows[0].User.Login != "shcherbakov.y" {
		t.Fatalf("comma delimiter or reordered columns rejected: %v", errs)
	}
	if loginBase("李", "雷") != "employee" {
		t.Fatal("login must have a Latin fallback")
	}
}

func TestCSVRejectsInvalidRowsAndPrivilegeColumns(t *testing.T) {
	for _, tc := range []struct{ name, raw string }{
		{"privilege columns", "Фамилия,Имя,Должность,Подразделения,Роль\nПетров,Иван,Бариста,Зал,admin"},
		{"missing required cell", "Фамилия,Имя,Должность,Подразделения\nПетров,Иван,,Зал"},
		{"duplicate email", "Фамилия,Имя,Должность,Подразделения,Почта\nПетров,Иван,Бариста,Зал,a@example.test\nИванов,Иван,Бариста,Зал,A@example.test"},
		{"invalid date", "Фамилия,Имя,Должность,Подразделения,Дата найма\nПетров,Иван,Бариста,Зал,31.02.2026"},
		{"limit", csvRows(501)}, {"header", "email,password\nsecret,secret"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, errs := parseCSV(tc.raw); len(errs) == 0 {
				t.Fatal("invalid CSV accepted")
			}
		})
	}
}

func TestImportDryRunAtomicFailureAndRetry(t *testing.T) {
	p := coreauth.Principal{UserID: uuid.New(), OrganizationID: uuid.New(), Role: "owner"}
	db := &onboardingPool{org: p.OrganizationID, subdivision: uuid.New(), capacity: 1000, loginTaken: map[string]bool{"petrov.i": true}}
	h := NewHandler(db)
	raw := csvRows(2)
	w := httptest.NewRecorder()
	h.Import(w, jsonRequest("/admin/onboarding/import", map[string]any{"csv": raw, "dry_run": true}, &p))
	if w.Code != 200 || db.imported != 0 {
		t.Fatalf("dry run wrote data: %d %s", w.Code, w.Body.String())
	}
	var preview importReport
	if json.Unmarshal(w.Body.Bytes(), &preview) != nil || !preview.Valid || preview.Confirmation == "" {
		t.Fatal("missing validated preview")
	}
	request := func(csv string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.Import(w, jsonRequest("/admin/onboarding/import", map[string]any{"csv": csv, "confirmation": preview.Confirmation}, &p))
		return w
	}
	if w := request(raw + "\n"); w.Code != 409 {
		t.Fatal("changed CSV confirmed")
	}
	db.failAt = 2
	if w := request(raw); w.Code != 409 || db.imported != 0 || len(db.invitations) != 0 {
		t.Fatalf("failed import partially committed: %d", w.Code)
	}
	db.failAt = 0
	w = request(raw)
	var report importReport
	if w.Code != 201 || db.imported != 2 || json.Unmarshal(w.Body.Bytes(), &report) != nil || len(report.Invitations) != 2 {
		t.Fatalf("valid import failed: %d", w.Code)
	}
	if report.Invitations[0].Login != "petrov.i2" || report.Invitations[1].Login != "petrov.i3" || report.Invitations[0].AcceptPath == report.Invitations[1].AcceptPath {
		t.Fatal("colliding names must get different logins and invitations")
	}
	if strings.Contains(w.Body.String(), "password") || !strings.HasPrefix(report.Invitations[0].AcceptPath, "/invite#token=") {
		t.Fatal("response must contain invitation links without passwords")
	}
	if replay := request(raw); replay.Code != 201 || db.imported != 2 || replay.Body.String() != w.Body.String() {
		t.Fatal("retry did not return the same invitation report")
	}
}

func TestImportQuotaAndRowValidationPreventWrites(t *testing.T) {
	p := coreauth.Principal{UserID: uuid.New(), OrganizationID: uuid.New(), Role: "owner"}
	db := &onboardingPool{org: p.OrganizationID, subdivision: uuid.New(), capacity: 1}
	h := NewHandler(db)
	w := httptest.NewRecorder()
	h.Import(w, jsonRequest("/admin/onboarding/import", map[string]any{"csv": csvRows(2), "dry_run": true}, &p))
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
