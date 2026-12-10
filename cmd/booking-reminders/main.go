package main

import (
	"context"
	"log"
	"time"

	"github.com/rodrigueghenda/jobira/internal/config"
	"github.com/rodrigueghenda/jobira/internal/db"
	"github.com/rodrigueghenda/jobira/internal/domain/bookings"
	"github.com/rodrigueghenda/jobira/internal/domain/notifications"
)

func main() {
	cfg := config.Load()

	database, err := db.NewPostgres(cfg)
	if err != nil {
		log.Fatalf(
			"booking reminders: database connection failed: %v",
			err,
		)
	}
	defer database.Close()

	bookingsRepo := bookings.NewSQLRepository(database)

	notificationsRepo := notifications.NewSQLRepository(database)
	notificationsService := notifications.NewService(
		notificationsRepo,
	)

	bookingsService := bookings.NewService(
		bookingsRepo,
		nil, // Email service: not used by reminder processor
		nil, // Reviews service
		nil, // Favourites service
		nil, // Preferred cleaners service
		nil, // Booking timeline service
		notificationsService,
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	now := time.Now().UTC()

	if err := bookingsService.ProcessBookingReminders(
		ctx,
		now,
	); err != nil {
		log.Fatalf(
			"booking reminders failed: %v",
			err,
		)
	}

	log.Println("booking reminders completed successfully")
}
