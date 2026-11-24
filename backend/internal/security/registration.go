package security

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"

	"golang.org/x/crypto/bcrypt"
)

type RegistrationSecurity struct {
	secret     []byte
	bcryptCost int
}

type registrationFingerprintPayload struct {
	Email    string `json:"email"`
	FullName string `json:"full_name"`
	Phone    string `json:"phone"`
	Password string `json:"password"`
}

func NewRegistrationSecurity(
	secret string,
	bcryptCost int,
) (*RegistrationSecurity, error) {
	if len(secret) < 32 {
		return nil, errors.New(
			"registration HMAC secret must contain at least 32 characters",
		)
	}

	if bcryptCost < bcrypt.MinCost || bcryptCost > bcrypt.MaxCost {
		return nil, errors.New("invalid bcrypt cost")
	}

	return &RegistrationSecurity{
		secret:     []byte(secret),
		bcryptCost: bcryptCost,
	}, nil
}

func (security *RegistrationSecurity) HashPassword(
	password string,
) (string, error) {
	passwordHash, err := bcrypt.GenerateFromPassword(
		[]byte(password),
		security.bcryptCost,
	)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}

	return string(passwordHash), nil
}

func (security *RegistrationSecurity) GenerateOTP() (string, error) {
	value, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", fmt.Errorf("generate OTP: %w", err)
	}

	return fmt.Sprintf("%06d", value.Int64()), nil
}

func (security *RegistrationSecurity) OTPMAC(
	verificationID string,
	generation int,
	otp string,
) string {
	return security.mac(
		"registration-otp",
		verificationID,
		fmt.Sprintf("%d", generation),
		otp,
	)
}

func (security *RegistrationSecurity) EmailFingerprint(
	email string,
) string {
	return security.mac("registration-email", email)
}

func (security *RegistrationSecurity) IdempotencyFingerprint(
	idempotencyKey string,
) string {
	return security.mac(
		"registration-idempotency",
		idempotencyKey,
	)
}

func (security *RegistrationSecurity) RequestFingerprint(
	email string,
	fullName string,
	phone string,
	password string,
) (string, error) {
	payload, err := json.Marshal(registrationFingerprintPayload{
		Email:    email,
		FullName: fullName,
		Phone:    phone,
		Password: password,
	})
	if err != nil {
		return "", fmt.Errorf("encode request fingerprint: %w", err)
	}

	return security.mac(
		"registration-request",
		string(payload),
	), nil
}

func (security *RegistrationSecurity) mac(
	purpose string,
	values ...string,
) string {
	mac := hmac.New(sha256.New, security.secret)

	_, _ = mac.Write([]byte(purpose))

	for _, value := range values {
		_, _ = mac.Write([]byte{0})
		_, _ = mac.Write([]byte(value))
	}

	return hex.EncodeToString(mac.Sum(nil))
}
