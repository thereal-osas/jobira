// Command e2eseed prepares what the browser tests can't create through the API.
//
// Verification documents go to private S3 storage, which the tests don't have.
// This adds an upload record as if storage had already received and checked the
// file, and prints its ID. It only runs against a local database.
package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"flag"
	"fmt"
	"log"
	"net/url"
	"os"

	_ "github.com/lib/pq"
)

func main() {
	userID := flag.Uint("user", 0, "ID of the user who owns the upload")
	flag.Parse()

	if *userID == 0 {
		log.Fatal("-user is required")
	}

	dsn := os.Getenv("DATABASE_URL")
	target, err := url.Parse(dsn)
	if err != nil || (target.Hostname() != "localhost" && target.Hostname() != "127.0.0.1") {
		log.Fatal("DATABASE_URL must point to a local test database")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	name := make([]byte, 16)
	if _, err := rand.Read(name); err != nil {
		log.Fatal(err)
	}

	var id uint
	err = db.QueryRow(`
        INSERT INTO kyc_uploads (
            owner_type, owner_id, user_id, requested_by,
            object_key, content_type, size_bytes,
            version_id, status, expires_at
        )
        VALUES (
            'users', $1, $1, $1,
            $2, 'application/pdf', 1024,
            'e2e-version', 'verified', NOW() + INTERVAL '1 day'
        )
        RETURNING id
    `, *userID, fmt.Sprintf("kyc/users/%d/%s.pdf", *userID, hex.EncodeToString(name))).Scan(&id)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(id)
}
