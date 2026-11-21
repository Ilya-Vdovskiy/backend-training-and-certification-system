//go:build ignore

// Disposable QA clock fixture. Never accepts the application's default DB name.
package main

import (
	"context"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"os"
	"strings"
	"time"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	if os.Getenv("QA_ALLOW_WRITES") != "isolated" || os.Getenv("WORKFORCE_QA_DB") != "training_qa_release_20261120" {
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
	config, e := pgx.ParseConfig("")
	if e != nil {
		return fmt.Errorf("invalid QA connection configuration")
	}
	config.Host = "127.0.0.1"
	config.Database = "training_qa_release_20261120"
	config.User = os.Getenv("POSTGRES_USER")
	config.Password = os.Getenv("POSTGRES_PASSWORD")
	if raw := os.Getenv("POSTGRES_PORT"); raw != "" {
		var port uint16
		_, e = fmt.Sscan(raw, &port)
		if e != nil || port == 0 {
			return fmt.Errorf("invalid QA port")
		}
		config.Port = port
	}
	config.TLSConfig = nil
	config.Fallbacks = nil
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
	if e != nil || db != "training_qa_release_20261120" || !strings.HasPrefix(name, "QA wf-") {
		return fmt.Errorf("resource is outside workforce QA tenant")
	}
	var affected int64
	switch os.Getenv("WORKFORCE_QA_ACTION") {
	case "expire-practice":
		if _, e = tx.Exec(ctx, `SET LOCAL lmsapp.data_purge='true'`); e == nil {
			tag, err := tx.Exec(ctx, `UPDATE lmsapp.practice_assignments SET assigned_at=now()-interval '3 days',submitted_at=now()-interval '2 days' WHERE organization_id=$1 AND id=$2 AND outcome='passed'`, org, id)
			e = err
			affected = tag.RowsAffected()
		}
	case "advance-cycle":
		tag, err := tx.Exec(ctx, `UPDATE lmsapp.workforce_enrollments SET anchor_at=now()-interval '2 days' WHERE organization_id=$1 AND id=$2`, org, id)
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
