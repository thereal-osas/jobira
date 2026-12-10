package auth

type RegisterRequest struct {
	AccountFamily string `json:"account_family"`
	FullName      string `json:"full_name"`
	Email         string `json:"email"`
	Password      string `json:"password"`
}

type LoginRequest struct {
	AccountFamily string `json:"account_family,omitempty"`
	Email         string `json:"email"`
	Password      string `json:"password"`
}

type AuthResponse struct {
	Token string      `json:"token"`
	User  UserPayload `json:"user"`
}

type UserPayload struct {
	AccountFamily string `json:"account_family"`
	ID            uint   `json:"id"`
	FullName      string `json:"full_name"`
	Email         string `json:"email"`
	Role          string `json:"role"`
	PublicCode    string `json:"public_code"`
}
