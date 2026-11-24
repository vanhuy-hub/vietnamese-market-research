package repositories

import (
	"app/internal/domains"
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

var ErrRegistrationNotFound = errors.New("registration not found")

const createRegistrationLua = `
local existing_fingerprint = redis.call(
	"HGET",
	KEYS[3],
	"request_fingerprint"
)

if existing_fingerprint then
	if existing_fingerprint ~= ARGV[1] then
		return {"IDEMPOTENCY_CONFLICT", ""}
	end

	local status = redis.call("HGET", KEYS[3], "status")
	local verification_id = redis.call(
		"HGET",
		KEYS[3],
		"verification_id"
	)

	if status == "DELIVERED" then
		return {"REPLAY", verification_id}
	end

	return {"PROCESSING", verification_id}
end

local pending_verification_id = redis.call("GET", KEYS[2])
if pending_verification_id then
	return {"EMAIL_PENDING", pending_verification_id}
end

redis.call(
	"HSET",
	KEYS[1],
	"verification_id", ARGV[2],
	"email", ARGV[4],
	"full_name", ARGV[5],
	"phone", ARGV[6],
	"password_hash", ARGV[7],
	"otp_mac", ARGV[8],
	"request_fingerprint", ARGV[1],
	"state", "PENDING",
	"delivery_status", "PROCESSING",
	"generation", ARGV[9],
	"attempts", ARGV[10],
	"resend_count", ARGV[11],
	"otp_expires_at", ARGV[12],
	"registration_expires_at", ARGV[13],
	"resend_available_at", ARGV[14],
	"processing_started_at", ARGV[15],
	"created_at", ARGV[16]
)
redis.call("EXPIRE", KEYS[1], ARGV[3])

redis.call(
	"SET",
	KEYS[2],
	ARGV[2],
	"EX",
	ARGV[3]
)

redis.call(
	"HSET",
	KEYS[3],
	"request_fingerprint", ARGV[1],
	"verification_id", ARGV[2],
	"status", "PROCESSING"
)
redis.call("EXPIRE", KEYS[3], ARGV[3])

return {"CREATED", ARGV[2]}
`

const markRegistrationDeliveredLua = `
if redis.call("HGET", KEYS[1], "verification_id") ~= ARGV[1] then
	return 0
end

if redis.call("HGET", KEYS[2], "verification_id") ~= ARGV[1] then
	return 0
end

redis.call(
	"HSET",
	KEYS[1],
	"delivery_status",
	"DELIVERED"
)
redis.call(
	"HSET",
	KEYS[2],
	"status",
	"DELIVERED"
)

return 1
`

const deletePendingRegistrationLua = `
if redis.call("GET", KEYS[2]) == ARGV[1] then
	redis.call("DEL", KEYS[2])
end

if redis.call("HGET", KEYS[3], "verification_id") == ARGV[1] then
	redis.call("DEL", KEYS[3])
end

if redis.call("HGET", KEYS[1], "verification_id") == ARGV[1] then
	redis.call("DEL", KEYS[1])
end

return 1
`

const emailRateLimitLua = `
local current = redis.call("INCR", KEYS[1])

if current == 1 then
	redis.call("PEXPIRE", KEYS[1], ARGV[1])
end

local ttl = redis.call("PTTL", KEYS[1])
return {current, ttl}
`

const claimVerificationLua = `
if redis.call("EXISTS", KEYS[1]) == 0 then
	return {"NOT_FOUND", 0}
end

local state = redis.call("HGET", KEYS[1], "state")
local stored_otp_mac = redis.call("HGET", KEYS[1], "otp_mac")
local generation = tonumber(redis.call("HGET", KEYS[1], "generation"))

if generation ~= tonumber(ARGV[7]) then
	return {"CONFLICT", 0}
end

if state == "COMPLETED" then
	if stored_otp_mac == ARGV[1] then
		return {"COMPLETED", 0}
	end
	return {"INVALID_OTP", 0}
end

if state == "LOCKED" then
	return {"LOCKED", 0}
end

if state == "EXPIRED" then
	return {"REGISTRATION_EXPIRED", 0}
end

local now = tonumber(ARGV[3])
local registration_expires_at = tonumber(
	redis.call("HGET", KEYS[1], "registration_expires_at")
)

if now >= registration_expires_at then
	redis.call("HSET", KEYS[1], "state", "EXPIRED")
	return {"REGISTRATION_EXPIRED", 0}
end

local delivery_status = redis.call(
	"HGET",
	KEYS[1],
	"delivery_status"
)
local delivery_processing_at = tonumber(
	redis.call("HGET", KEYS[1], "processing_started_at") or "0"
)
local delivery_processing_ttl = tonumber(ARGV[6])

if delivery_status ~= "DELIVERED" and
	now - delivery_processing_at < delivery_processing_ttl then
	return {"NOT_READY", 0}
end

local otp_expires_at = tonumber(
	redis.call("HGET", KEYS[1], "otp_expires_at")
)
if now >= otp_expires_at then
	return {"OTP_EXPIRED", 0}
end

local max_attempts = tonumber(ARGV[4])
local attempts = tonumber(
	redis.call("HGET", KEYS[1], "attempts") or "0"
)

if attempts >= max_attempts then
	redis.call("HSET", KEYS[1], "state", "LOCKED")
	return {"LOCKED", 0}
end

if state == "PROCESSING" then
	local verify_processing_at = tonumber(
		redis.call("HGET", KEYS[1], "verify_processing_at") or "0"
	)
	local verify_processing_ttl = tonumber(ARGV[5])

	if now - verify_processing_at < verify_processing_ttl then
		return {"PROCESSING", 0}
	end
end

if stored_otp_mac ~= ARGV[1] then
	attempts = redis.call("HINCRBY", KEYS[1], "attempts", 1)
	local remaining = max_attempts - attempts

	if attempts >= max_attempts then
		redis.call("HSET", KEYS[1], "state", "LOCKED")
		return {"LOCKED", 0}
	end

	return {"INVALID_OTP", remaining}
end

redis.call(
	"HSET",
	KEYS[1],
	"state", "PROCESSING",
	"verify_claim_token", ARGV[2],
	"verify_processing_at", ARGV[3]
)

return {"CLAIMED", max_attempts - attempts}
`

const completeVerificationLua = `
if redis.call("HGET", KEYS[1], "verification_id") ~= ARGV[1] then
	return 0
end

if redis.call("HGET", KEYS[1], "state") == "COMPLETED" then
	return 1
end

if redis.call("HGET", KEYS[1], "verify_claim_token") ~= ARGV[2] then
	return 0
end

redis.call(
	"HSET",
	KEYS[1],
	"state", "COMPLETED",
	"user_id", ARGV[3],
	"completed_at", ARGV[4]
)
redis.call(
	"HDEL",
	KEYS[1],
	"password_hash",
	"verify_claim_token",
	"verify_processing_at"
)

if redis.call("GET", KEYS[2]) == ARGV[1] then
	redis.call("DEL", KEYS[2])
end

return 1
`

const releaseVerificationLua = `
if redis.call("HGET", KEYS[1], "state") ~= "PROCESSING" then
	return 0
end

if redis.call("HGET", KEYS[1], "verify_claim_token") ~= ARGV[1] then
	return 0
end

redis.call("HSET", KEYS[1], "state", "PENDING")
redis.call(
	"HDEL",
	KEYS[1],
	"verify_claim_token",
	"verify_processing_at"
)

return 1
`

const prepareResendLua = `
if redis.call("EXISTS", KEYS[1]) == 0 then
	return {"NOT_FOUND", 0}
end

local state = redis.call("HGET", KEYS[1], "state")
if state == "COMPLETED" then
	return {"COMPLETED", 0}
end
if state == "PROCESSING" then
	return {"PROCESSING", 0}
end
if state == "LOCKED" then
	return {"LOCKED", 0}
end
if state == "EXPIRED" then
	return {"REGISTRATION_EXPIRED", 0}
end

local now = tonumber(ARGV[4])
local registration_expires_at = tonumber(
	redis.call("HGET", KEYS[1], "registration_expires_at")
)
if now >= registration_expires_at then
	redis.call("HSET", KEYS[1], "state", "EXPIRED")
	return {"REGISTRATION_EXPIRED", 0}
end

local generation = tonumber(
	redis.call("HGET", KEYS[1], "generation")
)
if generation ~= tonumber(ARGV[1]) then
	return {"CONFLICT", 0}
end

local attempts = tonumber(
	redis.call("HGET", KEYS[1], "attempts") or "0"
)
if attempts >= tonumber(ARGV[7]) then
	redis.call("HSET", KEYS[1], "state", "LOCKED")
	return {"LOCKED", 0}
end

local resend_count = tonumber(
	redis.call("HGET", KEYS[1], "resend_count") or "0"
)
if resend_count >= tonumber(ARGV[8]) then
	return {"LIMIT_REACHED", 0}
end

local resend_available_at = tonumber(
	redis.call("HGET", KEYS[1], "resend_available_at")
)
if now < resend_available_at then
	return {"COOLDOWN", resend_available_at - now}
end

redis.call(
	"HSET",
	KEYS[1],
	"otp_mac", ARGV[3],
	"generation", ARGV[2],
	"attempts", 0,
	"resend_count", resend_count + 1,
	"otp_expires_at", ARGV[5],
	"resend_available_at", ARGV[6],
	"delivery_status", "PROCESSING",
	"processing_started_at", ARGV[4]
)

return {"PREPARED", 0}
`

const markResendDeliveredLua = `
if tonumber(redis.call("HGET", KEYS[1], "generation")) ~= tonumber(ARGV[1]) then
	return 0
end

redis.call("HSET", KEYS[1], "delivery_status", "DELIVERED")
return 1
`

const rollbackResendLua = `
if tonumber(redis.call("HGET", KEYS[1], "generation")) ~= tonumber(ARGV[1]) then
	return 0
end

if redis.call("HGET", KEYS[1], "delivery_status") ~= "PROCESSING" then
	return 0
end

redis.call(
	"HSET",
	KEYS[1],
	"otp_mac", ARGV[2],
	"generation", ARGV[3],
	"attempts", ARGV[4],
	"resend_count", ARGV[5],
	"otp_expires_at", ARGV[6],
	"resend_available_at", ARGV[7],
	"delivery_status", ARGV[8],
	"processing_started_at", ARGV[9]
)

return 1
`

type registrationRepository struct {
	client *redis.Client

	createScript               *redis.Script
	markDeliveredScript        *redis.Script
	deleteScript               *redis.Script
	rateLimitScript            *redis.Script
	claimVerificationScript    *redis.Script
	completeVerificationScript *redis.Script
	releaseVerificationScript  *redis.Script
	prepareResendScript        *redis.Script
	markResendDeliveredScript  *redis.Script
	rollbackResendScript       *redis.Script
}

func NewRedisRegistrationRepository(
	client *redis.Client,
) IRegistrationRepository {
	return &registrationRepository{
		client: client,
		createScript: redis.NewScript(
			createRegistrationLua,
		),
		markDeliveredScript: redis.NewScript(
			markRegistrationDeliveredLua,
		),
		deleteScript: redis.NewScript(
			deletePendingRegistrationLua,
		),
		rateLimitScript: redis.NewScript(
			emailRateLimitLua,
		),
		claimVerificationScript: redis.NewScript(
			claimVerificationLua,
		),
		completeVerificationScript: redis.NewScript(
			completeVerificationLua,
		),
		releaseVerificationScript: redis.NewScript(
			releaseVerificationLua,
		),
		prepareResendScript: redis.NewScript(
			prepareResendLua,
		),
		markResendDeliveredScript: redis.NewScript(
			markResendDeliveredLua,
		),
		rollbackResendScript: redis.NewScript(
			rollbackResendLua,
		),
	}
}

func (repo *registrationRepository) AllowEmail(
	ctx context.Context,
	emailFingerprint string,
	limit int,
	window time.Duration,
) (domains.RateLimitResult, error) {
	key := "registration:email_rate:" + emailFingerprint

	values, err := repo.rateLimitScript.Run(
		ctx,
		repo.client,
		[]string{key},
		window.Milliseconds(),
	).Slice()
	if err != nil {
		return domains.RateLimitResult{}, fmt.Errorf(
			"apply registration email rate limit: %w",
			err,
		)
	}

	if len(values) != 2 {
		return domains.RateLimitResult{}, errors.New(
			"invalid Redis email rate-limit response",
		)
	}

	current, err := redisInteger(values[0])
	if err != nil {
		return domains.RateLimitResult{}, err
	}

	ttlMilliseconds, err := redisInteger(values[1])
	if err != nil {
		return domains.RateLimitResult{}, err
	}

	retryAfterSeconds := int((ttlMilliseconds + 999) / 1000)
	if retryAfterSeconds < 1 {
		retryAfterSeconds = 1
	}

	return domains.RateLimitResult{
		Allowed:           current <= int64(limit),
		RetryAfterSeconds: retryAfterSeconds,
	}, nil
}

func (repo *registrationRepository) CreatePending(
	ctx context.Context,
	challenge domains.RegistrationChallenge,
	emailFingerprint string,
	idempotencyFingerprint string,
	ttl time.Duration,
) (domains.CreateRegistrationResult, error) {
	challengeKey := registrationKey(challenge.VerificationID)
	emailKey := registrationEmailKey(emailFingerprint)
	idempotencyKey := registrationIdempotencyKey(
		idempotencyFingerprint,
	)

	values, err := repo.createScript.Run(
		ctx,
		repo.client,
		[]string{
			challengeKey,
			emailKey,
			idempotencyKey,
		},
		challenge.RequestFingerprint,
		challenge.VerificationID,
		int64(ttl/time.Second),
		challenge.Email,
		challenge.FullName,
		challenge.Phone,
		challenge.PasswordHash,
		challenge.OTPMAC,
		challenge.Generation,
		challenge.Attempts,
		challenge.ResendCount,
		challenge.OTPExpiresAt.Unix(),
		challenge.RegistrationExpiresAt.Unix(),
		challenge.ResendAvailableAt.Unix(),
		challenge.ProcessingStartedAt.Unix(),
		challenge.CreatedAt.Unix(),
	).Slice()
	if err != nil {
		return domains.CreateRegistrationResult{}, fmt.Errorf(
			"create registration challenge: %w",
			err,
		)
	}

	if len(values) != 2 {
		return domains.CreateRegistrationResult{}, errors.New(
			"invalid Redis registration response",
		)
	}

	status, ok := values[0].(string)
	if !ok {
		return domains.CreateRegistrationResult{}, errors.New(
			"invalid Redis registration status",
		)
	}

	verificationID, _ := values[1].(string)

	return domains.CreateRegistrationResult{
		Status:         domains.CreateRegistrationStatus(status),
		VerificationID: verificationID,
	}, nil
}

func (repo *registrationRepository) GetByID(
	ctx context.Context,
	verificationID string,
) (domains.RegistrationChallenge, error) {
	values, err := repo.client.HGetAll(
		ctx,
		registrationKey(verificationID),
	).Result()
	if err != nil {
		return domains.RegistrationChallenge{}, fmt.Errorf(
			"get registration challenge: %w",
			err,
		)
	}

	if len(values) == 0 {
		return domains.RegistrationChallenge{}, ErrRegistrationNotFound
	}

	return registrationChallengeFromRedis(values)
}

func (repo *registrationRepository) MarkDelivered(
	ctx context.Context,
	verificationID string,
	idempotencyFingerprint string,
) error {
	result, err := repo.markDeliveredScript.Run(
		ctx,
		repo.client,
		[]string{
			registrationKey(verificationID),
			registrationIdempotencyKey(idempotencyFingerprint),
		},
		verificationID,
	).Int64()
	if err != nil {
		return fmt.Errorf("mark registration delivered: %w", err)
	}

	if result != 1 {
		return ErrRegistrationNotFound
	}

	return nil
}

func (repo *registrationRepository) DeletePending(
	ctx context.Context,
	verificationID string,
	emailFingerprint string,
	idempotencyFingerprint string,
) error {
	_, err := repo.deleteScript.Run(
		ctx,
		repo.client,
		[]string{
			registrationKey(verificationID),
			registrationEmailKey(emailFingerprint),
			registrationIdempotencyKey(idempotencyFingerprint),
		},
		verificationID,
	).Result()
	if err != nil {
		return fmt.Errorf("delete pending registration: %w", err)
	}

	return nil
}

func (repo *registrationRepository) ClaimVerification(
	ctx context.Context,
	verificationID string,
	expectedGeneration int,
	candidateOTPMAC string,
	claimToken string,
	now time.Time,
	maxAttempts int,
	processingTTL time.Duration,
	deliveryProcessingTTL time.Duration,
) (domains.ClaimVerificationResult, error) {
	values, err := repo.claimVerificationScript.Run(
		ctx,
		repo.client,
		[]string{registrationKey(verificationID)},
		candidateOTPMAC,
		claimToken,
		now.Unix(),
		maxAttempts,
		int64(processingTTL/time.Second),
		int64(deliveryProcessingTTL/time.Second),
		expectedGeneration,
	).Slice()
	if err != nil {
		return domains.ClaimVerificationResult{}, fmt.Errorf(
			"claim registration verification: %w",
			err,
		)
	}

	if len(values) != 2 {
		return domains.ClaimVerificationResult{}, errors.New(
			"invalid Redis verification claim response",
		)
	}

	status, ok := values[0].(string)
	if !ok {
		return domains.ClaimVerificationResult{}, errors.New(
			"invalid Redis verification claim status",
		)
	}

	remaining, err := redisInteger(values[1])
	if err != nil {
		return domains.ClaimVerificationResult{}, err
	}

	return domains.ClaimVerificationResult{
		Status:            domains.ClaimVerificationStatus(status),
		AttemptsRemaining: int(remaining),
	}, nil
}

func (repo *registrationRepository) CompleteVerification(
	ctx context.Context,
	verificationID string,
	emailFingerprint string,
	claimToken string,
	userID string,
	completedAt time.Time,
) error {
	result, err := repo.completeVerificationScript.Run(
		ctx,
		repo.client,
		[]string{
			registrationKey(verificationID),
			registrationEmailKey(emailFingerprint),
		},
		verificationID,
		claimToken,
		userID,
		completedAt.Unix(),
	).Int64()
	if err != nil {
		return fmt.Errorf("complete registration verification: %w", err)
	}
	if result != 1 {
		return errors.New("registration verification claim was lost")
	}

	return nil
}

func (repo *registrationRepository) ReleaseVerification(
	ctx context.Context,
	verificationID string,
	claimToken string,
) error {
	_, err := repo.releaseVerificationScript.Run(
		ctx,
		repo.client,
		[]string{registrationKey(verificationID)},
		claimToken,
	).Result()
	if err != nil {
		return fmt.Errorf("release registration verification: %w", err)
	}

	return nil
}

func (repo *registrationRepository) PrepareResend(
	ctx context.Context,
	verificationID string,
	expectedGeneration int,
	newOTPMAC string,
	now time.Time,
	otpExpiresAt time.Time,
	resendAvailableAt time.Time,
	maxAttempts int,
	maxResends int,
) (domains.PrepareResendResult, error) {
	newGeneration := expectedGeneration + 1

	values, err := repo.prepareResendScript.Run(
		ctx,
		repo.client,
		[]string{registrationKey(verificationID)},
		expectedGeneration,
		newGeneration,
		newOTPMAC,
		now.Unix(),
		otpExpiresAt.Unix(),
		resendAvailableAt.Unix(),
		maxAttempts,
		maxResends,
	).Slice()
	if err != nil {
		return domains.PrepareResendResult{}, fmt.Errorf(
			"prepare registration OTP resend: %w",
			err,
		)
	}

	if len(values) != 2 {
		return domains.PrepareResendResult{}, errors.New(
			"invalid Redis resend response",
		)
	}

	status, ok := values[0].(string)
	if !ok {
		return domains.PrepareResendResult{}, errors.New(
			"invalid Redis resend status",
		)
	}

	retryAfter, err := redisInteger(values[1])
	if err != nil {
		return domains.PrepareResendResult{}, err
	}

	return domains.PrepareResendResult{
		Status:            domains.PrepareResendStatus(status),
		RetryAfterSeconds: int(retryAfter),
	}, nil
}

func (repo *registrationRepository) MarkResendDelivered(
	ctx context.Context,
	verificationID string,
	generation int,
) error {
	result, err := repo.markResendDeliveredScript.Run(
		ctx,
		repo.client,
		[]string{registrationKey(verificationID)},
		generation,
	).Int64()
	if err != nil {
		return fmt.Errorf("mark resent OTP delivered: %w", err)
	}
	if result != 1 {
		return errors.New("resent OTP generation changed")
	}

	return nil
}

func (repo *registrationRepository) RollbackResend(
	ctx context.Context,
	verificationID string,
	newGeneration int,
	previous domains.RegistrationChallenge,
) error {
	result, err := repo.rollbackResendScript.Run(
		ctx,
		repo.client,
		[]string{registrationKey(verificationID)},
		newGeneration,
		previous.OTPMAC,
		previous.Generation,
		previous.Attempts,
		previous.ResendCount,
		previous.OTPExpiresAt.Unix(),
		previous.ResendAvailableAt.Unix(),
		previous.DeliveryStatus,
		previous.ProcessingStartedAt.Unix(),
	).Int64()
	if err != nil {
		return fmt.Errorf("rollback registration OTP resend: %w", err)
	}
	if result != 1 {
		return errors.New("could not rollback resent OTP generation")
	}

	return nil
}

func registrationChallengeFromRedis(
	values map[string]string,
) (domains.RegistrationChallenge, error) {
	generation, err := strconv.Atoi(values["generation"])
	if err != nil {
		return domains.RegistrationChallenge{}, fmt.Errorf(
			"parse registration generation: %w",
			err,
		)
	}

	attempts, err := strconv.Atoi(values["attempts"])
	if err != nil {
		return domains.RegistrationChallenge{}, fmt.Errorf(
			"parse registration attempts: %w",
			err,
		)
	}

	resendCount, err := strconv.Atoi(values["resend_count"])
	if err != nil {
		return domains.RegistrationChallenge{}, fmt.Errorf(
			"parse registration resend count: %w",
			err,
		)
	}

	otpExpiresAt, err := unixTime(values["otp_expires_at"])
	if err != nil {
		return domains.RegistrationChallenge{}, err
	}

	registrationExpiresAt, err := unixTime(
		values["registration_expires_at"],
	)
	if err != nil {
		return domains.RegistrationChallenge{}, err
	}

	resendAvailableAt, err := unixTime(
		values["resend_available_at"],
	)
	if err != nil {
		return domains.RegistrationChallenge{}, err
	}

	processingStartedAt, err := unixTime(
		values["processing_started_at"],
	)
	if err != nil {
		return domains.RegistrationChallenge{}, err
	}

	createdAt, err := unixTime(values["created_at"])
	if err != nil {
		return domains.RegistrationChallenge{}, err
	}

	verifyProcessingAt, err := optionalUnixTime(
		values["verify_processing_at"],
	)
	if err != nil {
		return domains.RegistrationChallenge{}, err
	}

	completedAt, err := optionalUnixTime(values["completed_at"])
	if err != nil {
		return domains.RegistrationChallenge{}, err
	}

	return domains.RegistrationChallenge{
		VerificationID:        values["verification_id"],
		Email:                 values["email"],
		FullName:              values["full_name"],
		Phone:                 values["phone"],
		PasswordHash:          values["password_hash"],
		OTPMAC:                values["otp_mac"],
		RequestFingerprint:    values["request_fingerprint"],
		State:                 values["state"],
		DeliveryStatus:        values["delivery_status"],
		Generation:            generation,
		Attempts:              attempts,
		ResendCount:           resendCount,
		OTPExpiresAt:          otpExpiresAt,
		RegistrationExpiresAt: registrationExpiresAt,
		ResendAvailableAt:     resendAvailableAt,
		ProcessingStartedAt:   processingStartedAt,
		VerifyProcessingAt:    verifyProcessingAt,
		VerifyClaimToken:      values["verify_claim_token"],
		CompletedAt:           completedAt,
		UserID:                values["user_id"],
		CreatedAt:             createdAt,
	}, nil
}

func optionalUnixTime(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}

	return unixTime(value)
}

func unixTime(value string) (time.Time, error) {
	seconds, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return time.Time{}, fmt.Errorf(
			"parse Redis timestamp: %w",
			err,
		)
	}

	return time.Unix(seconds, 0).UTC(), nil
}

func redisInteger(value any) (int64, error) {
	switch typedValue := value.(type) {
	case int64:
		return typedValue, nil
	case string:
		result, err := strconv.ParseInt(typedValue, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("parse Redis integer: %w", err)
		}
		return result, nil
	default:
		return 0, fmt.Errorf(
			"unsupported Redis integer type %T",
			value,
		)
	}
}

func registrationKey(verificationID string) string {
	return "registration:challenge:" + verificationID
}

func registrationEmailKey(emailFingerprint string) string {
	return "registration:email:" + emailFingerprint
}

func registrationIdempotencyKey(
	idempotencyFingerprint string,
) string {
	return "registration:idempotency:" + idempotencyFingerprint
}
