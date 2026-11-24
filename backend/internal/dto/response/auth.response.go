package response

type LoginResponse struct {
	User            UserResponse `json:"user"`
	AccessExpiresIn int64        `json:"access_expires_in"`
}

type RefreshResponse struct {
	Refreshed bool  `json:"refreshed"`
	ExpiresIn int64 `json:"expires_in"`
}
