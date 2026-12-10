package main

import (
	"context"
	"database/sql"
	"log"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/jobalerts"
	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
	"github.com/rodrigueghenda/jobira/internal/domain/notifications"
)

func startJobRadarWorker(ctx context.Context, database *sql.DB) <-chan struct{} {
	done := make(chan struct{})

	jobRepository := jobs.NewSQLRepository(database)
	alertRepository := jobalerts.NewSQLRepository(database)
	notificationRepository := notifications.NewSQLRepository(database)

	notificationService := notifications.NewService(notificationRepository)

	dispatcher := jobalerts.NewJobAlertDispatcher(
		jobRepository,
		alertRepository,
		notificationService,
	)

	worker := jobalerts.NewJobAlertOutboxWorker(
		alertRepository,
		dispatcher,
		60*time.Second,
	)

	scheduler := jobalerts.NewJobAlertScheduler(
		worker,
		5*time.Second,
	)

	go func() {
		defer close(done)

		log.Println("job radar worker started")

		if err := scheduler.Run(ctx); err != nil {
			log.Printf(
				"job radar scheduler stopped with error: %v",
				err,
			)
		}

		log.Println("job radar worker stopped")
	}()

	return done
}
