package handlers

import (
	"app/internal/dto/request"
	"app/internal/dto/response"
	"app/internal/services"
	"app/internal/utils"
	"errors"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
)

const maxAuthRequestBodyBytes int64 = 64 * 1024

const (
	accessTokenCookieName  = "access_token"
	refreshTokenCookieName = "refresh_token"
)

type AuthCookieConfig struct {
	Secure bool
	Domain string
}

type AuthHandler struct {
	authService services.IAuthService
	cookies     AuthCookieConfig
}

func NewAuthHandler(
	authService services.IAuthService,
	cookies AuthCookieConfig,
) *AuthHandler {
	return &AuthHandler{
		authService: authService,
		cookies:     cookies,
	}
}

func (handler *AuthHandler) Login(ctx *gin.Context) {
	ctx.Request.Body = http.MaxBytesReader(
		ctx.Writer,
		ctx.Request.Body,
		maxAuthRequestBodyBytes,
	)

	var loginRequest request.LoginRequest
	if err := ctx.ShouldBindJSON(&loginRequest); err != nil {
		handler.abortWithBindingError(ctx, err)
		return
	}

	result, err := handler.authService.Login(
		ctx.Request.Context(),
		loginRequest,
		services.ClientMetadata{
			IP:        ctx.ClientIP(),
			UserAgent: ctx.Request.UserAgent(),
		},
	)
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}

	handler.setAuthCookies(ctx, result.Tokens)

	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(http.StatusOK, response.Success(result.Response))
}

func (handler *AuthHandler) Refresh(ctx *gin.Context) {
	rawRefreshToken, err := ctx.Cookie(refreshTokenCookieName)
	if err != nil || strings.TrimSpace(rawRefreshToken) == "" {
		handler.clearAuthCookies(ctx)
		handler.abortWithError(
			ctx,
			utils.NewAppError(
				"AUTH_REFRESH_INVALID",
				"Refresh token is invalid",
				http.StatusUnauthorized,
				nil,
			),
		)
		return
	}

	result, err := handler.authService.Refresh(
		ctx.Request.Context(),
		rawRefreshToken,
		services.ClientMetadata{
			IP:        ctx.ClientIP(),
			UserAgent: ctx.Request.UserAgent(),
		},
	)
	if err != nil {
		if shouldClearAuthCookies(err) {
			handler.clearAuthCookies(ctx)
		}

		handler.abortWithError(ctx, err)
		return
	}

	handler.setAuthCookies(ctx, result.Tokens)

	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(http.StatusOK, response.Success(result.Response))
}

func (handler *AuthHandler) Register(ctx *gin.Context) {
	ctx.Request.Body = http.MaxBytesReader(
		ctx.Writer,
		ctx.Request.Body,
		maxAuthRequestBodyBytes,
	)

	var registerRequest request.RegisterRequest
	if err := ctx.ShouldBindJSON(&registerRequest); err != nil {
		handler.abortWithBindingError(ctx, err)
		return
	}

	idempotencyKey := strings.TrimSpace(
		ctx.GetHeader("Idempotency-Key"),
	)

	if idempotencyKey == "" {
		handler.abortWithError(
			ctx,
			utils.NewAppError(
				"IDEMPOTENCY_KEY_REQUIRED",
				"Idempotency-Key header is required",
				http.StatusBadRequest,
				nil,
			),
		)
		return
	}

	if _, err := uuid.Parse(idempotencyKey); err != nil {
		handler.abortWithError(
			ctx,
			utils.NewAppError(
				"VALIDATION_ERROR",
				"Invalid request data",
				http.StatusUnprocessableEntity,
				map[string][]string{
					"idempotency_key": {
						"Idempotency-Key phải là UUID hợp lệ",
					},
				},
			),
		)
		return
	}

	registerRequest.IdempotencyKey = idempotencyKey

	result, err := handler.authService.Register(
		ctx.Request.Context(),
		registerRequest,
	)
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}

	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(
		http.StatusAccepted,
		response.Success(result),
	)
}

func (handler *AuthHandler) VerifyRegistration(ctx *gin.Context) {
	ctx.Request.Body = http.MaxBytesReader(
		ctx.Writer,
		ctx.Request.Body,
		maxAuthRequestBodyBytes,
	)

	var verifyRequest request.VerifyRegistrationRequest
	if err := ctx.ShouldBindJSON(&verifyRequest); err != nil {
		handler.abortWithBindingError(ctx, err)
		return
	}

	result, err := handler.authService.VerifyRegistration(
		ctx.Request.Context(),
		verifyRequest,
	)
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}

	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(http.StatusOK, response.Success(result))
}

func (handler *AuthHandler) ResendRegistrationOTP(ctx *gin.Context) {
	ctx.Request.Body = http.MaxBytesReader(
		ctx.Writer,
		ctx.Request.Body,
		maxAuthRequestBodyBytes,
	)

	var resendRequest request.ResendRegistrationOTPRequest
	if err := ctx.ShouldBindJSON(&resendRequest); err != nil {
		handler.abortWithBindingError(ctx, err)
		return
	}

	result, err := handler.authService.ResendRegistrationOTP(
		ctx.Request.Context(),
		resendRequest,
	)
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}

	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(http.StatusAccepted, response.Success(result))
}

func (handler *AuthHandler) abortWithBindingError(
	ctx *gin.Context,
	err error,
) {
	details := map[string][]string{}

	var validationErrors validator.ValidationErrors
	if errors.As(err, &validationErrors) {
		for _, validationError := range validationErrors {
			field := requestFieldName(validationError.Field())
			details[field] = append(
				details[field],
				validationMessage(validationError),
			)
		}
	} else {
		message := "Request body không hợp lệ"
		if errors.Is(err, io.EOF) {
			message = "Request body không được để trống"
		}
		details["body"] = []string{message}
	}

	handler.abortWithError(
		ctx,
		utils.NewAppError(
			"VALIDATION_ERROR",
			"Invalid request data",
			http.StatusUnprocessableEntity,
			details,
		),
	)
}

func (handler *AuthHandler) abortWithError(
	ctx *gin.Context,
	err error,
) {
	_ = ctx.Error(err)
	ctx.Abort()
}

func requestFieldName(structField string) string {
	switch structField {
	case "Email":
		return "email"
	case "Password":
		return "password"
	case "FullName":
		return "full_name"
	case "Phone":
		return "phone"
	case "VerificationID":
		return "verification_id"
	case "OTP":
		return "otp"
	default:
		return strings.ToLower(structField)
	}
}

func validationMessage(
	fieldError validator.FieldError,
) string {
	switch fieldError.Tag() {
	case "required":
		return "Trường này là bắt buộc"
	case "email":
		return "Email không hợp lệ"
	case "min":
		return "Giá trị quá ngắn"
	case "max":
		return "Giá trị quá dài"
	default:
		return "Giá trị không hợp lệ"
	}
}

func (handler *AuthHandler) setAuthCookies(
	ctx *gin.Context,
	tokens services.AuthSessionTokens,
) {
	writeAuthCookie(
		ctx,
		accessTokenCookieName,
		tokens.AccessToken,
		"/",
		tokens.AccessExpiresAt,
		handler.cookies,
	)

	writeAuthCookie(
		ctx,
		refreshTokenCookieName,
		tokens.RefreshToken,
		"/api/v1/auth",
		tokens.RefreshExpiresAt,
		handler.cookies,
	)
}

func (handler *AuthHandler) clearAuthCookies(
	ctx *gin.Context,
) {
	expiredAt := time.Unix(1, 0).UTC()

	for _, cookie := range []struct {
		name string
		path string
	}{
		{name: accessTokenCookieName, path: "/"},
		{name: refreshTokenCookieName, path: "/api/v1/auth"},
	} {
		http.SetCookie(ctx.Writer, &http.Cookie{
			Name:     cookie.name,
			Value:    "",
			Path:     cookie.path,
			Domain:   handler.cookies.Domain,
			MaxAge:   -1,
			Expires:  expiredAt,
			HttpOnly: true,
			Secure:   handler.cookies.Secure,
			SameSite: http.SameSiteLaxMode,
		})
	}
}

func writeAuthCookie(
	ctx *gin.Context,
	name string,
	value string,
	path string,
	expiresAt time.Time,
	config AuthCookieConfig,
) {
	remainingSeconds := int(math.Ceil(
		time.Until(expiresAt).Seconds(),
	))
	if remainingSeconds < 1 {
		remainingSeconds = 1
	}

	http.SetCookie(ctx.Writer, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     path,
		Domain:   config.Domain,
		MaxAge:   remainingSeconds,
		Expires:  expiresAt.UTC(),
		HttpOnly: true,
		Secure:   config.Secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func shouldClearAuthCookies(err error) bool {
	var appError *utils.AppError
	if !errors.As(err, &appError) {
		return false
	}

	switch appError.Code {
	case "AUTH_REFRESH_INVALID",
		"AUTH_REFRESH_REUSED",
		"AUTH_TOKEN_EXPIRED",
		"ACCOUNT_INACTIVE":
		return true
	default:
		return false
	}
}
