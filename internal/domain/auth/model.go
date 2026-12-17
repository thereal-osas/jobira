package auth

import "time"

const (
	RoleClient  = "client"
	RoleCleaner = "cleaner"
)

type User struct {
	ID            uint      `json:"id"`
	FullName      string    `json:"full_name"`
	Email         string    `json:"email"`
	PasswordHash  string    `json:"-"`
	Role          string    `json:"role"`
	AccountFamily string    `json:"account_family"`
	AccountStatus string    `json:"account_status"`
	PublicCode    string    `json:"public_code"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}
