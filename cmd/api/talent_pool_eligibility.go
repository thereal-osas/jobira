package main

import (
	"context"
	"database/sql"
	"log"

	"github.com/rodrigueghenda/jobira/internal/domain/favorites"
)

func startTalentPoolEligibilityWorker(
	ctx context.Context,
	database *sql.DB,
) <-chan struct{} {
	done := make(chan struct{})

	worker := favorites.NewTalentPoolEligibilityWorker(database)

	go func() {
		defer close(done)

		log.Println("talent pool eligibility worker started")

		if err := worker.Run(ctx); err != nil {
			log.Printf(
				"talent pool eligibility worker stopped with error: %v",
				err,
			)
		}

		log.Println("talent pool eligibility worker stopped")
	}()

	return done
}
