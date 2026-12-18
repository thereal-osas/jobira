package waitlist

import "context"

type Repository interface {
	// Create inserts the signup and fills in ID and CreatedAt. It returns
	// ErrAlreadyJoined when the email is already on the waitlist.
	Create(ctx context.Context, signup *Signup) error
	GetByEmail(ctx context.Context, email string) (*Signup, error)
	GetByReferralCode(ctx context.Context, code string) (*Signup, error)
	GetStatus(ctx context.Context, signupID uint) (*Status, error)
	List(ctx context.Context, filters ListFilters) ([]Signup, int, error)
	ListAll(ctx context.Context) ([]Signup, error)
	GetStats(ctx context.Context) (*Stats, error)
	Remove(ctx context.Context, signupID, adminID uint) error
	StopMarketing(ctx context.Context, signupID, adminID uint) error
}
