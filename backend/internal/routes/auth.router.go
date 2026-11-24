package routes

import (
	"app/internal/handlers"
	"app/internal/middlewares"

	"github.com/gin-gonic/gin"
)

type AuthRouter struct {
	handler             *handlers.AuthHandler
	registerRateLimiter *middlewares.RateLimitingMiddleware
	verifyRateLimiter   *middlewares.RateLimitingMiddleware
	resendRateLimiter   *middlewares.RateLimitingMiddleware
	loginRateLimiter    *middlewares.RateLimitingMiddleware
	refreshRateLimiter  *middlewares.RateLimitingMiddleware
}

func NewAuthRouter(
	handler *handlers.AuthHandler,
	registerRateLimiter *middlewares.RateLimitingMiddleware,
	verifyRateLimiter *middlewares.RateLimitingMiddleware,
	resendRateLimiter *middlewares.RateLimitingMiddleware,
	loginRateLimiter *middlewares.RateLimitingMiddleware,
	refreshRateLimiter *middlewares.RateLimitingMiddleware,
) *AuthRouter {
	return &AuthRouter{
		handler:             handler,
		registerRateLimiter: registerRateLimiter,
		verifyRateLimiter:   verifyRateLimiter,
		resendRateLimiter:   resendRateLimiter,
		loginRateLimiter:    loginRateLimiter,
		refreshRateLimiter:  refreshRateLimiter,
	}
}

func (router *AuthRouter) Register(
	apiV1 *gin.RouterGroup,
) {
	authGroup := apiV1.Group("/auth")

	authGroup.POST(
		"/register",
		router.registerRateLimiter.Middleware(),
		router.handler.Register,
	)

	authGroup.POST(
		"/register/verify",
		router.verifyRateLimiter.Middleware(),
		router.handler.VerifyRegistration,
	)

	authGroup.POST(
		"/register/resend",
		router.resendRateLimiter.Middleware(),
		router.handler.ResendRegistrationOTP,
	)

	authGroup.POST(
		"/login",
		router.loginRateLimiter.Middleware(),
		router.handler.Login,
	)

	authGroup.POST(
		"/refresh",
		router.refreshRateLimiter.Middleware(),
		router.handler.Refresh,
	)
}
