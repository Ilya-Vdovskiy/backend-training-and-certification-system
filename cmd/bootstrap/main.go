package main

import (
	"context"
	"fmt"
	"net/mail"
	"os"
	"os/signal"
	"strings"
	"syscall"

	core_pgx_pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool/pgx"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type bootstrapInput struct {
	organizationName  string
	organizationEmail string
	venueType         string
	city              string
	street            string
	houseNumber       string
	adminEmail        string
	adminPassword     string
	adminFirstName    string
	adminLastName     string
}

func envInput() (bootstrapInput, error) {
	in := bootstrapInput{
		organizationName:  strings.TrimSpace(os.Getenv("BOOTSTRAP_ORGANIZATION_NAME")),
		organizationEmail: strings.ToLower(strings.TrimSpace(os.Getenv("BOOTSTRAP_ORGANIZATION_EMAIL"))),
		venueType:         strings.TrimSpace(os.Getenv("BOOTSTRAP_VENUE_TYPE")),
		city:              strings.TrimSpace(os.Getenv("BOOTSTRAP_CITY")),
		street:            strings.TrimSpace(os.Getenv("BOOTSTRAP_STREET")),
		houseNumber:       strings.TrimSpace(os.Getenv("BOOTSTRAP_HOUSE_NUMBER")),
		adminEmail:        strings.ToLower(strings.TrimSpace(os.Getenv("BOOTSTRAP_ADMIN_EMAIL"))),
		adminPassword:     os.Getenv("BOOTSTRAP_ADMIN_PASSWORD"),
		adminFirstName:    strings.TrimSpace(os.Getenv("BOOTSTRAP_ADMIN_FIRST_NAME")),
		adminLastName:     strings.TrimSpace(os.Getenv("BOOTSTRAP_ADMIN_LAST_NAME")),
	}
	if in.venueType == "" {
		in.venueType = "other"
	}
	for _, field := range []struct {
		name  string
		value string
		min   int
		max   int
	}{
		{"BOOTSTRAP_ORGANIZATION_NAME", in.organizationName, 3, 100},
		{"BOOTSTRAP_ORGANIZATION_EMAIL", in.organizationEmail, 1, 100},
		{"BOOTSTRAP_VENUE_TYPE", in.venueType, 1, 50},
		{"BOOTSTRAP_CITY", in.city, 3, 100},
		{"BOOTSTRAP_STREET", in.street, 3, 100},
		{"BOOTSTRAP_HOUSE_NUMBER", in.houseNumber, 1, 20},
		{"BOOTSTRAP_ADMIN_EMAIL", in.adminEmail, 1, 100},
		{"BOOTSTRAP_ADMIN_PASSWORD", in.adminPassword, 12, 72},
		{"BOOTSTRAP_ADMIN_FIRST_NAME", in.adminFirstName, 1, 50},
		{"BOOTSTRAP_ADMIN_LAST_NAME", in.adminLastName, 1, 50},
	} {
		if size := len(field.value); size < field.min || size > field.max {
			return bootstrapInput{}, fmt.Errorf("%s must contain %d to %d bytes", field.name, field.min, field.max)
		}
	}
	for _, field := range []struct{ name, value string }{
		{"BOOTSTRAP_ORGANIZATION_EMAIL", in.organizationEmail},
		{"BOOTSTRAP_ADMIN_EMAIL", in.adminEmail},
	} {
		address, err := mail.ParseAddress(field.value)
		if err != nil || address.Address != field.value {
			return bootstrapInput{}, fmt.Errorf("%s must be a valid email address", field.name)
		}
	}
	return in, nil
}

func run(ctx context.Context) error {
	in, err := envInput()
	if err != nil {
		return err
	}
	config, err := core_pgx_pool.NewConfig()
	if err != nil {
		return fmt.Errorf("database config: %w", err)
	}
	pool, err := core_pgx_pool.NewPool(ctx, config)
	if err != nil {
		return fmt.Errorf("database connection: %w", err)
	}
	defer pool.Close()
	tx, err := pool.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin bootstrap transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(1782638124)`); err != nil {
		return err
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lmsapp.users WHERE role='super_admin')`).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return fmt.Errorf("bootstrap has already been completed")
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(in.adminPassword), 12)
	if err != nil {
		return fmt.Errorf("hash bootstrap password: %w", err)
	}
	var organizationID, subdivisionID, userID uuid.UUID
	if err := tx.QueryRow(ctx, `INSERT INTO lmsapp.organizations(name,email,city,street,house_number,venue_type) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`, in.organizationName, in.organizationEmail, in.city, in.street, in.houseNumber, in.venueType).Scan(&organizationID); err != nil {
		return fmt.Errorf("create organization: %w", err)
	}
	if err := tx.QueryRow(ctx, `INSERT INTO lmsapp.subdivisions(organization_id,name) VALUES($1,'Main') RETURNING id`, organizationID).Scan(&subdivisionID); err != nil {
		return fmt.Errorf("create subdivision: %w", err)
	}
	if err := tx.QueryRow(ctx, `INSERT INTO lmsapp.users(organization_id,subdivision_id,last_name,first_name,role,status,position,email) VALUES($1,$2,$3,$4,'super_admin','active','Administrator',$5) RETURNING id`, organizationID, subdivisionID, in.adminLastName, in.adminFirstName, in.adminEmail).Scan(&userID); err != nil {
		return fmt.Errorf("create admin: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO lmsapp.auth_details(user_id,login,password_hash) VALUES($1,$2,$3)`, userID, in.adminEmail, string(passwordHash)); err != nil {
		return fmt.Errorf("create credentials: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit bootstrap: %w", err)
	}
	fmt.Printf("Bootstrap complete. Organization: %s, administrator: %s\n", organizationID, userID)
	return nil
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
