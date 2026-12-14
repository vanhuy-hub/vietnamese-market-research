package modules

import (
	"app/internal/config"
	"app/internal/handlers"
	"app/internal/middlewares"
	platformemail "app/internal/platform/email"
	"app/internal/repositories"
	"app/internal/routes"
	"app/internal/security"
	"app/internal/services"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"
)

type AuthModule struct {
	router  routes.Router
	handler *handlers.AuthHandler
	service services.IAuthService
	tokenManager *security.TokenManager
}

func NewAuthModule(
	databasePool *pgxpool.Pool,
	redisClient *redis.Client,
	mailSender *platformemail.MailtrapSender,
	cfg config.Config,
	appLogger zerolog.Logger,
	registerRateLimiter *middlewares.RateLimitingMiddleware,
	verifyRateLimiter *middlewares.RateLimitingMiddleware,
	resendRateLimiter *middlewares.RateLimitingMiddleware,
	loginRateLimiter *middlewares.RateLimitingMiddleware,
	refreshRateLimiter *middlewares.RateLimitingMiddleware,
) (*AuthModule, error) {
	registrationSecurity, err := security.NewRegistrationSecurity(
		cfg.Registration.OTPHMACSecret,
		cfg.Registration.BCryptCost,
	)
	if err != nil {
		return nil, fmt.Errorf(
			"create registration security: %w",
			err,
		)
	}

	tokenManager, err := security.NewTokenManager(
		cfg.Auth.JWTSecret,
		cfg.Auth.SessionFingerprintSecret,
		cfg.Auth.JWTIssuer,
		cfg.Auth.JWTAudience,
		cfg.Auth.AccessTTL,
	)
	if err != nil {
		return nil, fmt.Errorf("create token manager: %w", err)
	}

	dummyPasswordHash, err := registrationSecurity.HashPassword(
		"dummy-password-used-only-for-timing-123",
	)
	if err != nil {
		return nil, fmt.Errorf("create dummy password hash: %w", err)
	}

	refreshRepository := repositories.
		NewSQLCRefreshSessionRepository(databasePool)

	loginAttemptRepository := repositories.
		NewRedisLoginAttemptRepository(redisClient)

	userRepository := repositories.NewSQLCUserRepository(
		databasePool,
	)
	registrationRepository := repositories.
		NewRedisRegistrationRepository(redisClient)

	authService := services.NewAuthService(
		userRepository,
		registrationRepository,
		refreshRepository,
		loginAttemptRepository,
		registrationSecurity,
		tokenManager,
		mailSender,
		services.RegistrationServiceConfig{
			TTL:                   cfg.Registration.TTL,
			OTPTTL:                cfg.Registration.OTPTTL,
			ResendCooldown:        cfg.Registration.ResendCooldown,
			EmailRateLimit:        cfg.Registration.EmailRateLimit,
			EmailRateWindow:       cfg.Registration.EmailRateWindow,
			MailTimeout:           cfg.Registration.MailTimeout,
			MaxOTPAttempts:        cfg.Registration.MaxOTPAttempts,
			MaxResends:            cfg.Registration.MaxResends,
			VerifyProcessingTTL:   cfg.Registration.VerifyProcessingTTL,
			DeliveryProcessingTTL: cfg.Registration.DeliveryProcessingTTL,
		},
		services.AuthSessionServiceConfig{
			RefreshTTL:       cfg.Auth.RefreshTTL,
			LoginEmailLimit:  cfg.Auth.LoginEmailLimit,
			LoginEmailWindow: cfg.Auth.LoginEmailWindow,
		},
		dummyPasswordHash,
		appLogger,
	)

	authHandler := handlers.NewAuthHandler(
		authService,
		handlers.AuthCookieConfig{
			Secure: cfg.Auth.CookieSecure,
			Domain: cfg.Auth.CookieDomain,
		},
	)

	authRouter := routes.NewAuthRouter(
		authHandler,
		registerRateLimiter,
		verifyRateLimiter,
		resendRateLimiter,
		loginRateLimiter,
		refreshRateLimiter,
	)

	return &AuthModule{
		router:  authRouter,
		handler: authHandler,
		service: authService,
		tokenManager: tokenManager,
	}, nil
}

func (module *AuthModule) Router() routes.Router {
	return module.router
}

func (module *AuthModule) TokenManager() *security.TokenManager {
	return module.tokenManager
}
