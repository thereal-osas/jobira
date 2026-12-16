#!/usr/bin/env bash
# Creates and migrates the throwaway databases the live Go tests need.
# Expects a disposable Postgres on localhost:5433 with user and password
# "jobira". The tests refuse any other port or database name, so they can
# never touch a real database. See TESTING.md.
set -euo pipefail
cd "$(dirname "$0")/.."

export PGHOST=localhost PGPORT=5433 PGUSER=jobira PGPASSWORD=jobira

main_db=jobira_test
talent_db=jobira_talent_test_20261212182541

for db in "$main_db" "$talent_db"; do
  psql -v ON_ERROR_STOP=1 -q -d postgres -c "CREATE DATABASE $db"
  DATABASE_URL="postgres://jobira:jobira@localhost:5433/$db?sslmode=disable" \
    go run ./cmd/migrate -direction up
done

# The earnings tests read an existing active Solo cleaner.
psql -v ON_ERROR_STOP=1 -q -d "$main_db" <<'SQL'
INSERT INTO users (full_name, email, password_hash, role, account_family, account_status)
VALUES ('Solo Test Fixture', 'solo-fixture@example.invalid', 'not-a-password', 'cleaner', 'solo', 'active');
SQL

# Standard and premium plans ship inactive until their Stripe prices are set.
# The Talent Pool tests need them switched on.
psql -v ON_ERROR_STOP=1 -q -d "$talent_db" <<'SQL'
UPDATE subscription_plans SET is_active = TRUE
WHERE subscription_tier IN ('standard', 'premium');
SQL

echo "Test databases ready."
