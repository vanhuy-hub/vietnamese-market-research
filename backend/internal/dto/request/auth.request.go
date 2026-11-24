package request

type LoginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=8,max=72"`
}

type RegisterRequest struct {
	Email          string  `json:"email" binding:"required,email,max=320"`
	Password       string  `json:"password" binding:"required,min=8,max=72"`
	FullName       string  `json:"full_name" binding:"required,min=2,max=120"`
	Phone          *string `json:"phone" binding:"omitempty,max=30"`
	IdempotencyKey string  `json:"-"`
}

type VerifyRegistrationRequest struct {
	VerificationID string `json:"verification_id" binding:"required,uuid"`
	OTP            string `json:"otp" binding:"required,len=6,numeric"`
}

type ResendRegistrationOTPRequest struct {
	VerificationID string `json:"verification_id" binding:"required,uuid"`
}
