package services

import (
	"app/internal/dto/request"
	"app/internal/dto/response"
	dbgen "app/internal/platform/database/sqlc"
	"app/internal/repositories"
	"app/internal/utils"
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

func (service *authService) Login(
	ctx context.Context,
	req request.LoginRequest,
	client ClientMetadata,
) (LoginResult, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))

	if err := validateEmail(email); err != nil {
		return LoginResult{}, validationError("email", err.Error())
	}

	passwordLength := len([]byte(req.Password))
	if passwordLength < 8 || passwordLength > 72 {
		return LoginResult{}, validationError(
			"password",
			"Mật khẩu phải có từ 8 đến 72 byte",
		)
	}

	emailFingerprint := service.tokenManager.
		LoginEmailFingerprint(email)

	rateResult, err := service.loginAttemptRepo.Allow(
		ctx,
		emailFingerprint,
		service.sessionConfig.LoginEmailLimit,
		service.sessionConfig.LoginEmailWindow,
	)
	if err != nil {
		return LoginResult{}, utils.WrapAppError(
			err,
			"SERVICE_UNAVAILABLE",
			"Authentication service is temporarily unavailable",
			http.StatusServiceUnavailable,
			nil,
		)
	}

	if !rateResult.Allowed {
		return LoginResult{}, utils.NewAppError(
			"RATE_LIMITED",
			"Too many login attempts",
			http.StatusTooManyRequests,
			map[string]any{
				"retry_after_seconds": rateResult.RetryAfterSeconds,
			},
		)
	}

	user, userErr := service.userRepo.GetUserByEmail(ctx, email)
	userFound := userErr == nil

	if userErr != nil &&
		!errors.Is(userErr, repositories.ErrUserNotFound) {
		return LoginResult{}, internalError(userErr)
	}

	passwordHash := service.dummyPasswordHash
	if userFound {
		passwordHash = user.PasswordHash
	}

	passwordMatches := bcrypt.CompareHashAndPassword(
		[]byte(passwordHash),
		[]byte(req.Password),
	) == nil

	if !userFound || !passwordMatches {
		return LoginResult{}, invalidCredentialsError()
	}

	if user.Status != dbgen.AccountStatusActive {
		return LoginResult{}, accountInactiveError()
	}

	userID, err := userIDFromDB(user)
	if err != nil {
		return LoginResult{}, internalError(err)
	}

	now := service.now().UTC()

	rawRefreshToken, err := service.tokenManager.GenerateRefreshToken()
	if err != nil {
		return LoginResult{}, internalError(err)
	}

	refreshTokenHash, err := service.tokenManager.HashRefreshToken(
		rawRefreshToken,
	)
	if err != nil {
		return LoginResult{}, internalError(err)
	}

	refreshExpiresAt := now.Add(service.sessionConfig.RefreshTTL)

	sessionUser, err := service.refreshRepo.CreateForLogin(
		ctx,
		repositories.CreateLoginSessionInput{
			UserID:    userID,
			FamilyID:  uuid.New(),
			TokenHash: refreshTokenHash,
			UserAgentHash: service.tokenManager.ClientFingerprint(
				"session-user-agent",
				client.UserAgent,
			),
			IPHash: service.tokenManager.ClientFingerprint(
				"session-ip",
				client.IP,
			),
			ExpiresAt: refreshExpiresAt,
		},
	)
	if errors.Is(err, repositories.ErrAccountInactive) {
		return LoginResult{}, accountInactiveError()
	}
	if err != nil {
		return LoginResult{}, internalError(err)
	}

	accessToken, accessExpiresAt, err :=
		service.tokenManager.IssueAccessToken(
			userID,
			string(sessionUser.Role),
			now,
		)
	if err != nil {
		return LoginResult{}, internalError(err)
	}

	service.resetLoginAttempts(ctx, emailFingerprint)

	return LoginResult{
		Response: response.LoginResponse{
			User: userResponse(sessionUser),
			AccessExpiresIn: int64(
				accessExpiresAt.Sub(now) / time.Second,
			),
		},
		Tokens: AuthSessionTokens{
			AccessToken:      accessToken,
			RefreshToken:     rawRefreshToken,
			AccessExpiresAt:  accessExpiresAt,
			RefreshExpiresAt: refreshExpiresAt,
		},
	}, nil
}

func (service *authService) Refresh(
	ctx context.Context,
	rawRefreshToken string,
	client ClientMetadata,
) (RefreshResult, error) {
	currentTokenHash, err := service.tokenManager.HashRefreshToken(
		rawRefreshToken,
	)
	if err != nil {
		return RefreshResult{}, invalidRefreshError()
	}

	newRawRefreshToken, err :=
		service.tokenManager.GenerateRefreshToken()
	if err != nil {
		return RefreshResult{}, internalError(err)
	}

	newTokenHash, err := service.tokenManager.HashRefreshToken(
		newRawRefreshToken,
	)
	if err != nil {
		return RefreshResult{}, internalError(err)
	}

	now := service.now().UTC()

	rotation, err := service.refreshRepo.Rotate(
		ctx,
		repositories.RotateRefreshSessionInput{
			CurrentTokenHash: currentTokenHash,
			NewTokenHash:     newTokenHash,
			UserAgentHash: service.tokenManager.ClientFingerprint(
				"session-user-agent",
				client.UserAgent,
			),
			IPHash: service.tokenManager.ClientFingerprint(
				"session-ip",
				client.IP,
			),
			Now: now,
		},
	)
	if err != nil {
		switch {
		case errors.Is(err, repositories.ErrRefreshSessionInvalid):
			return RefreshResult{}, invalidRefreshError()

		case errors.Is(err, repositories.ErrRefreshSessionExpired):
			return RefreshResult{}, utils.NewAppError(
				"AUTH_TOKEN_EXPIRED",
				"Refresh token has expired",
				http.StatusUnauthorized,
				nil,
			)

		case errors.Is(err, repositories.ErrRefreshSessionReused):
			return RefreshResult{}, utils.NewAppError(
				"AUTH_REFRESH_REUSED",
				"Refresh token reuse was detected",
				http.StatusUnauthorized,
				nil,
			)

		case errors.Is(err, repositories.ErrAccountInactive):
			return RefreshResult{}, accountInactiveError()

		default:
			return RefreshResult{}, internalError(err)
		}
	}

	userID, err := userIDFromDB(rotation.User)
	if err != nil {
		return RefreshResult{}, internalError(err)
	}

	accessToken, accessExpiresAt, err :=
		service.tokenManager.IssueAccessToken(
			userID,
			string(rotation.User.Role),
			now,
		)
	if err != nil {
		return RefreshResult{}, internalError(err)
	}

	return RefreshResult{
		Response: response.RefreshResponse{
			Refreshed: true,
			ExpiresIn: int64(
				accessExpiresAt.Sub(now) / time.Second,
			),
		},
		Tokens: AuthSessionTokens{
			AccessToken:      accessToken,
			RefreshToken:     newRawRefreshToken,
			AccessExpiresAt:  accessExpiresAt,
			RefreshExpiresAt: rotation.RefreshExpiresAt,
		},
	}, nil
}

func (service *authService) resetLoginAttempts(
	ctx context.Context,
	emailFingerprint string,
) {
	resetContext, cancel := context.WithTimeout(
		context.WithoutCancel(ctx),
		500*time.Millisecond,
	)
	defer cancel()

	if err := service.loginAttemptRepo.Reset(
		resetContext,
		emailFingerprint,
	); err != nil {
		service.logger.Warn().
			Err(err).
			Msg("failed to reset login email rate limit")
	}
}

func userIDFromDB(user dbgen.User) (uuid.UUID, error) {
	if !user.ID.Valid {
		return uuid.Nil, errors.New("user ID is null")
	}

	return uuid.UUID(user.ID.Bytes), nil
}

func invalidCredentialsError() *utils.AppError {
	return utils.NewAppError(
		"AUTH_INVALID_CREDENTIALS",
		"Email or password is incorrect",
		http.StatusUnauthorized,
		nil,
	)
}

func invalidRefreshError() *utils.AppError {
	return utils.NewAppError(
		"AUTH_REFRESH_INVALID",
		"Refresh token is invalid",
		http.StatusUnauthorized,
		nil,
	)
}

func accountInactiveError() *utils.AppError {
	return utils.NewAppError(
		"ACCOUNT_INACTIVE",
		"Account is inactive",
		http.StatusForbidden,
		nil,
	)
}
