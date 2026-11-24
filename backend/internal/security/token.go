package security

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const refreshTokenBytes = 32

var ErrInvalidRefreshToken = errors.New("invalid refresh token")

type AccessTokenClaims struct {
	Role      string `json:"role"`
	TokenType string `json:"type"`
	jwt.RegisteredClaims
}

type TokenManager struct {
	jwtSecret        []byte
	fingerprintSecret []byte
	issuer           string
	audience         string
	accessTTL        time.Duration
}

func NewTokenManager(
	jwtSecret string,
	fingerprintSecret string,
	issuer string,
	audience string,
	accessTTL time.Duration,
) (*TokenManager, error) {
	if len(jwtSecret) < 32 {
		return nil, errors.New("JWT secret must contain at least 32 characters")
	}
	if len(fingerprintSecret) < 32 {
		return nil, errors.New(
			"session fingerprint secret must contain at least 32 characters",
		)
	}
	if strings.TrimSpace(issuer) == "" {
		return nil, errors.New("JWT issuer is required")
	}
	if strings.TrimSpace(audience) == "" {
		return nil, errors.New("JWT audience is required")
	}
	if accessTTL <= 0 {
		return nil, errors.New("access token TTL must be positive")
	}

	return &TokenManager{
		jwtSecret:         []byte(jwtSecret),
		fingerprintSecret: []byte(fingerprintSecret),
		issuer:            issuer,
		audience:          audience,
		accessTTL:         accessTTL,
	}, nil
}

func (manager *TokenManager) IssueAccessToken(
	userID uuid.UUID,
	role string,
	now time.Time,
) (string, time.Time, error) {
	now = now.UTC()
	expiresAt := now.Add(manager.accessTTL)

	claims := AccessTokenClaims{
		Role:      strings.ToUpper(role),
		TokenType: "access",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    manager.issuer,
			Subject:   userID.String(),
			Audience:  jwt.ClaimStrings{manager.audience},
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ID:        uuid.NewString(),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	signedToken, err := token.SignedString(manager.jwtSecret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign access token: %w", err)
	}

	return signedToken, expiresAt, nil
}

func (manager *TokenManager) ParseAccessToken(
	rawToken string,
) (*AccessTokenClaims, error) {
	claims := &AccessTokenClaims{}

	token, err := jwt.ParseWithClaims(
		rawToken,
		claims,
		func(token *jwt.Token) (any, error) {
			return manager.jwtSecret, nil
		},
		jwt.WithValidMethods([]string{
			jwt.SigningMethodHS256.Alg(),
		}),
		jwt.WithIssuer(manager.issuer),
		jwt.WithAudience(manager.audience),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithLeeway(30*time.Second),
	)
	if err != nil {
		return nil, fmt.Errorf("parse access token: %w", err)
	}

	if !token.Valid || claims.TokenType != "access" {
		return nil, errors.New("invalid access token")
	}

	return claims, nil
}

func (manager *TokenManager) GenerateRefreshToken() (string, error) {
	randomBytes := make([]byte, refreshTokenBytes)

	if _, err := rand.Read(randomBytes); err != nil {
		return "", fmt.Errorf("generate refresh token: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(randomBytes), nil
}

func (manager *TokenManager) HashRefreshToken(
	rawToken string,
) ([]byte, error) {
	rawToken = strings.TrimSpace(rawToken)

	decoded, err := base64.RawURLEncoding.DecodeString(rawToken)
	if err != nil || len(decoded) != refreshTokenBytes {
		return nil, ErrInvalidRefreshToken
	}

	hash := sha256.Sum256([]byte(rawToken))

	result := make([]byte, len(hash))
	copy(result, hash[:])

	return result, nil
}

func (manager *TokenManager) LoginEmailFingerprint(
	email string,
) string {
	sum := manager.fingerprint(
		"login-email",
		strings.ToLower(strings.TrimSpace(email)),
	)

	return hex.EncodeToString(sum)
}

func (manager *TokenManager) ClientFingerprint(
	purpose string,
	value string,
) []byte {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}

	return manager.fingerprint(purpose, value)
}

func (manager *TokenManager) fingerprint(
	purpose string,
	value string,
) []byte {
	mac := hmac.New(sha256.New, manager.fingerprintSecret)
	_, _ = mac.Write([]byte(purpose))
	_, _ = mac.Write([]byte{0})
	_, _ = mac.Write([]byte(value))

	return mac.Sum(nil)
}