package domains

import "time"

const (
	RegistrationStatePending    = "PENDING"
	RegistrationStateProcessing = "PROCESSING"
	RegistrationStateCompleted  = "COMPLETED"
	RegistrationStateLocked     = "LOCKED"
	RegistrationStateExpired    = "EXPIRED"

	DeliveryStatusProcessing = "PROCESSING"
	DeliveryStatusDelivered  = "DELIVERED"
)

type RegistrationChallenge struct {
	VerificationID        string
	Email                 string
	FullName              string
	Phone                 string
	PasswordHash          string
	OTPMAC                string
	RequestFingerprint    string
	State                 string
	DeliveryStatus        string
	Generation            int
	Attempts              int
	ResendCount           int
	OTPExpiresAt          time.Time
	RegistrationExpiresAt time.Time
	ResendAvailableAt     time.Time
	ProcessingStartedAt   time.Time
	VerifyProcessingAt    time.Time
	VerifyClaimToken      string
	CompletedAt           time.Time
	UserID                string
	CreatedAt             time.Time
}

type CreateRegistrationStatus string

const (
	CreateRegistrationCreated             CreateRegistrationStatus = "CREATED"
	CreateRegistrationReplay              CreateRegistrationStatus = "REPLAY"
	CreateRegistrationProcessing          CreateRegistrationStatus = "PROCESSING"
	CreateRegistrationEmailPending        CreateRegistrationStatus = "EMAIL_PENDING"
	CreateRegistrationIdempotencyConflict CreateRegistrationStatus = "IDEMPOTENCY_CONFLICT"
)

type CreateRegistrationResult struct {
	Status         CreateRegistrationStatus
	VerificationID string
}

type RateLimitResult struct {
	Allowed           bool
	RetryAfterSeconds int
}

type ClaimVerificationStatus string

const (
	ClaimVerificationClaimed             ClaimVerificationStatus = "CLAIMED"
	ClaimVerificationCompleted           ClaimVerificationStatus = "COMPLETED"
	ClaimVerificationNotFound            ClaimVerificationStatus = "NOT_FOUND"
	ClaimVerificationNotReady            ClaimVerificationStatus = "NOT_READY"
	ClaimVerificationProcessing          ClaimVerificationStatus = "PROCESSING"
	ClaimVerificationInvalidOTP          ClaimVerificationStatus = "INVALID_OTP"
	ClaimVerificationOTPExpired          ClaimVerificationStatus = "OTP_EXPIRED"
	ClaimVerificationRegistrationExpired ClaimVerificationStatus = "REGISTRATION_EXPIRED"
	ClaimVerificationLocked              ClaimVerificationStatus = "LOCKED"
	ClaimVerificationConflict            ClaimVerificationStatus = "CONFLICT"
)

type ClaimVerificationResult struct {
	Status            ClaimVerificationStatus
	AttemptsRemaining int
}

type PrepareResendStatus string

const (
	PrepareResendPrepared            PrepareResendStatus = "PREPARED"
	PrepareResendNotFound            PrepareResendStatus = "NOT_FOUND"
	PrepareResendNotReady            PrepareResendStatus = "NOT_READY"
	PrepareResendProcessing          PrepareResendStatus = "PROCESSING"
	PrepareResendCompleted           PrepareResendStatus = "COMPLETED"
	PrepareResendLocked              PrepareResendStatus = "LOCKED"
	PrepareResendRegistrationExpired PrepareResendStatus = "REGISTRATION_EXPIRED"
	PrepareResendCooldown            PrepareResendStatus = "COOLDOWN"
	PrepareResendLimitReached        PrepareResendStatus = "LIMIT_REACHED"
	PrepareResendConflict            PrepareResendStatus = "CONFLICT"
)

type PrepareResendResult struct {
	Status            PrepareResendStatus
	RetryAfterSeconds int
}
