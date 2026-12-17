package config

import (
	"os"
	"testing"
	"time"
)

func clearConfigEnv(t *testing.T) {
	t.Helper()

	keys := []string{
		"PORT",
		"DATABASE_URL",
		"APP_ENV",
		"JWT_SECRET",
		"BOOKING_REMINDER_INTERVAL",
		"LAUNCH_MODE",
		"TEAM_EMAILS",
		"AWS_REGION",
		"MEDIA_S3_BUCKET",
	}

	for _, key := range keys {
		if err := os.Unsetenv(key); err != nil {
			t.Fatalf(
				"failed to unset %s: %v",
				key,
				err,
			)
		}
	}
}

func TestLoad_Defaults(t *testing.T) {
	clearConfigEnv(t)

	cfg := Load()

	if cfg.Port != "8080" {
		t.Fatalf(
			"expected port 8080, got %q",
			cfg.Port,
		)
	}

	if cfg.AppEnv != "development" {
		t.Fatalf(
			"expected development, got %q",
			cfg.AppEnv,
		)
	}

	if cfg.DatabaseURL != "" {
		t.Fatalf(
			"expected empty database URL, got %q",
			cfg.DatabaseURL,
		)
	}

	if cfg.JWTSecret != "change-me-in-development" {
		t.Fatalf(
			"unexpected JWT secret %q",
			cfg.JWTSecret,
		)
	}
}

func TestLoad_EnvironmentValues(t *testing.T) {
	t.Setenv("PORT", "9090")
	t.Setenv(
		"DATABASE_URL",
		"postgres://localhost/jobira",
	)
	t.Setenv("APP_ENV", "test")
	t.Setenv(
		"JWT_SECRET",
		"super-secret-key",
	)

	cfg := Load()

	if cfg.Port != "9090" {
		t.Fatalf(
			"expected 9090, got %q",
			cfg.Port,
		)
	}

	if cfg.DatabaseURL != "postgres://localhost/jobira" {
		t.Fatalf(
			"unexpected database URL %q",
			cfg.DatabaseURL,
		)
	}

	if cfg.AppEnv != "test" {
		t.Fatalf(
			"expected test, got %q",
			cfg.AppEnv,
		)
	}

	if cfg.JWTSecret != "super-secret-key" {
		t.Fatalf(
			"unexpected JWT secret %q",
			cfg.JWTSecret,
		)
	}
}

func TestLoad_ProductionWithJWTSecret(
	t *testing.T,
) {
	clearConfigEnv(t)

	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", "production-secret-of-32-characters")
	t.Setenv("SMTP_HOST", "smtp.example.com")
	t.Setenv("SMTP_PORT", "587")
	t.Setenv("SMTP_FROM", "noreply@jobira.co.uk")
	t.Setenv("STRIPE_SECRET_KEY", "sk_test_123")
	t.Setenv("STRIPE_WEBHOOK_SECRET", "whsec_test_123")
	t.Setenv("STRIPE_SUCCESS_URL", "https://jobira.co.uk/billing/success")
	t.Setenv("STRIPE_CANCEL_URL", "https://jobira.co.uk/billing/cancel")
	t.Setenv("STRIPE_PORTAL_RETURN_URL", "https://jobira.co.uk/account/billing")

	cfg := Load()

	if cfg.AppEnv != "production" {
		t.Fatalf(
			"expected production, got %q",
			cfg.AppEnv,
		)
	}

	if cfg.JWTSecret != "production-secret-of-32-characters" {
		t.Fatalf(
			"unexpected JWT secret %q",
			cfg.JWTSecret,
		)
	}
}

func TestLoad_ProductionWithoutSMTPHost_Panics(
	t *testing.T,
) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", "production-secret-of-32-characters")
	t.Setenv("SMTP_PORT", "587")
	t.Setenv("SMTP_FROM", "noreply@jobira.co.uk")

	defer func() {
		if recover() == nil {
			t.Fatal(
				"expected panic when SMTP_HOST is missing",
			)
		}
	}()

	Load()
}

func TestLoad_ProductionWithoutSMTPPort_Panics(
	t *testing.T,
) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", "production-secret-of-32-characters")
	t.Setenv("SMTP_HOST", "smtp.example.com")
	t.Setenv("SMTP_FROM", "noreply@jobira.co.uk")

	defer func() {
		if recover() == nil {
			t.Fatal(
				"expected panic when SMTP_PORT is missing",
			)
		}
	}()

	Load()
}

func TestLoad_ProductionWithoutSMTPFrom_Panics(
	t *testing.T,
) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", "production-secret-of-32-characters")
	t.Setenv("SMTP_HOST", "smtp.example.com")
	t.Setenv("SMTP_PORT", "587")

	defer func() {
		if recover() == nil {
			t.Fatal(
				"expected panic when SMTP_FROM is missing",
			)
		}
	}()

	Load()
}

func TestLoad_ProductionWithoutJWTSecretPanics(
	t *testing.T,
) {
	clearConfigEnv(t)

	t.Setenv("APP_ENV", "production")

	defer func() {
		rec := recover()

		if rec == nil {
			t.Fatal(
				"expected production config to panic",
			)
		}

		expected :=
			"JWT_SECRET is required in production"

		if rec != expected {
			t.Fatalf(
				"expected panic %q, got %v",
				expected,
				rec,
			)
		}
	}()

	Load()
}

func TestLoad_ProductionWithoutRequiredStripeConfig_Panics(
	t *testing.T,
) {
	requiredStripe := map[string]string{
		"STRIPE_SECRET_KEY":        "sk_test_123",
		"STRIPE_WEBHOOK_SECRET":    "whsec_test_123",
		"STRIPE_SUCCESS_URL":       "https://jobira.co.uk/billing/success",
		"STRIPE_CANCEL_URL":        "https://jobira.co.uk/billing/cancel",
		"STRIPE_PORTAL_RETURN_URL": "https://jobira.co.uk/account/billing",
	}

	for missing := range requiredStripe {
		t.Run(missing, func(t *testing.T) {
			t.Setenv("APP_ENV", "production")
			t.Setenv("JWT_SECRET", "production-secret-of-32-characters")

			t.Setenv("SMTP_HOST", "smtp.example.com")
			t.Setenv("SMTP_PORT", "587")
			t.Setenv("SMTP_FROM", "noreply@jobira.co.uk")

			for name, value := range requiredStripe {
				if name == missing {
					t.Setenv(name, "")
					continue
				}

				t.Setenv(name, value)
			}

			defer func() {
				if recover() == nil {
					t.Fatalf(
						"expected panic when %s is missing",
						missing,
					)
				}
			}()

			Load()
		})
	}
}

func TestLoad_CustomPortOnly(t *testing.T) {
	clearConfigEnv(t)

	t.Setenv("PORT", "3000")

	cfg := Load()

	if cfg.Port != "3000" {
		t.Fatalf(
			"expected 3000, got %q",
			cfg.Port,
		)
	}

	if cfg.AppEnv != "development" {
		t.Fatalf(
			"expected development, got %q",
			cfg.AppEnv,
		)
	}
}

func TestLoad_DatabaseURL(t *testing.T) {
	clearConfigEnv(t)

	expected :=
		"postgres://fixture_user@database.example.invalid:5433/fixture_db"

	t.Setenv(
		"DATABASE_URL",
		expected,
	)

	cfg := Load()

	if cfg.DatabaseURL != expected {
		t.Fatalf(
			"expected %q, got %q",
			expected,
			cfg.DatabaseURL,
		)
	}
}

func TestLoad_CORSDefaultsInDevelopment(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("CORS_ALLOWED_ORIGINS", "")

	cfg := Load()

	if len(cfg.CORSAllowedOrigins) != len(defaultDevCORSOrigins) {
		t.Fatalf(
			"expected default dev origins, got %v",
			cfg.CORSAllowedOrigins,
		)
	}
}

func TestLoad_CORSFromEnv(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv(
		"CORS_ALLOWED_ORIGINS",
		" https://app.jobira.co.uk , ,https://admin.jobira.co.uk",
	)

	cfg := Load()

	expected := []string{
		"https://app.jobira.co.uk",
		"https://admin.jobira.co.uk",
	}

	if len(cfg.CORSAllowedOrigins) != len(expected) {
		t.Fatalf(
			"expected %v, got %v",
			expected,
			cfg.CORSAllowedOrigins,
		)
	}

	for i, origin := range expected {
		if cfg.CORSAllowedOrigins[i] != origin {
			t.Fatalf(
				"expected %q at %d, got %q",
				origin,
				i,
				cfg.CORSAllowedOrigins[i],
			)
		}
	}
}

func TestLoad_BookingReminderIntervalDisabledByDefault(t *testing.T) {
	clearConfigEnv(t)

	cfg := Load()

	if cfg.BookingReminderInterval != 0 {
		t.Fatalf(
			"expected reminders disabled, got %s",
			cfg.BookingReminderInterval,
		)
	}
}

func TestLoad_BookingReminderIntervalFromEnv(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("BOOKING_REMINDER_INTERVAL", "5m")

	cfg := Load()

	if cfg.BookingReminderInterval != 5*time.Minute {
		t.Fatalf(
			"expected 5m, got %s",
			cfg.BookingReminderInterval,
		)
	}
}

func TestLoad_InvalidBookingReminderInterval_Panics(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("BOOKING_REMINDER_INTERVAL", "soon")

	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()

	Load()
}

func TestLoad_AWSMediaConfiguration(t *testing.T) {
	clearConfigEnv(t)

	t.Setenv("AWS_REGION", "eu-west-2")
	t.Setenv("MEDIA_S3_BUCKET", "jobira-media-test")

	cfg := Load()

	if cfg.AWSRegion != "eu-west-2" {
		t.Fatalf("expected AWS region eu-west-2, got %q", cfg.AWSRegion)
	}

	if cfg.MediaS3Bucket != "jobira-media-test" {
		t.Fatalf("expected media bucket jobira-media-test, got %q", cfg.MediaS3Bucket)
	}
}

func TestLoad_LaunchModeDefaultsToLive(t *testing.T) {
	clearConfigEnv(t)

	cfg := Load()

	if cfg.LaunchMode != LaunchModeLive {
		t.Fatalf("expected live, got %q", cfg.LaunchMode)
	}
}

func TestLoad_WaitlistModeAndTeamEmails(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("LAUNCH_MODE", " Waitlist ")
	t.Setenv("TEAM_EMAILS", "Dev@Jobira.co.uk, ,ops@jobira.co.uk")

	cfg := Load()

	if cfg.LaunchMode != LaunchModeWaitlist {
		t.Fatalf("expected waitlist, got %q", cfg.LaunchMode)
	}

	if len(cfg.TeamEmails) != 2 || cfg.TeamEmails[0] != "dev@jobira.co.uk" || cfg.TeamEmails[1] != "ops@jobira.co.uk" {
		t.Fatalf("unexpected team emails %v", cfg.TeamEmails)
	}
}

func TestLoad_InvalidLaunchMode_Panics(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("LAUNCH_MODE", "soon")

	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()

	Load()
}

// Payments are closed before launch, so production in waitlist mode starts
// without Stripe settings (email is still required for welcome emails).
func TestLoad_ProductionWaitlistModeWithoutStripe(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", "super-secret-of-at-least-32-characters")
	t.Setenv("LAUNCH_MODE", "waitlist")
	t.Setenv("SMTP_HOST", "smtp.example.com")
	t.Setenv("SMTP_PORT", "587")
	t.Setenv("SMTP_FROM", "hello@example.com")

	cfg := Load()

	if cfg.LaunchMode != LaunchModeWaitlist {
		t.Fatalf("expected waitlist, got %q", cfg.LaunchMode)
	}
}

func TestLoad_ProductionLiveModeStillRequiresStripe(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", "super-secret-of-at-least-32-characters")
	t.Setenv("SMTP_HOST", "smtp.example.com")
	t.Setenv("SMTP_PORT", "587")
	t.Setenv("SMTP_FROM", "hello@example.com")

	defer func() {
		if recover() == nil {
			t.Fatal("expected panic without Stripe settings in live mode")
		}
	}()

	Load()
}

func TestLoad_ProductionRejectsUnsafeSettings(t *testing.T) {
	for name, setting := range map[string][2]string{
		"short JWT secret": {"JWT_SECRET", "too-short"},
		"http origin":      {"CORS_ALLOWED_ORIGINS", "http://jobira.co.uk"},
	} {
		t.Run(name, func(t *testing.T) {
			clearConfigEnv(t)
			t.Setenv("APP_ENV", "production")
			t.Setenv("LAUNCH_MODE", "waitlist")
			t.Setenv("JWT_SECRET", "production-secret-of-32-characters")
			t.Setenv("SMTP_HOST", "smtp.example.com")
			t.Setenv("SMTP_PORT", "587")
			t.Setenv("SMTP_FROM", "noreply@jobira.co.uk")
			t.Setenv("CORS_ALLOWED_ORIGINS", "https://jobira.co.uk")
			Load()

			t.Setenv(setting[0], setting[1])
			defer func() {
				if recover() == nil {
					t.Fatal("expected Load to refuse this setting")
				}
			}()
			Load()
		})
	}
}
