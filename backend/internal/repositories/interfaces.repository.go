package repositories

import (
	"app/internal/domains"
	dbgen "app/internal/platform/database/sqlc"
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrUserNotFound           = errors.New("user not found")
	ErrUserEmailExists        = errors.New("user email already exists")
	ErrUserPhoneExists        = errors.New("user phone already exists")
	ErrRegistrationUserExists = errors.New("registration already created a user")
	ErrAccountInactive        = errors.New("account is inactive")
	ErrRefreshSessionInvalid  = errors.New("refresh session is invalid")
	ErrRefreshSessionExpired  = errors.New("refresh session has expired")
	ErrRefreshSessionReused   = errors.New("refresh session was reused")
)

type IUserRepository interface {
	GetUserByEmail(
		ctx context.Context,
		email string,
	) (dbgen.User, error)

	ExistsByEmail(
		ctx context.Context,
		email string,
	) (bool, error)

	ExistsByPhone(
		ctx context.Context,
		phone string,
	) (bool, error)

	CreateVerifiedUser(
		ctx context.Context,
		registrationID uuid.UUID,
		email string,
		passwordHash string,
		fullName string,
		phone string,
	) (dbgen.User, error)

	GetUserByRegistrationID(
		ctx context.Context,
		registrationID uuid.UUID,
	) (dbgen.User, error)
}

type IRegistrationRepository interface {
	AllowEmail(
		ctx context.Context,
		emailFingerprint string,
		limit int,
		window time.Duration,
	) (domains.RateLimitResult, error)

	CreatePending(
		ctx context.Context,
		challenge domains.RegistrationChallenge,
		emailFingerprint string,
		idempotencyFingerprint string,
		ttl time.Duration,
	) (domains.CreateRegistrationResult, error)

	GetByID(
		ctx context.Context,
		verificationID string,
	) (domains.RegistrationChallenge, error)

	MarkDelivered(
		ctx context.Context,
		verificationID string,
		idempotencyFingerprint string,
	) error

	DeletePending(
		ctx context.Context,
		verificationID string,
		emailFingerprint string,
		idempotencyFingerprint string,
	) error

	ClaimVerification(
		ctx context.Context,
		verificationID string,
		expectedGeneration int,
		candidateOTPMAC string,
		claimToken string,
		now time.Time,
		maxAttempts int,
		processingTTL time.Duration,
		deliveryProcessingTTL time.Duration,
	) (domains.ClaimVerificationResult, error)

	CompleteVerification(
		ctx context.Context,
		verificationID string,
		emailFingerprint string,
		claimToken string,
		userID string,
		completedAt time.Time,
	) error

	ReleaseVerification(
		ctx context.Context,
		verificationID string,
		claimToken string,
	) error

	PrepareResend(
		ctx context.Context,
		verificationID string,
		expectedGeneration int,
		newOTPMAC string,
		now time.Time,
		otpExpiresAt time.Time,
		resendAvailableAt time.Time,
		maxAttempts int,
		maxResends int,
	) (domains.PrepareResendResult, error)

	MarkResendDelivered(
		ctx context.Context,
		verificationID string,
		generation int,
	) error

	RollbackResend(
		ctx context.Context,
		verificationID string,
		newGeneration int,
		previous domains.RegistrationChallenge,
	) error
}

type CreateLoginSessionInput struct {
	UserID        uuid.UUID
	FamilyID      uuid.UUID
	TokenHash     []byte
	UserAgentHash []byte
	IPHash        []byte
	ExpiresAt     time.Time
}

type RotateRefreshSessionInput struct {
	CurrentTokenHash []byte
	NewTokenHash     []byte
	UserAgentHash    []byte
	IPHash           []byte
	Now              time.Time
}

type RefreshRotationResult struct {
	User             dbgen.User
	RefreshExpiresAt time.Time
}

type IRefreshSessionRepository interface {
	CreateForLogin(
		ctx context.Context,
		input CreateLoginSessionInput,
	) (dbgen.User, error)

	Rotate(
		ctx context.Context,
		input RotateRefreshSessionInput,
	) (RefreshRotationResult, error)
}

type ILoginAttemptRepository interface {
	Allow(
		ctx context.Context,
		emailFingerprint string,
		limit int,
		window time.Duration,
	) (domains.RateLimitResult, error)

	Reset(
		ctx context.Context,
		emailFingerprint string,
	) error
}
