package config

import (
	"app/internal/utils"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type AuthConfig struct {
	JWTSecret                string
	JWTIssuer                string
	JWTAudience              string
	SessionFingerprintSecret string

	AccessTTL  time.Duration
	RefreshTTL time.Duration

	CookieSecure bool
	CookieDomain string

	LoginEmailLimit  int
	LoginEmailWindow time.Duration

	LoginIPRefillInterval   time.Duration
	LoginIPBurst            int
	RefreshIPRefillInterval time.Duration
	RefreshIPBurst          int
}

type RegistrationConfig struct {
	TTL                    time.Duration
	OTPTTL                 time.Duration
	ResendCooldown         time.Duration
	BCryptCost             int
	OTPHMACSecret          string
	EmailRateLimit         int
	EmailRateWindow        time.Duration
	IPRefillInterval       time.Duration
	IPBurst                int
	VerifyIPRefillInterval time.Duration
	VerifyIPBurst          int
	MaxOTPAttempts         int
	MaxResends             int
	VerifyProcessingTTL    time.Duration
	MailTimeout            time.Duration
	DeliveryProcessingTTL  time.Duration
}

type MailConfig struct {
	APIURL    string
	APIToken  string
	FromName  string
	FromEmail string
}

type Config struct {
	Environment        string
	Port               string
	DatabaseURL        string
	RedisURL           string
	CORSAllowedOrigins []string
	Registration       RegistrationConfig
	Mail               MailConfig
	Auth               AuthConfig
}

func Load() (Config, error) {
	registrationTTL, err := durationEnv("REGISTRATION_TTL", 15*time.Minute)
	if err != nil {
		return Config{}, err
	}

	otpTTL, err := durationEnv("REGISTRATION_OTP_TTL", 5*time.Minute)
	if err != nil {
		return Config{}, err
	}

	resendCooldown, err := durationEnv(
		"REGISTRATION_RESEND_COOLDOWN",
		time.Minute,
	)
	if err != nil {
		return Config{}, err
	}

	emailRateWindow, err := durationEnv(
		"REGISTRATION_EMAIL_RATE_WINDOW",
		15*time.Minute,
	)
	if err != nil {
		return Config{}, err
	}

	ipRefillInterval, err := durationEnv(
		"REGISTRATION_IP_REFILL_INTERVAL",
		2*time.Minute,
	)
	if err != nil {
		return Config{}, err
	}

	verifyIPRefillInterval, err := durationEnv(
		"REGISTRATION_VERIFY_IP_REFILL_INTERVAL",
		30*time.Second,
	)
	if err != nil {
		return Config{}, err
	}

	verifyProcessingTTL, err := durationEnv(
		"REGISTRATION_VERIFY_PROCESSING_TTL",
		15*time.Second,
	)
	if err != nil {
		return Config{}, err
	}

	mailTimeout, err := durationEnv(
		"MAILTRAP_TIMEOUT",
		5*time.Second,
	)
	if err != nil {
		return Config{}, err
	}

	processingTTL, err := durationEnv(
		"REGISTRATION_DELIVERY_PROCESSING_TTL",
		15*time.Second,
	)
	if err != nil {
		return Config{}, err
	}

	bcryptCost, err := integerEnv("BCRYPT_COST", 12)
	if err != nil {
		return Config{}, err
	}

	emailRateLimit, err := integerEnv(
		"REGISTRATION_EMAIL_RATE_LIMIT",
		3,
	)
	if err != nil {
		return Config{}, err
	}

	ipBurst, err := integerEnv("REGISTRATION_IP_BURST", 3)
	if err != nil {
		return Config{}, err
	}

	verifyIPBurst, err := integerEnv(
		"REGISTRATION_VERIFY_IP_BURST",
		5,
	)
	if err != nil {
		return Config{}, err
	}

	maxOTPAttempts, err := integerEnv(
		"REGISTRATION_MAX_OTP_ATTEMPTS",
		5,
	)
	if err != nil {
		return Config{}, err
	}

	maxResends, err := integerEnv(
		"REGISTRATION_MAX_RESENDS",
		3,
	)
	if err != nil {
		return Config{}, err
	}

	accessTTL, err := durationEnv("AUTH_ACCESS_TTL", 15*time.Minute)
	if err != nil {
		return Config{}, err
	}

	refreshTTL, err := durationEnv("AUTH_REFRESH_TTL", 30*24*time.Hour)
	if err != nil {
		return Config{}, err
	}

	loginEmailWindow, err := durationEnv(
		"AUTH_LOGIN_EMAIL_WINDOW",
		15*time.Minute,
	)
	if err != nil {
		return Config{}, err
	}

	loginIPRefillInterval, err := durationEnv(
		"AUTH_LOGIN_IP_REFILL_INTERVAL",
		30*time.Second,
	)
	if err != nil {
		return Config{}, err
	}

	refreshIPRefillInterval, err := durationEnv(
		"AUTH_REFRESH_IP_REFILL_INTERVAL",
		10*time.Second,
	)
	if err != nil {
		return Config{}, err
	}

	loginEmailLimit, err := integerEnv("AUTH_LOGIN_EMAIL_LIMIT", 5)
	if err != nil {
		return Config{}, err
	}

	loginIPBurst, err := integerEnv("AUTH_LOGIN_IP_BURST", 5)
	if err != nil {
		return Config{}, err
	}

	refreshIPBurst, err := integerEnv("AUTH_REFRESH_IP_BURST", 10)
	if err != nil {
		return Config{}, err
	}

	cookieSecure, err := booleanEnv("AUTH_COOKIE_SECURE", false)
	if err != nil {
		return Config{}, err
	}

	cfg := Config{
		Environment: utils.GetEnv("ENVIRONMENT", "dev"),
		Port:        utils.GetEnv("API_PORT", "8080"),
		DatabaseURL: utils.GetEnv(
			"DATABASE_URL",
			"postgres://root:password@localhost:5433/tea_shop?sslmode=disable",
		),
		RedisURL: utils.GetEnv(
			"REDIS_URL",
			"redis://localhost:6379/0",
		),
		CORSAllowedOrigins: splitCommaSeparated(
			utils.GetEnv(
				"CORS_ALLOWED_ORIGINS",
				"http://localhost:5173",
			),
		),
		Registration: RegistrationConfig{
			TTL:                    registrationTTL,
			OTPTTL:                 otpTTL,
			ResendCooldown:         resendCooldown,
			BCryptCost:             bcryptCost,
			OTPHMACSecret:          strings.TrimSpace(osEnv("OTP_HMAC_SECRET")),
			EmailRateLimit:         emailRateLimit,
			EmailRateWindow:        emailRateWindow,
			IPRefillInterval:       ipRefillInterval,
			IPBurst:                ipBurst,
			VerifyIPRefillInterval: verifyIPRefillInterval,
			VerifyIPBurst:          verifyIPBurst,
			MaxOTPAttempts:         maxOTPAttempts,
			MaxResends:             maxResends,
			VerifyProcessingTTL:    verifyProcessingTTL,
			MailTimeout:            mailTimeout,
			DeliveryProcessingTTL:  processingTTL,
		},
		Mail: MailConfig{
			APIURL: utils.GetEnv(
				"MAILTRAP_API_URL",
				"https://send.api.mailtrap.io/api/send",
			),
			APIToken: strings.TrimSpace(osEnv("MAILTRAP_API_TOKEN")),
			FromName: utils.GetEnv(
				"MAIL_FROM_NAME",
				"Lộc Tân Cương",
			),
			FromEmail: strings.TrimSpace(osEnv("MAIL_FROM_EMAIL")),
		},
		Auth: AuthConfig{
			JWTSecret: strings.TrimSpace(
				osEnv("AUTH_JWT_SECRET"),
			),
			JWTIssuer: utils.GetEnv(
				"AUTH_JWT_ISSUER",
				"tea-commerce-api",
			),
			JWTAudience: utils.GetEnv(
				"AUTH_JWT_AUDIENCE",
				"tea-commerce-web",
			),
			SessionFingerprintSecret: strings.TrimSpace(
				osEnv("AUTH_SESSION_FINGERPRINT_SECRET"),
			),
			AccessTTL:    accessTTL,
			RefreshTTL:   refreshTTL,
			CookieSecure: cookieSecure,
			CookieDomain: strings.TrimSpace(
				osEnv("AUTH_COOKIE_DOMAIN"),
			),
			LoginEmailLimit:         loginEmailLimit,
			LoginEmailWindow:        loginEmailWindow,
			LoginIPRefillInterval:   loginIPRefillInterval,
			LoginIPBurst:            loginIPBurst,
			RefreshIPRefillInterval: refreshIPRefillInterval,
			RefreshIPBurst:          refreshIPBurst,
		},
	}

	if err := cfg.validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func (cfg Config) validate() error {
	switch {
	case cfg.DatabaseURL == "":
		return errors.New("DATABASE_URL is required")
	case cfg.RedisURL == "":
		return errors.New("REDIS_URL is required")
	case len(cfg.CORSAllowedOrigins) == 0:
		return errors.New("CORS_ALLOWED_ORIGINS is required")
	case len(cfg.Registration.OTPHMACSecret) < 32:
		return errors.New("OTP_HMAC_SECRET must contain at least 32 characters")
	case cfg.Registration.OTPTTL >= cfg.Registration.TTL:
		return errors.New("REGISTRATION_OTP_TTL must be shorter than REGISTRATION_TTL")
	case cfg.Registration.ResendCooldown >= cfg.Registration.TTL:
		return errors.New("REGISTRATION_RESEND_COOLDOWN must be shorter than REGISTRATION_TTL")
	case cfg.Registration.BCryptCost < 4 ||
		cfg.Registration.BCryptCost > 31:
		return errors.New("BCRYPT_COST must be between 4 and 31")
	case cfg.Registration.EmailRateLimit <= 0:
		return errors.New("REGISTRATION_EMAIL_RATE_LIMIT must be positive")
	case cfg.Registration.IPBurst <= 0:
		return errors.New("REGISTRATION_IP_BURST must be positive")
	case cfg.Registration.VerifyIPBurst <= 0:
		return errors.New("REGISTRATION_VERIFY_IP_BURST must be positive")
	case cfg.Registration.MaxOTPAttempts <= 0:
		return errors.New("REGISTRATION_MAX_OTP_ATTEMPTS must be positive")
	case cfg.Registration.MaxResends <= 0:
		return errors.New("REGISTRATION_MAX_RESENDS must be positive")
	case cfg.Mail.APIToken == "":
		return errors.New("MAILTRAP_API_TOKEN is required")
	case cfg.Mail.FromEmail == "":
		return errors.New("MAIL_FROM_EMAIL is required")
	case len(cfg.Auth.JWTSecret) < 32:
		return errors.New(
			"AUTH_JWT_SECRET must contain at least 32 characters",
		)
	case len(cfg.Auth.SessionFingerprintSecret) < 32:
		return errors.New(
			"AUTH_SESSION_FINGERPRINT_SECRET must contain at least 32 characters",
		)
	case cfg.Auth.RefreshTTL <= cfg.Auth.AccessTTL:
		return errors.New(
			"AUTH_REFRESH_TTL must be longer than AUTH_ACCESS_TTL",
		)
	case cfg.Auth.LoginEmailLimit <= 0:
		return errors.New("AUTH_LOGIN_EMAIL_LIMIT must be positive")
	case cfg.Auth.LoginIPBurst <= 0:
		return errors.New("AUTH_LOGIN_IP_BURST must be positive")
	case cfg.Auth.RefreshIPBurst <= 0:
		return errors.New("AUTH_REFRESH_IP_BURST must be positive")
	case (cfg.Environment == "prod" ||
		cfg.Environment == "production") &&
		!cfg.Auth.CookieSecure:
		return errors.New(
			"AUTH_COOKIE_SECURE must be true in production",
		)
	}

	return nil
}

func durationEnv(key string, fallback time.Duration) (time.Duration, error) {
	raw := utils.GetEnv(key, fallback.String())

	value, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("%s must be a Go duration: %w", key, err)
	}

	if value <= 0 {
		return 0, fmt.Errorf("%s must be positive", key)
	}

	return value, nil
}

func integerEnv(key string, fallback int) (int, error) {
	raw := utils.GetEnv(key, strconv.Itoa(fallback))

	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer: %w", key, err)
	}

	return value, nil
}

func splitCommaSeparated(value string) []string {
	items := strings.Split(value, ",")
	result := make([]string, 0, len(items))

	for _, item := range items {
		normalized := strings.TrimSpace(item)
		if normalized != "" {
			result = append(result, normalized)
		}
	}

	return result
}

func osEnv(key string) string {
	return os.Getenv(key)
}

func booleanEnv(
	key string,
	fallback bool,
) (bool, error) {
	raw := utils.GetEnv(key, strconv.FormatBool(fallback))

	value, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf(
			"%s must be a boolean: %w",
			key,
			err,
		)
	}

	return value, nil
}
