package services

import (
	"app/internal/domains"
	"app/internal/dto/request"
	"app/internal/dto/response"
	dbgen "app/internal/platform/database/sqlc"
	"app/internal/repositories"
	"app/internal/security"
	"app/internal/utils"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/rs/zerolog"
)

var e164PhonePattern = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)
var otpPattern = regexp.MustCompile(`^[0-9]{6}$`)

type RegistrationServiceConfig struct {
	TTL                   time.Duration
	OTPTTL                time.Duration
	ResendCooldown        time.Duration
	EmailRateLimit        int
	EmailRateWindow       time.Duration
	MailTimeout           time.Duration
	MaxOTPAttempts        int
	MaxResends            int
	VerifyProcessingTTL   time.Duration
	DeliveryProcessingTTL time.Duration
}

type AuthSessionServiceConfig struct {
	RefreshTTL       time.Duration
	LoginEmailLimit  int
	LoginEmailWindow time.Duration
}

type authService struct {
	userRepo         repositories.IUserRepository
	registrationRepo repositories.IRegistrationRepository
	refreshRepo      repositories.IRefreshSessionRepository
	loginAttemptRepo repositories.ILoginAttemptRepository

	security     *security.RegistrationSecurity
	tokenManager *security.TokenManager
	mailer       RegistrationMailer

	config        RegistrationServiceConfig
	sessionConfig AuthSessionServiceConfig

	dummyPasswordHash string
	logger            zerolog.Logger
	now               func() time.Time
}

func NewAuthService(
	userRepo repositories.IUserRepository,
	registrationRepo repositories.IRegistrationRepository,
	refreshRepo repositories.IRefreshSessionRepository,
	loginAttemptRepo repositories.ILoginAttemptRepository,
	registrationSecurity *security.RegistrationSecurity,
	tokenManager *security.TokenManager,
	mailer RegistrationMailer,
	config RegistrationServiceConfig,
	sessionConfig AuthSessionServiceConfig,
	dummyPasswordHash string,
	appLogger zerolog.Logger,
) IAuthService {
	return &authService{
		userRepo:          userRepo,
		registrationRepo:  registrationRepo,
		refreshRepo:       refreshRepo,
		loginAttemptRepo:  loginAttemptRepo,
		security:          registrationSecurity,
		tokenManager:      tokenManager,
		mailer:            mailer,
		config:            config,
		sessionConfig:     sessionConfig,
		dummyPasswordHash: dummyPasswordHash,
		logger: appLogger.With().
			Str("component", "auth_service").
			Logger(),
		now: time.Now,
	}
}


func (service *authService) Register(
	ctx context.Context,
	req request.RegisterRequest,
) (response.RegistrationResponse, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))
	fullName := strings.Join(strings.Fields(req.FullName), " ")
	password := req.Password

	phone, err := normalizePhone(req.Phone)
	if err != nil {
		return response.RegistrationResponse{}, validationError(
			"phone",
			err.Error(),
		)
	}

	if err := validateEmail(email); err != nil {
		return response.RegistrationResponse{}, validationError(
			"email",
			err.Error(),
		)
	}

	if err := validateFullName(fullName); err != nil {
		return response.RegistrationResponse{}, validationError(
			"full_name",
			err.Error(),
		)
	}

	if err := validatePassword(password); err != nil {
		return response.RegistrationResponse{}, validationError(
			"password",
			err.Error(),
		)
	}

	emailFingerprint := service.security.EmailFingerprint(email)

	rateResult, err := service.registrationRepo.AllowEmail(
		ctx,
		emailFingerprint,
		service.config.EmailRateLimit,
		service.config.EmailRateWindow,
	)
	if err != nil {
		return response.RegistrationResponse{}, internalError(err)
	}

	if !rateResult.Allowed {
		return response.RegistrationResponse{}, utils.NewAppError(
			"RATE_LIMITED",
			"Too many registration requests",
			http.StatusTooManyRequests,
			map[string]any{
				"retry_after_seconds": rateResult.RetryAfterSeconds,
			},
		)
	}

	emailExists, err := service.userRepo.ExistsByEmail(ctx, email)
	if err != nil {
		return response.RegistrationResponse{}, internalError(err)
	}

	if emailExists {
		return response.RegistrationResponse{}, utils.NewAppError(
			"EMAIL_ALREADY_EXISTS",
			"Email already exists",
			http.StatusConflict,
			map[string][]string{
				"email": {"Email đã tồn tại"},
			},
		)
	}

	if phone != "" {
		phoneExists, err := service.userRepo.ExistsByPhone(
			ctx,
			phone,
		)
		if err != nil {
			return response.RegistrationResponse{}, internalError(err)
		}

		if phoneExists {
			return response.RegistrationResponse{}, utils.NewAppError(
				"PHONE_ALREADY_EXISTS",
				"Phone number already exists",
				http.StatusConflict,
				map[string][]string{
					"phone": {"Số điện thoại đã tồn tại"},
				},
			)
		}
	}

	passwordHash, err := service.security.HashPassword(password)
	if err != nil {
		return response.RegistrationResponse{}, internalError(err)
	}

	otp, err := service.security.GenerateOTP()
	if err != nil {
		return response.RegistrationResponse{}, internalError(err)
	}

	requestFingerprint, err := service.security.RequestFingerprint(
		email,
		fullName,
		phone,
		password,
	)
	if err != nil {
		return response.RegistrationResponse{}, internalError(err)
	}

	verificationID := uuid.NewString()
	generation := 1
	now := service.now().UTC()

	idempotencyFingerprint := service.security.
		IdempotencyFingerprint(req.IdempotencyKey)

	challenge := domains.RegistrationChallenge{
		VerificationID: verificationID,
		Email:          email,
		FullName:       fullName,
		Phone:          phone,
		PasswordHash:   passwordHash,
		OTPMAC: service.security.OTPMAC(
			verificationID,
			generation,
			otp,
		),
		RequestFingerprint:    requestFingerprint,
		State:                 domains.RegistrationStatePending,
		DeliveryStatus:        domains.DeliveryStatusProcessing,
		Generation:            generation,
		Attempts:              0,
		ResendCount:           0,
		OTPExpiresAt:          now.Add(service.config.OTPTTL),
		RegistrationExpiresAt: now.Add(service.config.TTL),
		ResendAvailableAt:     now.Add(service.config.ResendCooldown),
		ProcessingStartedAt:   now,
		CreatedAt:             now,
	}

	createResult, err := service.registrationRepo.CreatePending(
		ctx,
		challenge,
		emailFingerprint,
		idempotencyFingerprint,
		service.config.TTL,
	)
	if err != nil {
		return response.RegistrationResponse{}, internalError(err)
	}

	switch createResult.Status {
	case domains.CreateRegistrationReplay:
		existingChallenge, err := service.registrationRepo.GetByID(
			ctx,
			createResult.VerificationID,
		)
		if err != nil {
			return response.RegistrationResponse{}, internalError(err)
		}

		return registrationResponse(existingChallenge), nil

	case domains.CreateRegistrationProcessing:
		return response.RegistrationResponse{}, utils.NewAppError(
			"REGISTRATION_PENDING",
			"Registration request is being processed",
			http.StatusConflict,
			nil,
		)

	case domains.CreateRegistrationEmailPending:
		return response.RegistrationResponse{}, utils.NewAppError(
			"REGISTRATION_PENDING",
			"A registration for this email is already pending",
			http.StatusConflict,
			nil,
		)

	case domains.CreateRegistrationIdempotencyConflict:
		return response.RegistrationResponse{}, utils.NewAppError(
			"IDEMPOTENCY_CONFLICT",
			"Idempotency-Key was used with different request data",
			http.StatusConflict,
			nil,
		)

	case domains.CreateRegistrationCreated:
	default:
		return response.RegistrationResponse{}, internalError(
			errors.New("unsupported registration create status"),
		)
	}

	mailContext, cancel := context.WithTimeout(
		ctx,
		service.config.MailTimeout,
	)
	defer cancel()

	if err := service.mailer.SendRegistrationOTP(
		mailContext,
		email,
		fullName,
		otp,
		service.config.OTPTTL,
	); err != nil {
		service.deleteFailedChallenge(
			ctx,
			verificationID,
			emailFingerprint,
			idempotencyFingerprint,
		)

		service.logger.Warn().
			Err(err).
			Str("verification_id", verificationID).
			Msg("registration OTP delivery failed")

		return response.RegistrationResponse{}, utils.NewAppError(
			"EMAIL_DELIVERY_UNAVAILABLE",
			"Unable to send verification email",
			http.StatusServiceUnavailable,
			nil,
		)
	}

	stateContext, stateCancel := context.WithTimeout(
		context.WithoutCancel(ctx),
		2*time.Second,
	)
	defer stateCancel()

	if err := service.registrationRepo.MarkDelivered(
		stateContext,
		verificationID,
		idempotencyFingerprint,
	); err != nil {
		service.logger.Error().
			Err(err).
			Str("verification_id", verificationID).
			Msg("OTP sent but registration delivery state could not be persisted")

		return response.RegistrationResponse{}, utils.NewAppError(
			"REGISTRATION_TEMPORARILY_UNAVAILABLE",
			"Registration state could not be completed",
			http.StatusServiceUnavailable,
			nil,
		)
	}

	return registrationResponse(challenge), nil
}

func (service *authService) deleteFailedChallenge(
	ctx context.Context,
	verificationID string,
	emailFingerprint string,
	idempotencyFingerprint string,
) {
	cleanupContext, cancel := context.WithTimeout(
		context.WithoutCancel(ctx),
		2*time.Second,
	)
	defer cancel()

	if err := service.registrationRepo.DeletePending(
		cleanupContext,
		verificationID,
		emailFingerprint,
		idempotencyFingerprint,
	); err != nil {
		service.logger.Error().
			Err(err).
			Str("verification_id", verificationID).
			Msg("failed to delete registration after email failure")
	}
}

func (service *authService) VerifyRegistration(
	ctx context.Context,
	req request.VerifyRegistrationRequest,
) (response.VerifyRegistrationResponse, error) {
	verificationID := strings.TrimSpace(req.VerificationID)
	otp := strings.TrimSpace(req.OTP)

	if _, err := uuid.Parse(verificationID); err != nil {
		return response.VerifyRegistrationResponse{}, validationError(
			"verification_id",
			"Verification ID không hợp lệ",
		)
	}
	if !otpPattern.MatchString(otp) {
		return response.VerifyRegistrationResponse{}, validationError(
			"otp",
			"OTP phải gồm đúng 6 chữ số",
		)
	}

	challenge, err := service.registrationRepo.GetByID(ctx, verificationID)
	if errors.Is(err, repositories.ErrRegistrationNotFound) {
		return response.VerifyRegistrationResponse{}, utils.NewAppError(
			"REGISTRATION_NOT_FOUND",
			"Registration was not found",
			http.StatusNotFound,
			nil,
		)
	}
	if err != nil {
		return response.VerifyRegistrationResponse{}, internalError(err)
	}

	candidateOTPMAC := service.security.OTPMAC(
		verificationID,
		challenge.Generation,
		otp,
	)
	claimToken := uuid.NewString()

	claimResult, err := service.registrationRepo.ClaimVerification(
		ctx,
		verificationID,
		challenge.Generation,
		candidateOTPMAC,
		claimToken,
		service.now().UTC(),
		service.config.MaxOTPAttempts,
		service.config.VerifyProcessingTTL,
		service.config.DeliveryProcessingTTL,
	)
	if err != nil {
		return response.VerifyRegistrationResponse{}, internalError(err)
	}

	switch claimResult.Status {
	case domains.ClaimVerificationNotFound:
		return response.VerifyRegistrationResponse{}, utils.NewAppError(
			"REGISTRATION_NOT_FOUND",
			"Registration was not found",
			http.StatusNotFound,
			nil,
		)
	case domains.ClaimVerificationNotReady:
		return response.VerifyRegistrationResponse{}, utils.NewAppError(
			"REGISTRATION_NOT_READY",
			"Verification email is still being processed",
			http.StatusConflict,
			nil,
		)
	case domains.ClaimVerificationProcessing:
		return response.VerifyRegistrationResponse{}, utils.NewAppError(
			"REGISTRATION_PROCESSING",
			"Registration verification is already processing",
			http.StatusConflict,
			nil,
		)
	case domains.ClaimVerificationInvalidOTP:
		return response.VerifyRegistrationResponse{}, utils.NewAppError(
			"OTP_INVALID",
			"OTP is invalid",
			http.StatusUnprocessableEntity,
			map[string]any{
				"attempts_remaining": claimResult.AttemptsRemaining,
			},
		)
	case domains.ClaimVerificationOTPExpired:
		return response.VerifyRegistrationResponse{}, utils.NewAppError(
			"OTP_EXPIRED",
			"OTP has expired",
			http.StatusGone,
			nil,
		)
	case domains.ClaimVerificationRegistrationExpired:
		return response.VerifyRegistrationResponse{}, utils.NewAppError(
			"REGISTRATION_EXPIRED",
			"Registration has expired",
			http.StatusGone,
			nil,
		)
	case domains.ClaimVerificationLocked:
		return response.VerifyRegistrationResponse{}, utils.NewAppError(
			"OTP_LOCKED",
			"Too many invalid OTP attempts",
			http.StatusLocked,
			nil,
		)
	case domains.ClaimVerificationConflict:
		return response.VerifyRegistrationResponse{}, utils.NewAppError(
			"REGISTRATION_CONFLICT",
			"Registration changed; retry the request",
			http.StatusConflict,
			nil,
		)
	case domains.ClaimVerificationCompleted:
		return service.completedRegistrationResponse(ctx, verificationID)
	case domains.ClaimVerificationClaimed:
	default:
		return response.VerifyRegistrationResponse{}, internalError(
			fmt.Errorf("unsupported verification claim status %q", claimResult.Status),
		)
	}

	challenge, err = service.registrationRepo.GetByID(ctx, verificationID)
	if err != nil {
		service.releaseVerification(ctx, verificationID, claimToken)
		return response.VerifyRegistrationResponse{}, internalError(err)
	}

	registrationUUID, err := uuid.Parse(verificationID)
	if err != nil {
		service.releaseVerification(ctx, verificationID, claimToken)
		return response.VerifyRegistrationResponse{}, internalError(err)
	}

	user, err := service.userRepo.GetUserByRegistrationID(
		ctx,
		registrationUUID,
	)
	if errors.Is(err, repositories.ErrUserNotFound) {
		user, err = service.userRepo.CreateVerifiedUser(
			ctx,
			registrationUUID,
			challenge.Email,
			challenge.PasswordHash,
			challenge.FullName,
			challenge.Phone,
		)
	}

	if errors.Is(err, repositories.ErrRegistrationUserExists) {
		user, err = service.userRepo.GetUserByRegistrationID(
			ctx,
			registrationUUID,
		)
	}

	if errors.Is(err, repositories.ErrUserEmailExists) {
		service.releaseVerification(ctx, verificationID, claimToken)
		return response.VerifyRegistrationResponse{}, utils.NewAppError(
			"EMAIL_ALREADY_EXISTS",
			"Email already exists",
			http.StatusConflict,
			map[string][]string{"email": {"Email đã tồn tại"}},
		)
	}
	if errors.Is(err, repositories.ErrUserPhoneExists) {
		service.releaseVerification(ctx, verificationID, claimToken)
		return response.VerifyRegistrationResponse{}, utils.NewAppError(
			"PHONE_ALREADY_EXISTS",
			"Phone number already exists",
			http.StatusConflict,
			map[string][]string{"phone": {"Số điện thoại đã tồn tại"}},
		)
	}
	if err != nil {
		service.releaseVerification(ctx, verificationID, claimToken)
		return response.VerifyRegistrationResponse{}, internalError(err)
	}

	if err := service.completeVerification(
		ctx,
		challenge,
		claimToken,
		userResponse(user),
	); err != nil {
		return response.VerifyRegistrationResponse{}, err
	}

	return response.VerifyRegistrationResponse{
		User:       userResponse(user),
		NextAction: "LOGIN",
	}, nil
}

func (service *authService) ResendRegistrationOTP(
	ctx context.Context,
	req request.ResendRegistrationOTPRequest,
) (response.ResendRegistrationOTPResponse, error) {
	verificationID := strings.TrimSpace(req.VerificationID)
	if _, err := uuid.Parse(verificationID); err != nil {
		return response.ResendRegistrationOTPResponse{}, validationError(
			"verification_id",
			"Verification ID không hợp lệ",
		)
	}

	previous, err := service.registrationRepo.GetByID(ctx, verificationID)
	if errors.Is(err, repositories.ErrRegistrationNotFound) {
		return response.ResendRegistrationOTPResponse{}, utils.NewAppError(
			"REGISTRATION_NOT_FOUND",
			"Registration was not found",
			http.StatusNotFound,
			nil,
		)
	}
	if err != nil {
		return response.ResendRegistrationOTPResponse{}, internalError(err)
	}

	otp, err := service.security.GenerateOTP()
	if err != nil {
		return response.ResendRegistrationOTPResponse{}, internalError(err)
	}

	newGeneration := previous.Generation + 1
	newOTPMAC := service.security.OTPMAC(
		verificationID,
		newGeneration,
		otp,
	)
	now := service.now().UTC()
	otpExpiresAt := now.Add(service.config.OTPTTL)
	resendAvailableAt := now.Add(service.config.ResendCooldown)

	prepareResult, err := service.registrationRepo.PrepareResend(
		ctx,
		verificationID,
		previous.Generation,
		newOTPMAC,
		now,
		otpExpiresAt,
		resendAvailableAt,
		service.config.MaxOTPAttempts,
		service.config.MaxResends,
	)
	if err != nil {
		return response.ResendRegistrationOTPResponse{}, internalError(err)
	}

	if appErr := resendPreparationError(prepareResult); appErr != nil {
		return response.ResendRegistrationOTPResponse{}, appErr
	}

	mailContext, cancel := context.WithTimeout(
		ctx,
		service.config.MailTimeout,
	)
	defer cancel()

	if err := service.mailer.SendRegistrationOTP(
		mailContext,
		previous.Email,
		previous.FullName,
		otp,
		service.config.OTPTTL,
	); err != nil {
		service.rollbackResend(ctx, verificationID, newGeneration, previous)
		service.logger.Warn().
			Err(err).
			Str("verification_id", verificationID).
			Int("generation", newGeneration).
			Msg("resent registration OTP delivery failed")

		return response.ResendRegistrationOTPResponse{}, utils.NewAppError(
			"EMAIL_DELIVERY_UNAVAILABLE",
			"Unable to send verification email",
			http.StatusServiceUnavailable,
			nil,
		)
	}

	stateContext, stateCancel := context.WithTimeout(
		context.WithoutCancel(ctx),
		2*time.Second,
	)
	defer stateCancel()

	if err := service.registrationRepo.MarkResendDelivered(
		stateContext,
		verificationID,
		newGeneration,
	); err != nil {
		service.logger.Error().
			Err(err).
			Str("verification_id", verificationID).
			Int("generation", newGeneration).
			Msg("resent OTP sent but delivery state was not persisted")

		return response.ResendRegistrationOTPResponse{}, utils.NewAppError(
			"REGISTRATION_TEMPORARILY_UNAVAILABLE",
			"Registration state could not be completed",
			http.StatusServiceUnavailable,
			nil,
		)
	}

	return response.ResendRegistrationOTPResponse{
		VerificationID:    verificationID,
		Generation:        newGeneration,
		OTPExpiresAt:      otpExpiresAt,
		ResendAvailableAt: resendAvailableAt,
	}, nil
}

func (service *authService) completedRegistrationResponse(
	ctx context.Context,
	verificationID string,
) (response.VerifyRegistrationResponse, error) {
	registrationUUID, err := uuid.Parse(verificationID)
	if err != nil {
		return response.VerifyRegistrationResponse{}, internalError(err)
	}

	user, err := service.userRepo.GetUserByRegistrationID(
		ctx,
		registrationUUID,
	)
	if err != nil {
		return response.VerifyRegistrationResponse{}, internalError(err)
	}

	return response.VerifyRegistrationResponse{
		User:       userResponse(user),
		NextAction: "LOGIN",
	}, nil
}

func (service *authService) completeVerification(
	ctx context.Context,
	challenge domains.RegistrationChallenge,
	claimToken string,
	user response.UserResponse,
) error {
	completeContext, cancel := context.WithTimeout(
		context.WithoutCancel(ctx),
		3*time.Second,
	)
	defer cancel()

	err := service.registrationRepo.CompleteVerification(
		completeContext,
		challenge.VerificationID,
		service.security.EmailFingerprint(challenge.Email),
		claimToken,
		user.ID,
		service.now().UTC(),
	)
	if err != nil {
		service.logger.Error().
			Err(err).
			Str("verification_id", challenge.VerificationID).
			Str("user_id", user.ID).
			Msg("user committed but Redis registration was not completed")

		return utils.NewAppError(
			"REGISTRATION_TEMPORARILY_UNAVAILABLE",
			"Registration was created but could not be finalized",
			http.StatusServiceUnavailable,
			nil,
		)
	}

	return nil
}

func (service *authService) releaseVerification(
	ctx context.Context,
	verificationID string,
	claimToken string,
) {
	releaseContext, cancel := context.WithTimeout(
		context.WithoutCancel(ctx),
		2*time.Second,
	)
	defer cancel()

	if err := service.registrationRepo.ReleaseVerification(
		releaseContext,
		verificationID,
		claimToken,
	); err != nil {
		service.logger.Error().
			Err(err).
			Str("verification_id", verificationID).
			Msg("failed to release registration verification claim")
	}
}

func (service *authService) rollbackResend(
	ctx context.Context,
	verificationID string,
	newGeneration int,
	previous domains.RegistrationChallenge,
) {
	rollbackContext, cancel := context.WithTimeout(
		context.WithoutCancel(ctx),
		2*time.Second,
	)
	defer cancel()

	if err := service.registrationRepo.RollbackResend(
		rollbackContext,
		verificationID,
		newGeneration,
		previous,
	); err != nil {
		service.logger.Error().
			Err(err).
			Str("verification_id", verificationID).
			Int("generation", newGeneration).
			Msg("failed to rollback registration OTP resend")
	}
}

func resendPreparationError(
	result domains.PrepareResendResult,
) *utils.AppError {
	switch result.Status {
	case domains.PrepareResendPrepared:
		return nil
	case domains.PrepareResendNotFound:
		return utils.NewAppError(
			"REGISTRATION_NOT_FOUND",
			"Registration was not found",
			http.StatusNotFound,
			nil,
		)
	case domains.PrepareResendNotReady:
		return utils.NewAppError(
			"REGISTRATION_NOT_READY",
			"Registration is not ready",
			http.StatusConflict,
			nil,
		)
	case domains.PrepareResendProcessing:
		return utils.NewAppError(
			"REGISTRATION_PROCESSING",
			"Registration verification is processing",
			http.StatusConflict,
			nil,
		)
	case domains.PrepareResendCompleted:
		return utils.NewAppError(
			"REGISTRATION_COMPLETED",
			"Registration is already completed",
			http.StatusConflict,
			nil,
		)
	case domains.PrepareResendLocked:
		return utils.NewAppError(
			"OTP_LOCKED",
			"Registration is locked",
			http.StatusLocked,
			nil,
		)
	case domains.PrepareResendRegistrationExpired:
		return utils.NewAppError(
			"REGISTRATION_EXPIRED",
			"Registration has expired",
			http.StatusGone,
			nil,
		)
	case domains.PrepareResendCooldown:
		return utils.NewAppError(
			"RESEND_COOLDOWN",
			"Please wait before requesting another OTP",
			http.StatusTooManyRequests,
			map[string]any{
				"retry_after_seconds": result.RetryAfterSeconds,
			},
		)
	case domains.PrepareResendLimitReached:
		return utils.NewAppError(
			"RESEND_LIMIT_REACHED",
			"OTP resend limit has been reached",
			http.StatusTooManyRequests,
			nil,
		)
	case domains.PrepareResendConflict:
		return utils.NewAppError(
			"REGISTRATION_CONFLICT",
			"Registration changed; retry the request",
			http.StatusConflict,
			nil,
		)
	default:
		return utils.WrapAppError(
			fmt.Errorf("unsupported resend status %q", result.Status),
			"INTERNAL_ERROR",
			"Internal server error",
			http.StatusInternalServerError,
			nil,
		)
	}
}

func userResponse(user dbgen.User) response.UserResponse {
	userID := ""
	if user.ID.Valid {
		userID = uuid.UUID(user.ID.Bytes).String()
	}

	return response.UserResponse{
		ID:       userID,
		FullName: user.FullName,
		Email:    user.Email,
		Phone:    user.Phone,
		Role:     strings.ToUpper(string(user.Role)),
		Status:   strings.ToUpper(string(user.Status)),
	}
}

func registrationResponse(
	challenge domains.RegistrationChallenge,
) response.RegistrationResponse {
	return response.RegistrationResponse{
		VerificationID:        challenge.VerificationID,
		OTPExpiresAt:          challenge.OTPExpiresAt,
		RegistrationExpiresAt: challenge.RegistrationExpiresAt,
		ResendAvailableAt:     challenge.ResendAvailableAt,
	}
}

func validateEmail(email string) error {
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email {
		return errors.New("Email không hợp lệ")
	}

	return nil
}

func validateFullName(fullName string) error {
	length := utf8.RuneCountInString(fullName)
	if length < 2 || length > 120 {
		return errors.New("Họ tên phải có từ 2 đến 120 ký tự")
	}

	return nil
}

func validatePassword(password string) error {
	if len([]byte(password)) > 72 {
		return errors.New("Mật khẩu không được vượt quá 72 byte")
	}

	if utf8.RuneCountInString(password) < 8 {
		return errors.New("Mật khẩu phải có ít nhất 8 ký tự")
	}

	hasLetter := false
	hasDigit := false

	for _, character := range password {
		hasLetter = hasLetter || unicode.IsLetter(character)
		hasDigit = hasDigit || unicode.IsDigit(character)
	}

	if !hasLetter || !hasDigit {
		return errors.New("Mật khẩu phải chứa chữ và số")
	}

	return nil
}

func normalizePhone(phone *string) (string, error) {
	if phone == nil || strings.TrimSpace(*phone) == "" {
		return "", nil
	}

	value := strings.NewReplacer(
		" ", "",
		"-", "",
		".", "",
		"(", "",
		")", "",
	).Replace(strings.TrimSpace(*phone))

	switch {
	case strings.HasPrefix(value, "+"):
	case strings.HasPrefix(value, "84"):
		value = "+" + value
	case strings.HasPrefix(value, "0"):
		value = "+84" + strings.TrimPrefix(value, "0")
	default:
		return "", errors.New("Số điện thoại không hợp lệ")
	}

	if !e164PhonePattern.MatchString(value) {
		return "", errors.New("Số điện thoại không hợp lệ")
	}

	return value, nil
}

func validationError(
	field string,
	message string,
) *utils.AppError {
	return utils.NewAppError(
		"VALIDATION_ERROR",
		"Invalid request data",
		http.StatusUnprocessableEntity,
		map[string][]string{
			field: {message},
		},
	)
}

func internalError(err error) *utils.AppError {
	return utils.WrapAppError(
		err,
		"INTERNAL_ERROR",
		"Internal server error",
		http.StatusInternalServerError,
		nil,
	)
}
