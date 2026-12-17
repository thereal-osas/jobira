# Database migrations

Jobira uses [golang-migrate](https://github.com/golang-migrate/migrate) with
plain SQL files. Each change is a pair of files:

```
000082_waitlist_signups.up.sql     applies the change
000082_waitlist_signups.down.sql   reverses it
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
export STRIPE_PRICE_IDS="household:standard:monthly=price_123,household:premium:monthly=price_456,..."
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
| 000015 | verification enhancements |
| 000016 | job repost tracking |
| 000017 | job idempotency |
| 000018 | job idempotency fingerprint |
| 000019 | xp ledger |
| 000020 | profile media moderation |
| 000021 | profile media storage |
| 000022 | profile media upload identity |
| 000023 | booking company attribution |
| 000024 | recruitment hiring outcomes |
| 000025 | recruitment xp outbox |
| 000026 | reputation confirmed no shows |
| 000027 | billing customer creation attempts |
| 000028 | company account types |
| 000029 | company verifications |
| 000030 | kyc uploads |
| 000031 | verification kyc upload link |
| 000032 | verification submitter integrity |
| 000033 | job alert outbox |
| 000034 | booking rate agreements |
| 000035 | booking conflict prevention |
| 000036 | recurring bookings |
| 000037 | property profiles |
| 000038 | admin audit logs |
| 000039 | stripe webhook security |
| 000040 | payg payment security |
| 000041 | payg payment history protection |
| 000042 | usage trial integrity |
| 000043 | usage reset protection |
| 000044 | subscription plan retirement |
| 000045 | business client family |
| 000046 | account family identity |
| 000047 | account family enforcement |
| 000048 | account identity protection |
| 000049 | account identity hardening |
| 000050 | existing account classification |
| 000051 | inactive plan cancellation protection |
| 000052 | terminal cancellation protection |
| 000053 | job and property purpose |
| 000054 | recruiter workspace |
| 000055 | commercial catalogue |
| 000056 | free posting allowance |
| 000057 | lifetime free usage |
| 000058 | company seat billing |
| 000059 | company seat purchases |
| 000060 | commercial trial duration |
| 000061 | launch payment authorizations |
| 000062 | commercial referral rewards |
| 000063 | commercial referral payment authorizations |
| 000064 | commercial referral authorization recovery |
| 000065 | commercial payment reversals |
| 000066 | dealflow negotiations |
| 000067 | application conversations |
| 000068 | professional passport |
| 000069 | recruitment vacancy capacity |
| 000070 | company talent pool |
| 000071 | chat translation |
| 000072 | passport professional evidence |
| 000073 | passport portfolio |
| 000074 | passport historical xp |
| 000075 | talent pool eligibility |
| 000076 | talent pool invitation expiry |
| 000077 | talent pool offer provenance |
| 000078 | job Right to Work requirement |
| 000079 | protected account closure |
| 000080 | closure cancellation evidence |
| 000081 | restricted administrator access |
| 000082 | `waitlist_signups`, for pre-launch sign-ups and referrals |
| 000083 | `waitlist_signups.service`: what a sign-up offers or needs (cleaning, housekeeping, property agent, or their own words) |
| 000084 | `users.public_code`: a short ID such as JB-7KQ4M for every account, backfilled for existing users |
| 000085 | `verifications.review` admin permission; an approved ID check makes a profile verified |
| 000086 | Standard and premium plans go on sale; the legacy price list is retired |

000015–000081 came from the backend `feature/commercial-launch` work
(the backend handover notes are kept outside the repository). The waitlist and public-code migrations
were renumbered to 000082–000084 when the branches were merged, and the
frontend branch's earlier role, webhook and company-plan migrations were
dropped in favour of account families (000045–000050), webhook security
(000039) and the commercial catalogue (000055).

When you add a migration, use the next free number and update
`expectedMigrationVersion` in `internal/domain/health/readiness.go`;
`/ready` fails, and Railway rejects the deployment, if they differ.
