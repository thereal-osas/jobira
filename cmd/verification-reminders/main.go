package main

import (
	"context"
	"log"
	"time"

	"github.com/rodrigueghenda/jobira/internal/config"
	"github.com/rodrigueghenda/jobira/internal/db"
	"github.com/rodrigueghenda/jobira/internal/domain/notifications"
	"github.com/rodrigueghenda/jobira/internal/domain/verifications"
)

func main() {
	cfg := config.Load()

	database, err := db.NewPostgres(cfg)
	if err != nil {
		log.Fatalf("verification reminders: database connection failed: %v", err)
	}
	defer database.Close()

	verificationsRepo := verifications.NewSQLRepository(database)
	notificationsRepo := notifications.NewSQLRepository(database)
	notificationsService := notifications.NewService(notificationsRepo)

	reminderService := verifications.NewRightToWorkReminderService(
		verificationsRepo,
		notificationsService,
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	sent, err := reminderService.Run(ctx, time.Now().UTC())
	if err != nil {
		log.Fatalf("verification reminders failed: %v", err)
	}

	log.Printf(
		"verification reminders completed: %d notifications created",
		sent,
	)
}
