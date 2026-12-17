package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/lib/pq"
	"github.com/rodrigueghenda/jobira/internal/platform/env"
	"github.com/rodrigueghenda/jobira/internal/security/password"
)

// Sets up Jobira admins. Registration never creates admins.
//
// Create a new admin account (the usual way; the password is read from the
// ADMIN_PASSWORD environment variable so it never appears in shell history):
//
//	ADMIN_PASSWORD='...' go run ./cmd/promote-admin -create -email you@example.com -name "Your Name"
//
// Check or promote an existing account:
//
//	go run ./cmd/promote-admin -email you@example.com
//
// The database only lets an account's role change when it is also given an
// account family (migrations 000048-000049), and admins have none. So an
// existing non-admin account can't be promoted: create a separate admin
// account with -create instead. Promoted people must sign out and in again.
func main() {
	// Settings come from the environment; a .env file fills in anything unset.
	if path, err := env.LoadDotenv(); err != nil {
		log.Fatalf("load .env: %v", err)
	} else if path != "" {
		log.Printf("loaded settings from %s", path)
	}

	var (
		email    string
		fullName string
		create   bool
	)

	flag.StringVar(&email, "email", "", "email of the admin account")
	flag.StringVar(&fullName, "name", "", "full name, with -create")
	flag.BoolVar(&create, "create", false, "create a new admin account (password from ADMIN_PASSWORD)")
	flag.Parse()

	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		log.Fatal("-email is required")
	}

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}

	database, err := sql.Open("postgres", databaseURL)
	if err != nil {
		log.Fatalf("open postgres: %v", err)
	}
	defer database.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if create {
		createAdmin(ctx, database, email, strings.TrimSpace(fullName), os.Getenv("ADMIN_PASSWORD"))
		return
	}

	promoteExisting(ctx, database, email)
}

func createAdmin(ctx context.Context, database *sql.DB, email, fullName, rawPassword string) {
	if fullName == "" {
		log.Fatal("-name is required with -create")
	}

	if len(rawPassword) < 12 || len(rawPassword) > 72 {
		log.Fatal("set ADMIN_PASSWORD to the new admin's password (12 to 72 characters)")
	}

	hash, err := password.Hash(rawPassword)
	if err != nil {
		log.Fatalf("hash password: %v", err)
	}

	var (
		id         uint
		publicCode string
	)

	err = database.QueryRowContext(
		ctx,
		`INSERT INTO users (full_name, email, password_hash, role, created_at, updated_at)
		VALUES ($1, $2, $3, 'admin', NOW(), NOW())
		RETURNING id, public_code`,
		fullName,
		email,
		hash,
	).Scan(&id, &publicCode)

	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23505" {
		log.Fatalf("an account with email %s already exists; run without -create to check it, or use another email", email)
	}

	if err != nil {
		log.Fatalf("create admin: %v", err)
	}

	fmt.Printf("Created admin %s (#%d, %s, %s). They can sign in now.\n", fullName, id, email, publicCode)
}

func promoteExisting(ctx context.Context, database *sql.DB, email string) {
	var (
		id       uint
		fullName string
		role     string
	)

	err := database.QueryRowContext(
		ctx,
		`SELECT id, full_name, role FROM users WHERE LOWER(email) = $1`,
		email,
	).Scan(&id, &fullName, &role)

	if errors.Is(err, sql.ErrNoRows) {
		log.Fatalf("no account with email %s; create one with -create -name \"...\" and ADMIN_PASSWORD", email)
	}

	if err != nil {
		log.Fatalf("look up account: %v", err)
	}

	if role == "admin" {
		fmt.Printf("%s (#%d, %s) is already an admin.\n", fullName, id, email)
		return
	}

	_, err = database.ExecContext(
		ctx,
		`UPDATE users SET role = 'admin', updated_at = NOW() WHERE id = $1`,
		id,
	)

	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23514" {
		log.Fatalf("%s is a %s account and the database doesn't allow changing its role. Create a separate admin account with -create instead.", email, role)
	}

	if err != nil {
		log.Fatalf("update role: %v", err)
	}

	fmt.Printf("%s (#%d, %s) is now an admin. They need to sign out and back in.\n", fullName, id, email)
}
