//go:build ignore

// Disposable QA clock fixture. Never accepts the application's default DB name.
package main

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	database := os.Getenv("QA_WORKFORCE_DB")
	if os.Getenv("QA_ALLOW_WRITES") != "isolated" || database != os.Getenv("POSTGRES_DB") || !regexp.MustCompile(`^(lms|training)_(?:[a-z0-9]+_)*qa_[a-z0-9_]+$`).MatchString(database) {
		return fmt.Errorf("explicit disposable workforce QA database required")
	}
	org, e := uuid.Parse(os.Getenv("WORKFORCE_QA_ORGANIZATION"))
	if e != nil {
		return fmt.Errorf("invalid QA organization")
	}
	id, e := uuid.Parse(os.Getenv("WORKFORCE_QA_RESOURCE"))
	if e != nil {
		return fmt.Errorf("invalid QA resource")
	}
	port := os.Getenv("POSTGRES_PORT")
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		return fmt.Errorf("explicit QA port is required")
	}
	secret := os.Getenv("POSTGRES_PASSWORD")
	if path := os.Getenv("POSTGRES_PASSWORD_FILE"); path != "" && secret == "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("could not read QA database password")
		}
		secret = strings.TrimRight(string(data), "\r\n")
	}
	dsn := url.URL{Scheme: "postgres", Host: net.JoinHostPort("127.0.0.1", port), Path: "/" + database, User: url.UserPassword(os.Getenv("POSTGRES_USER"), secret), RawQuery: "sslmode=disable"}
	config, e := pgx.ParseConfig(dsn.String())
	if e != nil {
		return fmt.Errorf("invalid QA connection configuration")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	conn, e := pgx.ConnectConfig(ctx, config)
	if e != nil {
		return fmt.Errorf("connect disposable QA database: %w", e)
	}
	defer conn.Close(ctx)
	tx, e := conn.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var db, name string
	e = tx.QueryRow(ctx, `SELECT current_database(),name FROM lmsapp.organizations WHERE id=$1`, org).Scan(&db, &name)
	if e != nil || db != database || !strings.HasPrefix(name, "QA wf-") {
		return fmt.Errorf("resource is outside workforce QA tenant")
	}
	var affected int64
	switch os.Getenv("WORKFORCE_QA_ACTION") {
	case "advance-cycle":
		tag, err := tx.Exec(ctx, `UPDATE lmsapp.workforce_enrollments SET anchor_at=now()-interval '2 days' WHERE organization_id=$1 AND id=$2`, org, id)
		e = err
		affected = tag.RowsAffected()
	case "legacy-attempt":
		tag, err := tx.Exec(ctx, `UPDATE lmsapp.exam_attempts a SET workforce_step_id=NULL
			FROM lmsapp.workforce_enrollment_steps s WHERE a.organization_id=$1 AND a.id=$2 AND a.status='passed'
			AND s.organization_id=a.organization_id AND s.id=a.workforce_step_id AND s.status='completed'`, org, id)
		e = err
		affected = tag.RowsAffected()
	default:
		return fmt.Errorf("unknown QA clock action")
	}
	if e != nil {
		return e
	}
	if affected != 1 {
		return fmt.Errorf("QA clock expected exactly one owned resource")
	}
	return tx.Commit(ctx)
}
