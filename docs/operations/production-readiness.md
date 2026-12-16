# Jobira Phase 1 Production Operations

## Release authorization

Production deployment requires explicit approval.
Never connect regression tests to production.
Never enable live test flags in Railway.

Approved migration baseline: version 77.

## Deployment architecture

- Frontend: Vercel.
- Backend: Railway Docker service.
- Database: PostgreSQL.
- API: /app/bin/jobira-api.
- Migration tool: /app/bin/jobira-migrate.
- Booking reminders: /app/bin/booking-reminders.
- Verification reminders: /app/bin/verification-reminders.

Initially use one API replica until multi-replica
worker coordination is accepted.

## Environment configuration

Configure secrets through Railway environment variables.
Never commit credentials to GitHub.
Maintain separate staging and production credentials.

Configuration inventory:

- APP_ENV
- PORT
- DATABASE_URL
- JWT_SECRET
- AWS_REGION
- KYC_S3_BUCKET
- MEDIA_S3_BUCKET
- SMTP_FROM
- SMTP_HOST
- SMTP_PASSWORD
- SMTP_PORT
- SMTP_USERNAME
- STRIPE_SECRET_KEY
- STRIPE_WEBHOOK_SECRET
- STRIPE_SUCCESS_URL
- STRIPE_CANCEL_URL
- STRIPE_PORTAL_RETURN_URL
- JOBIRA_COMPANY_SEAT_PURCHASES_ENABLED

Reconcile required values with internal/config/config.go.
Use Stripe test credentials in staging.

## Migration procedure

1. Confirm the intended database and environment.
2. Confirm migration version and dirty status.
3. Take an approved database backup.
4. Verify restoration in a separate database.
5. Confirm DATABASE_URL identifies the approved target.
   From the container working directory /app, the
   approved upward migration command is:

   /app/bin/jobira-migrate -direction up

   The executable reads migrations from file://migrations.
   Never use -direction down as an automatic recovery action.
6. Execute approved upward migrations as a one-off job.
7. Confirm the expected clean migration version.
8. Deploy the compatible API image.
9. Execute environment-specific smoke tests.

Never automatically execute destructive down migrations.
Never run competing migration processes.

## Backup and restoration

Configure managed PostgreSQL backups where supported.

Record backup frequency, retention, encryption,
recovery objectives and the responsible operator.

Perform a restore drill into a separate disposable database.

Verify migration state, critical data integrity,
table counts and application connectivity.

Never overwrite production during a restore drill.

Backup retention and recovery objectives require approval.

## Background workers

Integrated API workers:

- Recruitment XP.
- Job Radar.
- Talent Pool eligibility.
- Commercial payment recovery.

Booking and verification reminder executables require
separate scheduling configuration.

Confirm execution contracts and safe frequency before
enabling scheduled production execution.

## Monitoring

Monitor API availability, HTTP 5xx responses,
database connection saturation, worker termination,
outbox backlogs, payment recovery and webhook failures.

Do not expose credentials or sensitive personal
information in application logs.

## Incident response

1. Identify the affected service.
2. Preserve relevant diagnostic evidence.
3. Restrict affected operations when necessary.
4. Confirm database and payment integrity.
5. Restore the last compatible application image if safe.
6. Escalate database recovery to the approved operator.
7. Verify recovery before reopening affected operations.

Application rollback must remain compatible with
the deployed database schema.

## Release gates

- Final backend regression acceptance.
- Production configuration validation.
- Database readiness endpoint acceptance.
- Docker image and runtime validation.
- Staging database migration.
- Backup restoration drill.
- Staging API smoke tests.
- Background worker verification.
- Stripe test-mode verification.
- Developer handover.
- Explicit production release approval.

A successful image build does not constitute
production readiness or launch authorization.

## API liveness and readiness

The existing /health endpoint checks process liveness.

The /ready endpoint must verify PostgreSQL connectivity
and the expected clean database migration version.

Readiness returns HTTP 503 when database connectivity
or migration compatibility cannot be established.

Internal database errors must not be returned to callers.

Railway must use /ready after route integration and
HTTP acceptance have passed.

Update the expected migration version whenever a new
migration is approved for deployment.

## Local database recovery acceptance

Status: ACCEPTED

- PostgreSQL server: 18.3.
- PostgreSQL client utilities: 18.3.
- Backup archive size: 435133 bytes.
- Archive inventory: 904 entries.
- Actual restoration into a disposable database: passed.
- Matching public table counts: 84 of 84.
- Restored migration version: 77, clean.
- Invalid public indexes: zero.
- Original database migration state: 77, clean.
- Disposable database and temporary archive removed.
- Existing databases overwritten: zero.
- Production database operations: zero.

The recovery drill verifies local logical backup and
restoration. It does not establish Railway backup
retention, point-in-time recovery, production recovery
objectives or complete row-level equivalence.

Production backup policies and Railway restoration
procedures remain subject to release approval.

## Local production-mode container acceptance

Status: ACCEPTED

- Final image: jobira-backend:phase1-final.
- Runtime UID/GID: 10001:10001.
- Migration inventory: 77 up and 77 down files.
- Fresh container database migration: version 77, clean.
- Production-mode API startup: passed.
- GET /health: HTTP 200.
- GET /ready: HTTP 200.
- POST /ready: HTTP 405.
- Graceful API termination: exit code zero.
- Recruitment XP worker shutdown: passed.
- Job Radar worker shutdown: passed.
- Talent Pool eligibility worker shutdown: passed.
- Commercial recovery worker shutdown: passed.
- Sensitive startup logging check: passed.
- Disposable runtime resources removed.
- Production database operations: zero.
- Production deployments: zero.

The local acceptance environment used synthetic
credentials and an internal Docker network.
External Stripe, AWS, SMTP and Railway integrations
remain subject to staging and release acceptance.

## Consolidated backend regression acceptance

- Live payment security: 195 passing test events.
- Publication and media regression: 6/6 groups.
- Final job security regression: 12/12 groups.
- Application concurrency: 4/4 groups.
- Combined corrective regression: 95 pass events.
- Conditional subscription regression: 24 pass events.
- Cleaner family eligibility: 10/10.
- Posting family eligibility: 10/10.
- UTC persistence security: 4/4.
- Conditional regression failures and skips: zero.
- Application fixture cleanup: accepted.
- Migration lifecycle: 231/231 operations.
- Database restoration: 84/84 matching table counts.
- Local container API acceptance: passed.
- Background worker shutdown: 4/4.
- Backend build and Go vet: passed.

Acceptance is consolidated from the original regression
and subsequent targeted corrective test batches.

It is not a claim that one unrestricted go test ./...
execution passed with every conditional test enabled.

Railway staging, external integrations, production backup
retention and deployment approval remain separate gates.

## Final Phase 1 Release Addendum

Date: 2026-12-13

### Release activation

- Company Talent Pool
- DealFlow
- Recruitment Intelligence
- Company Workforce
- Small Team Intelligence
- Duo Intelligence
- Admin Command Centre
- DBS Client Access
- Property Readiness
- Household Cleaning Memory
- Professional Passport
- Automatic Message Translation

Legacy job messaging remains disabled in favour of
the modern protected conversation system.

### Commercial and security implementation

- Right to Work verification remains optional for ordinary jobs.
- Hiring parties can require current verified Right to Work
  credentials for individual jobs.
- Personal verification evidence remains private.
- Recurring booking creation requires eligible customer access.
- Recurring transactions validate application attribution.
- Existing Talent Pool authorization prevents bypass.
- Existing confirmed bookings remain protected.
- Zero commission commercial policy remains unchanged.

### Accepted local evidence

- Recurring transaction security: 28 individual scenarios.
- Recurring PostgreSQL integration: five suites, 55 pass events,
  zero failures and zero skips.
- Live moderation: 11 individual scenarios, zero failures.
- Final backend build and Go vet passed.
- Migration inventory: 78 up and 78 down files.
- Isolated database migration 77 to 78 passed.
- Fresh disposable database migration to version 78 passed.
- Migration 78 down and reapplication passed.
- Right to Work column: boolean, non-null, default false.
- Final container image built successfully.
- Runtime UID and GID: 10001:10001.
- FFmpeg and FFprobe 5.1.9 verified.
- Four executable runtime components verified.
- GET /health returned 200.
- GET /ready returned 200.
- POST /ready returned 405.
- Graceful shutdown returned exit code zero.
- Disposable runtime resources removed.

Previously validated image: jobira-backend:phase1-release

Historical image identity: sha256:4488295a4f185747aa1b10c56d3be11a257965d05150bb64b0579178689e0b47

The image tag was subsequently unavailable in the local Docker
daemon. The successful build and runtime evidence is retained.
The deployment developer must build the release from GitHub.

### Deployment responsibilities

The deployment developer must configure and validate:

- Railway backend and PostgreSQL environment.
- Migration version 78 before production readiness.
- Stripe catalogue, credentials and webhooks.
- AWS Translate credentials, region and permissions.
- AWS media and verification storage.
- SMTP delivery configuration.
- Booking and verification reminder scheduling.
- Hosted backup, monitoring and recovery procedures.
- Staging acceptance and production release approval.

### Validation boundaries

Local acceptance is not hosted production acceptance.

External services were not exercised using live credentials.

FFmpeg availability does not establish the complete hosted
Professional Passport video-processing lifecycle.

Successful paid Talent Pool recurring booking lifecycle and
DealFlow compatibility were not independently established
by the final recurring integration batch.

Migration 78 reversibility was tested on a disposable database.
Production rollback must not discard Right to Work job data.

Regression evidence is consolidated across accepted batches,
not one uninterrupted final full-suite execution.

Phase 2 remains outside this release.
