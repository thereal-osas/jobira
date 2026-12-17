package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"time"

	_ "github.com/lib/pq"
	"github.com/rodrigueghenda/jobira/internal/domain/billing"
	"github.com/rodrigueghenda/jobira/internal/platform/env"
)

// Writes Stripe price IDs to the active subscription plans of one
// environment. Plans are matched by plan_type, tier and billing_interval
// because plan IDs differ between databases.
//
//	STRIPE_PRICE_IDS="household:standard:monthly=price_...,household:premium:annual=price_..." \
//	DATABASE_URL=postgres://... go run ./cmd/stripe-prices
func main() {
	// Settings come from the environment; a .env file fills in anything unset.
	if path, err := env.LoadDotenv(); err != nil {
		log.Fatalf("load .env: %v", err)
	} else if path != "" {
		log.Printf("loaded settings from %s", path)
	}

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}

	prices, err := billing.ParseStripePriceIDs(
		os.Getenv("STRIPE_PRICE_IDS"),
	)
	if err != nil {
		log.Fatalf("STRIPE_PRICE_IDS: %v", err)
	}

	database, err := sql.Open("postgres", databaseURL)
	if err != nil {
		log.Fatalf("open postgres: %v", err)
	}
	defer database.Close()

	ctx, cancel := context.WithTimeout(
		context.Background(),
		30*time.Second,
	)
	defer cancel()

	updated, err := billing.SyncStripePriceIDs(
		ctx,
		database,
		prices,
	)
	if err != nil {
		log.Fatalf("sync stripe price IDs: %v", err)
	}

	fmt.Printf(
		"updated %d plan(s) from %d price ID(s)\n",
		updated,
		len(prices),
	)
}
