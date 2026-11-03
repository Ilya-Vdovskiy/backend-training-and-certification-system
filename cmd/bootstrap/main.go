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
	if len(in.organizationName) < 3 || len(in.organizationName) > 100 || len(in.organizationEmail) > 100 || len(in.venueType) > 50 || len(in.city) < 3 || len(in.city) > 100 || len(in.street) < 3 || len(in.street) > 100 || len(in.houseNumber) < 1 || len(in.houseNumber) > 20 || len(in.adminFirstName) < 1 || len(in.adminFirstName) > 50 || len(in.adminLastName) < 1 || len(in.adminLastName) > 50 || len(in.adminEmail) > 100 || len(in.adminPassword) < 12 || len(in.adminPassword) > 72 {
		return bootstrapInput{}, fmt.Errorf("invalid or missing BOOTSTRAP_* values")
	}
	for _, email := range []string{in.organizationEmail, in.adminEmail} {
		address, err := mail.ParseAddress(email)
		if err != nil || address.Address != email {
			return bootstrapInput{}, fmt.Errorf("invalid bootstrap email")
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
