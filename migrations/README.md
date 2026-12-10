# Database migrations

Jobira uses [golang-migrate](https://github.com/golang-migrate/migrate) with
plain SQL files. Each change is a pair of files:

```
000018_waitlist_signups.up.sql     applies the change
000018_waitlist_signups.down.sql   reverses it
```

The schema targets **PostgreSQL 17 or later**. `000001` is a `pg_dump` from
PostgreSQL 18.3 and uses `SET transaction_timeout`, which older servers reject.

## Running migrations

`cmd/migrate` reads `DATABASE_URL` and the files in `./migrations`, so run it
from the repository root.

```bash
export DATABASE_URL="postgres://user:password@localhost:5432/jobira?sslmode=disable"

# Apply every pending migration
go run ./cmd/migrate -direction up

# Roll back the most recent migration (one step)
go run ./cmd/migrate -direction down
```

On Windows PowerShell, set the variable with
`$env:DATABASE_URL = "postgres://..."`.

`up` prints `database already up to date` when there is nothing to apply.
`down` only ever goes back one step, so repeat it to go further.

## When a migration fails

golang-migrate records the version and marks the database **dirty** if a file
fails part-way. Every later run then stops with
`Dirty database version N. Fix and force version.`

1. Check what the failed file left behind and fix it by hand, or fix the file.
2. Tell golang-migrate which version is really applied, using the CLI
   (`go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest`):

   ```bash
   # N-1 if the failed migration made no changes, N if it fully applied
   migrate -path migrations -database "$DATABASE_URL" force N
   ```

3. Run `go run ./cmd/migrate -direction up` again.

## Writing a migration

- Number it one higher than the latest file and always write both directions.
- **Never edit a migration that has run in production.** Add a new one.
  `000017` is an example: it adds the plan that `000011` only created on
  databases that already had a row with ID 3.
- Don't depend on row IDs. Match rows by stable columns (for example
  `plan_type` and `billing_interval`) so the file works on a fresh database.
- Make data changes idempotent (`WHERE NOT EXISTS`, `ON CONFLICT DO NOTHING`)
  so they're safe on both fresh and existing databases.
- Save files as UTF-8 **without a BOM**. PostgreSQL reads a BOM as part of the
  first statement and fails.
- Before opening a pull request, test the full cycle on an empty database:

  ```bash
  go run ./cmd/migrate -direction up
  # repeat until it reports version 0 / nothing left to roll back
  go run ./cmd/migrate -direction down
  go run ./cmd/migrate -direction up
  ```

## Seeding Stripe price IDs

Plans are created by migrations without Stripe price IDs, because those
differ per Stripe account. After migrating a new environment, run:

```bash
export STRIPE_PRICE_IDS="household:monthly=price_123,household:annual=price_456,..."
go run ./cmd/stripe-prices
```

It matches plans by `plan_type` and billing interval and writes nothing if any
key does not match an active plan.

## History

| Version | What it does |
|---|---|
| 000001 | Baseline schema (dump of the original database) |
| 000002 | No-show reporting columns on bookings |
| 000003 | `viewed_at` on applications |
| 000004 | Booking reminder columns |
| 000005 | Notification de-duplication |
| 000006 | Account suspension |
| 000007 | `withdrawn` application status |
| 000008 | Company ownership of jobs |
| 000009 | Availability blocks |
| 000010 | Time zone for booking `scheduled_at` |
| 000011 | Subscription entitlements and the current plan line-up |
| 000012 | Pay-as-you-go job posting payments |
| 000013 | Subscription cancellation fields |
| 000014 | Latitude and longitude for jobs and profiles |
| 000015 | `users.role` limited to `client`, `cleaner`, `admin` |
| 000016 | `stripe_webhook_events`, for de-duplicating Stripe webhooks |
| 000017 | Monthly company plan on fresh databases (see above) |
| 000018 | `waitlist_signups`, for pre-launch sign-ups and referrals |
| 000019 | `users.public_code`: a short ID such as JB-7KQ4M for every account, backfilled for existing users |
| 000020 | `waitlist_signups.service`: what a sign-up offers or needs (cleaning, housekeeping, property agent, or their own words) |
