// seed-learning adds a deterministic learning fixture to the existing local
// demo organizations. It never creates users or changes existing rows.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	core_pgx_pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool/pgx"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func assertDemoAccounts(ctx context.Context, tx pgx.Tx, orgs []orgFixture) error {
	for _, o := range orgs {
		var found bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lmsapp.organizations WHERE id=$1)`, o.ID).Scan(&found); err != nil {
			return err
		}
		if !found {
			return fmt.Errorf("demo organization %s is missing; run make seed-demo first", o.Slug)
		}
		for _, id := range o.SubdivisionIDs {
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lmsapp.subdivisions WHERE id=$1 AND organization_id=$2)`, id, o.ID).Scan(&found); err != nil {
				return err
			}
			if !found {
				return fmt.Errorf("demo subdivision %s is missing or moved", id)
			}
		}
		for _, id := range o.UserIDs {
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lmsapp.users WHERE id=$1 AND organization_id=$2 AND role='employee')`, id, o.ID).Scan(&found); err != nil {
				return err
			}
			if !found {
				return fmt.Errorf("demo employee %s is missing, moved or changed role", id)
			}
		}
	}
	return nil
}

type tableIDs struct {
	name, sql string
	ids       []uuid.UUID
}

func fixtureTables(orgs []orgFixture) []tableIDs {
	tables := []tableIDs{
		{name: "courses", sql: `SELECT count(*) FROM lmsapp.courses WHERE id=ANY($1::uuid[])`},
		{name: "modules", sql: `SELECT count(*) FROM lmsapp.course_modules WHERE id=ANY($1::uuid[])`},
		{name: "blocks", sql: `SELECT count(*) FROM lmsapp.lesson_blocks WHERE id=ANY($1::uuid[])`},
		{name: "exams", sql: `SELECT count(*) FROM lmsapp.exams WHERE id=ANY($1::uuid[])`},
		{name: "questions", sql: `SELECT count(*) FROM lmsapp.questions WHERE id=ANY($1::uuid[])`},
		{name: "options", sql: `SELECT count(*) FROM lmsapp.question_options WHERE id=ANY($1::uuid[])`},
		{name: "collections", sql: `SELECT count(*) FROM lmsapp.layouts WHERE id=ANY($1::uuid[])`},
		{name: "items", sql: `SELECT count(*) FROM lmsapp.dishes WHERE id=ANY($1::uuid[])`},
		{name: "assignments", sql: `SELECT count(*) FROM lmsapp.course_assignments WHERE id=ANY($1::uuid[])`},
		{name: "course_subdivisions", sql: `SELECT count(*) FROM lmsapp.course_subdivisions WHERE course_id=ANY($1::uuid[])`},
		{name: "exam_subdivisions", sql: `SELECT count(*) FROM lmsapp.exam_subdivisions WHERE exam_id=ANY($1::uuid[])`},
		{name: "layout_subdivisions", sql: `SELECT count(*) FROM lmsapp.layout_subdivisions WHERE layout_id=ANY($1::uuid[])`},
	}
	for _, o := range orgs {
		for _, c := range o.Courses {
			tables[0].ids = append(tables[0].ids, c.ID)
			tables[9].ids = append(tables[9].ids, c.ID)
			for _, m := range c.Modules {
				tables[1].ids = append(tables[1].ids, m.ID)
				for _, b := range m.Blocks {
					tables[2].ids = append(tables[2].ids, b.ID)
				}
			}
		}
		for _, e := range o.Exams {
			tables[3].ids = append(tables[3].ids, e.ID)
			tables[10].ids = append(tables[10].ids, e.ID)
			for _, q := range e.Questions {
				tables[4].ids = append(tables[4].ids, q.ID)
				for _, opt := range q.Options {
					tables[5].ids = append(tables[5].ids, opt.ID)
				}
			}
		}
		for _, c := range o.Collections {
			tables[6].ids = append(tables[6].ids, c.ID)
			tables[11].ids = append(tables[11].ids, c.ID)
			for _, item := range c.Items {
				tables[7].ids = append(tables[7].ids, item.ID)
			}
		}
		for _, a := range o.Assignments {
			tables[8].ids = append(tables[8].ids, a.ID)
		}
	}
	return tables
}

// Returns true only when every expected row is already present. A partial
// fixture is rejected before any write; user edits to complete rows survive.
func checkExisting(ctx context.Context, tx pgx.Tx, orgs []orgFixture) (bool, error) {
	counts := buildManifest(orgs).Counts
	var present int
	tables := fixtureTables(orgs)
	for _, t := range tables {
		var n int
		if err := tx.QueryRow(ctx, t.sql, t.ids).Scan(&n); err != nil {
			return false, fmt.Errorf("check %s: %w", t.name, err)
		}
		if n != 0 && n != counts[t.name] {
			return false, fmt.Errorf("partial demo learning dataset in %s (%d/%d); refusing to overwrite", t.name, n, counts[t.name])
		}
		if n > 0 {
			present++
		}
	}
	if present > 0 && present != len(tables) {
		return false, errors.New("partial demo learning dataset; refusing to overwrite")
	}
	if present == 0 {
		return false, nil
	}
	// A link count alone cannot detect a removed expected scope replaced by a
	// different one. Verify every deterministic pair before treating the seed
	// as complete, while preserving any edits to resource content.
	for _, o := range orgs {
		for _, c := range o.Courses {
			for _, id := range c.SubdivisionIDs {
				if err := assertLink(ctx, tx, `SELECT EXISTS(SELECT 1 FROM lmsapp.course_subdivisions WHERE organization_id=$1 AND course_id=$2 AND subdivision_id=$3)`, o.ID, c.ID, id); err != nil {
					return false, err
				}
			}
		}
		for _, e := range o.Exams {
			for _, id := range e.SubdivisionIDs {
				if err := assertLink(ctx, tx, `SELECT EXISTS(SELECT 1 FROM lmsapp.exam_subdivisions WHERE organization_id=$1 AND exam_id=$2 AND subdivision_id=$3)`, o.ID, e.ID, id); err != nil {
					return false, err
				}
			}
		}
		for _, c := range o.Collections {
			for _, id := range c.SubdivisionIDs {
				if err := assertLink(ctx, tx, `SELECT EXISTS(SELECT 1 FROM lmsapp.layout_subdivisions WHERE organization_id=$1 AND layout_id=$2 AND subdivision_id=$3)`, o.ID, c.ID, id); err != nil {
					return false, err
				}
			}
		}
	}
	return true, nil
}

func assertLink(ctx context.Context, tx pgx.Tx, query string, orgID, resourceID, subdivisionID uuid.UUID) error {
	var found bool
	if err := tx.QueryRow(ctx, query, orgID, resourceID, subdivisionID).Scan(&found); err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("partial demo learning dataset: missing scope %s/%s; refusing to overwrite", resourceID, subdivisionID)
	}
	return nil
}

func insertFixture(ctx context.Context, tx pgx.Tx, orgs []orgFixture, now time.Time) error {
	for _, o := range orgs {
		for _, c := range o.Courses {
			var archivedAt *time.Time
			if c.Status == "archived" {
				archivedAt = ptr(now)
			}
			if _, err := tx.Exec(ctx, `INSERT INTO lmsapp.courses(id,organization_id,title,description,category,status,duration,archived_at,published_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,CASE WHEN $6::lmsapp.course_status='published' THEN $9::timestamptz END)`, c.ID, o.ID, c.Title, c.Description, c.Category, c.Status, c.Duration, archivedAt, now); err != nil {
				return fmt.Errorf("insert course %s: %w", c.Key, err)
			}
			for _, id := range c.SubdivisionIDs {
				if _, err := tx.Exec(ctx, `INSERT INTO lmsapp.course_subdivisions(organization_id,course_id,subdivision_id) VALUES($1,$2,$3)`, o.ID, c.ID, id); err != nil {
					return err
				}
			}
			for _, m := range c.Modules {
				if _, err := tx.Exec(ctx, `INSERT INTO lmsapp.course_modules(id,organization_id,course_id,title,description,position) VALUES($1,$2,$3,$4,$5,$6)`, m.ID, o.ID, c.ID, m.Title, m.Description, m.Position); err != nil {
					return fmt.Errorf("insert module %s: %w", m.Key, err)
				}
				for _, b := range m.Blocks {
					if _, err := tx.Exec(ctx, `INSERT INTO lmsapp.lesson_blocks(id,organization_id,course_module_id,block_type,position,content) VALUES($1,$2,$3,$4,$5,$6::jsonb)`, b.ID, o.ID, m.ID, b.Type, b.Position, string(b.Content)); err != nil {
						return fmt.Errorf("insert block %s: %w", b.Key, err)
					}
				}
			}
		}
		for _, e := range o.Exams {
			if _, err := tx.Exec(ctx, `INSERT INTO lmsapp.exams(id,organization_id,course_id,title,description,passing_score_percent,max_attempts,time_limit_minutes,is_active,shuffle_questions,shuffle_options) VALUES($1,$2,$3,$4,$5,$6,$7,$8,true,$9,$10)`, e.ID, o.ID, e.CourseID, e.Title, e.Description, e.Passing, e.MaxAttempts, e.TimeLimit, e.ShuffleQuestions, e.ShuffleOptions); err != nil {
				return fmt.Errorf("insert exam %s: %w", e.Key, err)
			}
			for _, id := range e.SubdivisionIDs {
				if _, err := tx.Exec(ctx, `INSERT INTO lmsapp.exam_subdivisions(organization_id,exam_id,subdivision_id) VALUES($1,$2,$3)`, o.ID, e.ID, id); err != nil {
					return err
				}
			}
			for _, q := range e.Questions {
				if _, err := tx.Exec(ctx, `INSERT INTO lmsapp.questions(id,organization_id,exam_id,type,question_text,explanation,position,points) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, q.ID, o.ID, e.ID, q.Type, q.Text, q.Explanation, q.Position, q.Points); err != nil {
					return fmt.Errorf("insert question %s: %w", q.Key, err)
				}
				for _, opt := range q.Options {
					if _, err := tx.Exec(ctx, `INSERT INTO lmsapp.question_options(id,organization_id,question_id,option_text,position,is_correct) VALUES($1,$2,$3,$4,$5,$6)`, opt.ID, o.ID, q.ID, opt.Text, opt.Position, opt.Correct); err != nil {
						return fmt.Errorf("insert option %s: %w", opt.Key, err)
					}
				}
			}
		}
		for _, c := range o.Collections {
			if _, err := tx.Exec(ctx, `INSERT INTO lmsapp.layouts(id,organization_id,title,subtitle,is_active) VALUES($1,$2,$3,$4,true)`, c.ID, o.ID, c.Title, c.Subtitle); err != nil {
				return fmt.Errorf("insert collection %s: %w", c.Key, err)
			}
			for _, id := range c.SubdivisionIDs {
				if _, err := tx.Exec(ctx, `INSERT INTO lmsapp.layout_subdivisions(organization_id,layout_id,subdivision_id) VALUES($1,$2,$3)`, o.ID, c.ID, id); err != nil {
					return err
				}
			}
			for _, item := range c.Items {
				if _, err := tx.Exec(ctx, `INSERT INTO lmsapp.dishes(id,organization_id,layout_id,name,description,cooking_method,components,position,item_type) VALUES($1,$2,$3,$4,$5,$6,$7::jsonb,$8,$9)`, item.ID, o.ID, c.ID, item.Name, item.Description, item.Instructions, string(item.Content), item.Position, item.Type); err != nil {
					return fmt.Errorf("insert item %s: %w", item.Key, err)
				}
			}
		}
		for _, a := range o.Assignments {
			assignedAt := now.AddDate(0, 0, -7)
			if _, err := tx.Exec(ctx, `INSERT INTO lmsapp.course_assignments(id,organization_id,course_id,exam_id,subdivision_id,user_id,status,assigned_at,due_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, a.ID, o.ID, a.CourseID, a.ExamID, a.SubdivisionID, a.UserID, a.Status, assignedAt, now.AddDate(0, 0, a.DueDays)); err != nil {
				return fmt.Errorf("insert assignment %s: %w", a.Key, err)
			}
		}
	}
	return nil
}

func run(ctx context.Context, orgs []orgFixture) error {
	config, err := core_pgx_pool.NewConfig()
	if err != nil {
		return err
	}
	if ip := net.ParseIP(config.Host); config.Host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return errors.New("demo seeding requires a local database host")
	}
	pool, err := core_pgx_pool.NewPool(ctx, config)
	if err != nil {
		return err
	}
	defer pool.Close()
	tx, err := pool.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		rollbackCtx, cancel := context.WithTimeout(context.Background(), config.Timeout)
		defer cancel()
		_ = tx.Rollback(rollbackCtx)
	}()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(1782638125)`); err != nil {
		return err
	}
	if err := assertDemoAccounts(ctx, tx, orgs); err != nil {
		return err
	}
	exists, err := checkExisting(ctx, tx, orgs)
	if err != nil {
		return err
	}
	if exists {
		fmt.Println("Demo learning fixture already exists. Existing data is unchanged.")
		return nil
	}
	if err := insertFixture(ctx, tx, orgs, time.Now().UTC()); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit demo learning fixture: %w", err)
	}
	fmt.Println("Demo learning fixture created. Existing accounts and passwords are unchanged.")
	return nil
}

func main() {
	manifestOnly := flag.Bool("manifest", false, "print deterministic fixture manifest without database access")
	flag.Parse()
	orgs := buildFixture()
	if *manifestOnly {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(buildManifest(orgs)); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	ctx, timeout := context.WithTimeout(ctx, 5*time.Minute)
	defer timeout()
	if err := run(ctx, orgs); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
