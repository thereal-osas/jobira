package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port        string
	DatabaseURL string
	AppEnv      string
	JWTSecret   string

	SMTPHost     string
	SMTPPort     string
	SMTPUsername string
	SMTPPassword string
	SMTPFrom     string

	StripeSecretKey       string
	StripeWebhookSecret   string
	StripeSuccessURL      string
	StripeCancelURL       string
	StripePortalReturnURL string

	AWSRegion     string
	MediaS3Bucket string
	KYCS3Bucket   string
	CORSAllowedOrigins []string

	// FrontendURL is the public web app origin, used to build links in
	// emails (e.g. waitlist share links). Optional.
	FrontendURL string

	// TrustedProxies are the IPs or CIDRs of load balancers whose
	// X-Forwarded-For header is believed when rate limiting.
	TrustedProxies []string

	// ClientIPHeader is read instead of X-Forwarded-For when the trusted proxy
	// puts the visitor's address in its own header (Railway: X-Real-IP).
	ClientIPHeader string

	// Requests per minute per client, and separately for the Stripe webhook.
	RateLimitPerMinute        int
	WebhookRateLimitPerMinute int

	// AuthRateLimitPerMinute covers sign-in, sign-up, joining the waitlist and
	// starting a file upload.
	AuthRateLimitPerMinute int

	// TranslateDailyCharacters caps paid chat translation per day.
	TranslateDailyCharacters int

	// BookingReminderInterval is how often the booking reminder
	// processor runs. Zero disables it.
	BookingReminderInterval time.Duration

	// LaunchMode is "live" (everything open) or "waitlist" (pre-launch: only
	// the waitlist, sign-in and admin are reachable, plus full access for
	// admins and TeamEmails). Defaults to live.
	LaunchMode string

	// TeamEmails can sign up and use the whole platform while LaunchMode
	// is "waitlist". Lower-cased.
	TeamEmails []string
}

const minJWTSecretLength = 32

// Launch modes for LAUNCH_MODE.
const (
	LaunchModeLive     = "live"
	LaunchModeWaitlist = "waitlist"
)

var defaultDevCORSOrigins = []string{
	"http://localhost:5173",
	"http://127.0.0.1:5173",
}

func Load() Config {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	appEnv := strings.ToLower(
		strings.TrimSpace(
			os.Getenv("APP_ENV"),
		),
	)
	if appEnv == "" {
		appEnv = "development"
	}

	dbURL := strings.TrimSpace(
		os.Getenv("DATABASE_URL"),
	)

	jwtSecret := strings.TrimSpace(
		os.Getenv("JWT_SECRET"),
	)

	if jwtSecret == "" {
		if appEnv == "production" {
			panic(
				"JWT_SECRET is required in production",
			)
		}

		jwtSecret = "change-me-in-development"
	}

	smtpHost := strings.TrimSpace(
		os.Getenv("SMTP_HOST"),
	)
	smtpPort := strings.TrimSpace(
		os.Getenv("SMTP_PORT"),
	)
	smtpUsername := strings.TrimSpace(
		os.Getenv("SMTP_USERNAME"),
	)
	smtpPassword := strings.TrimSpace(
		os.Getenv("SMTP_PASSWORD"),
	)
	smtpFrom := strings.TrimSpace(
		os.Getenv("SMTP_FROM"),
	)

	stripeSecretKey := strings.TrimSpace(
		os.Getenv("STRIPE_SECRET_KEY"),
	)

	stripeWebhookSecret := strings.TrimSpace(
		os.Getenv("STRIPE_WEBHOOK_SECRET"),
	)

	stripeSuccessURL := strings.TrimSpace(
		os.Getenv("STRIPE_SUCCESS_URL"),
	)

	stripeCancelURL := strings.TrimSpace(
		os.Getenv("STRIPE_CANCEL_URL"),
	)

	stripePortalReturnURL := strings.TrimSpace(
		os.Getenv("STRIPE_PORTAL_RETURN_URL"),
	)

	frontendURL := strings.TrimRight(
		strings.TrimSpace(os.Getenv("FRONTEND_URL")),
		"/",
	)

	corsAllowedOrigins := splitCSV(
		os.Getenv("CORS_ALLOWED_ORIGINS"),
	)
	if len(corsAllowedOrigins) == 0 &&
		appEnv != "production" {
		corsAllowedOrigins = defaultDevCORSOrigins
	}

	trustedProxies := splitCSV(
		os.Getenv("TRUSTED_PROXIES"),
	)

	clientIPHeader := strings.TrimSpace(os.Getenv("CLIENT_IP_HEADER"))

	rateLimitPerMinute := parsePositiveInt("RATE_LIMIT_PER_MINUTE", 100)
	webhookRateLimitPerMinute := parsePositiveInt("WEBHOOK_RATE_LIMIT_PER_MINUTE", 300)

	authRateLimitPerMinute := parsePositiveInt("AUTH_RATE_LIMIT_PER_MINUTE", 20)
	translateDailyCharacters := parsePositiveInt("TRANSLATE_DAILY_CHARACTERS", 100_000)

	bookingReminderInterval, err := parseOptionalDuration(
		os.Getenv("BOOKING_REMINDER_INTERVAL"),
	)
	if err != nil {
		panic(
			fmt.Sprintf(
				"invalid BOOKING_REMINDER_INTERVAL: %v",
				err,
			),
		)
	}

	launchMode := strings.ToLower(strings.TrimSpace(os.Getenv("LAUNCH_MODE")))
	if launchMode == "" {
		launchMode = LaunchModeLive
	}

	if launchMode != LaunchModeLive && launchMode != LaunchModeWaitlist {
		panic(fmt.Sprintf("invalid LAUNCH_MODE %q: must be live or waitlist", launchMode))
	}

	teamEmails := splitCSV(strings.ToLower(os.Getenv("TEAM_EMAILS")))

	if appEnv == "production" {
		// A short secret can be guessed offline from any sign-in token.
		if len(jwtSecret) < minJWTSecretLength {
			panic(fmt.Sprintf("JWT_SECRET must be at least %d characters in production", minJWTSecretLength))
		}

		for _, origin := range corsAllowedOrigins {
			if !strings.HasPrefix(origin, "https://") {
				panic(fmt.Sprintf("CORS_ALLOWED_ORIGINS: %q must start with https:// in production", origin))
			}
		}

		requiredSMTP := map[string]string{
			"SMTP_HOST": smtpHost,
			"SMTP_PORT": smtpPort,
			"SMTP_FROM": smtpFrom,
		}

		requiredStripe := map[string]string{
			"STRIPE_SECRET_KEY":        stripeSecretKey,
			"STRIPE_WEBHOOK_SECRET":    stripeWebhookSecret,
			"STRIPE_SUCCESS_URL":       stripeSuccessURL,
			"STRIPE_CANCEL_URL":        stripeCancelURL,
			"STRIPE_PORTAL_RETURN_URL": stripePortalReturnURL,
		}

		// Payments are closed until launch, so Stripe is only needed when live.
		if launchMode == LaunchModeWaitlist {
			requiredStripe = nil
		}

		for name, value := range requiredStripe {
			if value == "" {
				panic(
					fmt.Sprintf(
						"%s is required in production",
						name,
					),
				)
			}
		}

		for name, value := range requiredSMTP {
			if value == "" {
				panic(
					fmt.Sprintf(
						"%s is required in production",
						name,
					),
				)
			}
		}
	}

	awsRegion := strings.TrimSpace(os.Getenv("AWS_REGION"))
	mediaS3Bucket := strings.TrimSpace(os.Getenv("MEDIA_S3_BUCKET"))
	kycS3Bucket := strings.TrimSpace(os.Getenv("KYC_S3_BUCKET"))

	return Config{
		Port:                  port,
		DatabaseURL:           dbURL,
		AppEnv:                appEnv,
		JWTSecret:             jwtSecret,
		SMTPHost:              smtpHost,
		SMTPPort:              smtpPort,
		SMTPUsername:          smtpUsername,
		SMTPPassword:          smtpPassword,
		SMTPFrom:              smtpFrom,
		StripeSecretKey:       stripeSecretKey,
		StripeWebhookSecret:   stripeWebhookSecret,
		StripeSuccessURL:      stripeSuccessURL,
		StripeCancelURL:       stripeCancelURL,
		StripePortalReturnURL: stripePortalReturnURL,
		AWSRegion:             awsRegion,
		MediaS3Bucket:         mediaS3Bucket,
		KYCS3Bucket:           kycS3Bucket,
		CORSAllowedOrigins:    corsAllowedOrigins,
		FrontendURL:           frontendURL,
		TrustedProxies:        trustedProxies,
		ClientIPHeader:        clientIPHeader,

		RateLimitPerMinute:        rateLimitPerMinute,
		WebhookRateLimitPerMinute: webhookRateLimitPerMinute,
		AuthRateLimitPerMinute:    authRateLimitPerMinute,
		TranslateDailyCharacters:  translateDailyCharacters,

		BookingReminderInterval: bookingReminderInterval,

		LaunchMode: launchMode,
		TeamEmails: teamEmails,
	}
}

func parseOptionalDuration(value string) (time.Duration, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, nil
	}

	duration, err := time.ParseDuration(value)
	if err != nil {
		return 0, err
	}

	if duration < 0 {
		return 0, fmt.Errorf("must not be negative")
	}

	return duration, nil
}

func splitCSV(value string) []string {
	var result []string

	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part)
		}
	}

	return result
}

// parsePositiveInt reads an optional whole-number env var, falling back to
// def when it is unset. It panics on invalid values, like the rest of Load.
func parsePositiveInt(name string, def int) int {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return def
	}

	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		panic(fmt.Sprintf("invalid %s: must be a positive whole number", name))
	}

	return value
}
