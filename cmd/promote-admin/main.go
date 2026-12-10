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

	_ "github.com/lib/pq"
	"github.com/rodrigueghenda/jobira/internal/platform/env"
)

// Makes an existing account an admin. Registration never creates admins,
// so this is how the first admin (and every later one) is set up.
//
//	DATABASE_URL=postgres://... go run ./cmd/promote-admin -email you@example.com
//
// The person must sign out and back in afterwards: their token still
// carries the old role.
func main() {
	// Settings come from the environment; a .env file fills in anything unset.
	if path, err := env.LoadDotenv(); err != nil {
		log.Fatalf("load .env: %v", err)
	} else if path != "" {
		log.Printf("loaded settings from %s", path)
	}

	var email string
	var demote bool

	flag.StringVar(&email, "email", "", "email of the account to promote")
	flag.BoolVar(&demote, "demote", false, "turn an admin back into a client instead")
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

	role := "admin"
	if demote {
		role = "client"
	}

	var (
		id       uint
		fullName string
	)

	err = database.QueryRowContext(
		ctx,
		`UPDATE users
		SET role = $1, updated_at = NOW()
		WHERE LOWER(email) = $2
		RETURNING id, full_name`,
		role,
		email,
	).Scan(&id, &fullName)

	if errors.Is(err, sql.ErrNoRows) {
		log.Fatalf("no account with email %s; register it first", email)
	}

	if err != nil {
		log.Fatalf("update role: %v", err)
	}

	fmt.Printf("%s (#%d, %s) is now %s. They need to sign out and back in.\n", fullName, id, email, role)
}
