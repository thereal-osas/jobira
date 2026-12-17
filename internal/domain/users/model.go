package users

type User struct {
	ID               uint   `json:"id"`
	FullName         string `json:"full_name"`
	Email            string `json:"email"`
	PublicCode       string `json:"public_code"`
	Role             string `json:"role"`
	AccountFamily    string `json:"account_family,omitempty"`
	AccountStatus    string `json:"account_status"`
	SuspensionReason string `json:"suspension_reason,omitempty"`
	SuspendedBy      *uint  `json:"suspended_by,omitempty"`
	SuspendedAt      string `json:"suspended_at,omitempty"`
	CreatedAt        string `json:"created_at"`
	UpdatedAt        string `json:"updated_at"`
}

type AdminUserFilters struct {
	Search        string
	Role          string
	AccountStatus string
	Limit         int
	Offset        int
}

type AdminUserListResponse struct {
	Users  []User `json:"users"`
	Total  int    `json:"total"`
	Limit  int    `json:"limit"`
	Offset int    `json:"offset"`
}
