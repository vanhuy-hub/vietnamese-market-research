package response

import "time"

type RegistrationResponse struct {
	VerificationID        string    `json:"verification_id"`
	OTPExpiresAt          time.Time `json:"otp_expires_at"`
	RegistrationExpiresAt time.Time `json:"registration_expires_at"`
	ResendAvailableAt     time.Time `json:"resend_available_at"`
}

type VerifyRegistrationResponse struct {
	User       UserResponse `json:"user"`
	NextAction string       `json:"next_action"`
}

type ResendRegistrationOTPResponse struct {
	VerificationID    string    `json:"verification_id"`
	Generation        int       `json:"generation"`
	OTPExpiresAt      time.Time `json:"otp_expires_at"`
	ResendAvailableAt time.Time `json:"resend_available_at"`
}
