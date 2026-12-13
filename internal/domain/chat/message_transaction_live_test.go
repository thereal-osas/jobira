package chat

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func TestLiveMessageTransactionSecurity(t *testing.T) {
	dsn := os.Getenv("JOBIRA_MESSAGE_TRANSACTION_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("isolated messaging database not configured")
	}

	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}

	if (parsed.Hostname() != "localhost" &&
		parsed.Hostname() != "127.0.0.1") ||
		parsed.Port() != "5433" ||
		parsed.Path != "/jobira_talent_test_20261212182541" {
		t.Fatal("unsafe messaging database")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	ctx, cancel := context.WithTimeout(
		context.Background(), 60*time.Second,
	)
	defer cancel()

	var name string
	var port, version int
	var dirty bool

	err = db.QueryRowContext(ctx, `
        SELECT current_database(),
               inet_server_port(),
               version,
               dirty
        FROM public.schema_migrations
    `).Scan(&name, &port, &version, &dirty)

	if err != nil ||
		name != "jobira_talent_test_20261212182541" ||
		port != 5433 || version != 77 || dirty {
		t.Fatalf("unsafe database state: %v", err)
	}

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(
			ctx, query, args...,
		); err != nil {
			t.Fatal(err)
		}
	}

	exec(`CREATE TEMP TABLE users (
        id BIGINT PRIMARY KEY,
        role TEXT NOT NULL,
        account_status TEXT NOT NULL
    )`)

	exec(`CREATE TEMP TABLE conversations (
        id BIGINT PRIMARY KEY,
        booking_id BIGINT,
        application_id BIGINT,
        client_id BIGINT NOT NULL,
        cleaner_id BIGINT NOT NULL,
        status TEXT NOT NULL,
        last_message_at TIMESTAMP,
        created_at TIMESTAMP DEFAULT NOW(),
        updated_at TIMESTAMP DEFAULT NOW()
    )`)

	exec(`CREATE TEMP TABLE messages (
        id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
        conversation_id BIGINT NOT NULL,
        sender_id BIGINT NOT NULL,
        message_type TEXT NOT NULL DEFAULT 'text',
        content TEXT NOT NULL,
        is_read BOOLEAN NOT NULL DEFAULT FALSE,
        read_at TIMESTAMP,
        created_at TIMESTAMP DEFAULT NOW(),
        updated_at TIMESTAMP DEFAULT NOW()
    )`)

	exec(`SET search_path = pg_temp, pg_catalog`)

	exec(`INSERT INTO users VALUES
        (1,'client','active'),
        (2,'cleaner','active'),
        (3,'cleaner','active'),
        (4,'admin','active'),
        (5,'cleaner','suspended')`)

	exec(`INSERT INTO conversations (
        id,booking_id,application_id,
        client_id,cleaner_id,status
    ) VALUES
        (10,100,NULL,1,2,'active'),
        (11,NULL,101,1,2,'active'),
        (12,102,NULL,1,5,'active')`)

	repo := NewSQLRepository(db)

	cases := []struct {
		name         string
		conversation uint
		sender       uint
		allowed      bool
		forceFailure bool
	}{
		{"participant_message_persisted", 10, 1, true, false},
		{"outsider_no_message_written", 10, 3, false, false},
		{"administrator_booking_message", 10, 4, true, false},
		{"administrator_application_denied", 11, 4, false, false},
		{"suspended_sender_denied", 12, 5, false, false},
		{"failed_update_rolls_back_message", 10, 1, false, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var before, after int

			if err := db.QueryRowContext(ctx,
				`SELECT COUNT(*) FROM messages`,
			).Scan(&before); err != nil {
				t.Fatal(err)
			}

			if tc.forceFailure {
				exec(`CREATE FUNCTION pg_temp.reject_message_update()
                    RETURNS trigger LANGUAGE plpgsql AS $$
                    BEGIN
                        RAISE EXCEPTION 'forced conversation update failure';
                    END;
                    $$`)

				exec(`CREATE TRIGGER reject_message_update
                    BEFORE UPDATE ON conversations
                    FOR EACH ROW
                    EXECUTE FUNCTION pg_temp.reject_message_update()`)

				defer func() {
					exec(`DROP TRIGGER reject_message_update
                        ON conversations`)
					exec(`DROP FUNCTION pg_temp.reject_message_update()`)
				}()
			}

			message := &Message{
				ConversationID: tc.conversation,
				SenderID:       tc.sender,
				Content:        "transaction acceptance",
				MessageType:    "text",
			}

			err := repo.CreateMessage(ctx, message)

			if tc.allowed && err != nil {
				t.Fatal(err)
			}

			if !tc.allowed && err == nil {
				t.Fatal("unauthorized or failed write succeeded")
			}

			if err := db.QueryRowContext(ctx,
				`SELECT COUNT(*) FROM messages`,
			).Scan(&after); err != nil {
				t.Fatal(err)
			}

			expected := before
			if tc.allowed {
				expected++
			}

			if after != expected {
				t.Fatalf(
					"expected %d persisted messages, received %d",
					expected, after,
				)
			}
		})
	}
}
