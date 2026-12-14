package adminauth

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	core_postgres_pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

type failedLoginRow struct{ err error }

func (r failedLoginRow) Scan(...any) error { return r.err }

type failedLoginPool struct {
	*tokenPool
	lookupError, sessionError error
}

func (p *failedLoginPool) QueryRow(ctx context.Context, sql string, args ...any) core_postgres_pool.Row {
	if p.lookupError != nil {
		return failedLoginRow{p.lookupError}
	}
	return p.tokenPool.QueryRow(ctx, sql, args...)
}

func (p *failedLoginPool) Exec(ctx context.Context, sql string, args ...any) (core_postgres_pool.CommandTag, error) {
	if p.sessionError != nil {
		return nil, p.sessionError
	}
	return p.tokenPool.Exec(ctx, sql, args...)
}

func TestLoginStorageErrorsAreCorrelatedWithoutExposingCredentials(t *testing.T) {
	const password = "private-test-password"
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	for _, phase := range []string{"lookup_user", "issue_session"} {
		t.Run(phase, func(t *testing.T) {
			var output bytes.Buffer
			previous := slog.Default()
			slog.SetDefault(slog.New(slog.NewJSONHandler(&output, nil)))
			t.Cleanup(func() { slog.SetDefault(previous) })
			failure := &pgconn.PgError{Code: "XX001", Message: "private-database-message", Detail: "private-database-detail"}
			p := &failedLoginPool{tokenPool: &tokenPool{org: uuid.New(), role: "owner", hash: string(hash)}}
			if phase == "lookup_user" {
				p.lookupError = failure
			} else {
				p.sessionError = failure
			}
			h, err := NewHandler(p, []byte(strings.Repeat("k", 32)), time.Hour)
			if err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"login":"private-owner-login","password":"`+password+`"}`))
			r.Header.Set("Content-Type", "application/json")
			requestID := uuid.NewString()
			r.Header.Set("X-Request-ID", requestID)
			w := httptest.NewRecorder()
			h.Login(w, r)
			if w.Code != http.StatusServiceUnavailable || strings.TrimSpace(w.Body.String()) != `{"message":"service unavailable"}` || len(w.Result().Cookies()) != 0 {
				t.Fatalf("unexpected failure response: %d %s", w.Code, w.Body.String())
			}
			logged := output.String()
			for _, expected := range []string{phase, requestID, "XX001"} {
				if !strings.Contains(logged, expected) {
					t.Errorf("missing diagnostic field %q", expected)
				}
			}
			for _, secret := range []string{password, "private-owner-login", string(hash), failure.Message, failure.Detail} {
				if strings.Contains(logged, secret) || strings.Contains(w.Body.String(), secret) {
					t.Error("login failure exposed private data")
				}
			}
		})
	}
}
