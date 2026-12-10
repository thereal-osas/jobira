package main

import (
	"context"
	"database/sql"
	"log"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/recruitment"
	"github.com/rodrigueghenda/jobira/internal/domain/reputation"
)

func startRecruitmentXPWorker(ctx context.Context, database *sql.DB) <-chan struct{} {
	done := make(chan struct{})

	recruitmentRepository := recruitment.NewSQLRepository(database)
	reputationRepository := reputation.NewSQLRepository(database)

	xpService := reputation.NewXPService(
		reputationRepository,
	)

	reconciler := recruitment.NewHiringXPMilestoneService(
		recruitmentRepository,
		xpService,
	)

	worker := recruitment.NewXPOutboxWorker(
		recruitmentRepository,
		reconciler,
		60*time.Second,
	)

	scheduler := recruitment.NewXPOutboxScheduler(
		worker,
		5*time.Second,
	)

	go func() {
		defer close(done)

		log.Println("recruitment XP worker started")

		if err := scheduler.Run(ctx); err != nil {
			log.Printf(
				"recruitment XP scheduler stopped with error: %v",
				err,
			)
		}

		log.Println("recruitment XP worker stopped")
	}()

	return done
}
