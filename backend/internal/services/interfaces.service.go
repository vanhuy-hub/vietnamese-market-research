package services

import (
	"app/internal/dto/request"
	"app/internal/dto/response"
	"context"
	"time"
)

type ClientMetadata struct {
	IP        string
	UserAgent string
}

type AuthSessionTokens struct {
	AccessToken      string
	RefreshToken     string
	AccessExpiresAt  time.Time
	RefreshExpiresAt time.Time
}

type LoginResult struct {
	Response response.LoginResponse
	Tokens   AuthSessionTokens
}

type RefreshResult struct {
	Response response.RefreshResponse
	Tokens   AuthSessionTokens
}

type IAuthService interface {
	Login(
		ctx context.Context,
		req request.LoginRequest,
		client ClientMetadata,
	) (LoginResult, error)

	Refresh(
		ctx context.Context,
		rawRefreshToken string,
		client ClientMetadata,
	) (RefreshResult, error)

	Register(
		ctx context.Context,
		req request.RegisterRequest,
	) (response.RegistrationResponse, error)

	VerifyRegistration(
		ctx context.Context,
		req request.VerifyRegistrationRequest,
	) (response.VerifyRegistrationResponse, error)

	ResendRegistrationOTP(
		ctx context.Context,
		req request.ResendRegistrationOTPRequest,
	) (response.ResendRegistrationOTPResponse, error)
}

type RegistrationMailer interface {
	SendRegistrationOTP(
		ctx context.Context,
		recipientEmail string,
		recipientName string,
		otp string,
		expiresIn time.Duration,
	) error
}
