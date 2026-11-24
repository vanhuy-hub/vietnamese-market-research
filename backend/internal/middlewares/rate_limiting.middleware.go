package middlewares

import (
	"app/internal/utils"
	"context"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"
	"golang.org/x/time/rate"
)

type RateLimitingConfig struct {
	Limit           rate.Limit
	Burst           int
	IdleTTL         time.Duration
	CleanupInterval time.Duration
	LogInterval     time.Duration
	MaxClients      int
}

type clientLimiter struct {
	limiter *rate.Limiter

	mu                  sync.Mutex
	lastSeenAt          time.Time
	lastLogAt           time.Time
	blockedSinceLastLog uint64
}

type RateLimitingMiddleware struct {
	logger zerolog.Logger

	clientsMu sync.Mutex
	clients   map[string]*clientLimiter

	limit           rate.Limit
	burst           int
	idleTTL         time.Duration
	cleanupInterval time.Duration
	logInterval     time.Duration
	maxClients      int

	retryAfterSeconds int
	now               func() time.Time
}

type rateLimitErrorResponse struct {
	Error rateLimitError `json:"error"`
}

type rateLimitError struct {
	Code      string           `json:"code"`
	Message   string           `json:"message"`
	Details   rateLimitDetails `json:"details"`
	RequestID string           `json:"request_id,omitempty"`
}

type rateLimitDetails struct {
	RetryAfterSeconds int `json:"retry_after_seconds"`
}

func NewRateLimitingMiddleware(
	cfg RateLimitingConfig,
	appLogger zerolog.Logger,
) (*RateLimitingMiddleware, error) {
	if cfg.Limit <= 0 || cfg.Limit == rate.Inf {
		return nil, fmt.Errorf("rate limit must be finite and greater than zero")
	}

	if cfg.Burst <= 0 {
		return nil, fmt.Errorf("rate limit burst must be greater than zero")
	}

	if cfg.IdleTTL <= 0 {
		return nil, fmt.Errorf("rate limit idle TTL must be greater than zero")
	}

	if cfg.CleanupInterval <= 0 {
		return nil, fmt.Errorf(
			"rate limit cleanup interval must be greater than zero",
		)
	}

	if cfg.LogInterval <= 0 {
		return nil, fmt.Errorf(
			"rate limit log interval must be greater than zero",
		)
	}

	if cfg.MaxClients <= 0 {
		return nil, fmt.Errorf(
			"rate limit max clients must be greater than zero",
		)
	}

	return &RateLimitingMiddleware{
		logger: appLogger.With().
			Str("component", "rate_limiter").
			Logger(),

		clients: make(map[string]*clientLimiter),

		limit:           cfg.Limit,
		burst:           cfg.Burst,
		idleTTL:         cfg.IdleTTL,
		cleanupInterval: cfg.CleanupInterval,
		logInterval:     cfg.LogInterval,
		maxClients:      cfg.MaxClients,

		retryAfterSeconds: calculateRetryAfterSeconds(cfg.Limit),
		now:               time.Now,
	}, nil
}

func (mid *RateLimitingMiddleware) Middleware() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		now := mid.now()
		clientIP := ctx.ClientIP()

		if clientIP == "" {
			// Những request không xác định được IP dùng chung một bucket,
			// thay vì mỗi request tạo một client entry mới.
			clientIP = "unknown"
		}

		client, exists := mid.getOrCreateClient(clientIP, now)
		if !exists {
			mid.reject(ctx)
			return
		}

		if client.limiter.AllowN(now, 1) {
			ctx.Next()
			return
		}

		blockedCount, shouldLog := client.recordBlocked(
			now,
			mid.logInterval,
		)

		if shouldLog {
			// IP là dữ liệu vận hành nhạy cảm. Production cần chính sách
			// retention/access phù hợp hoặc chuyển sang HMAC fingerprint.
			mid.logger.Warn().
				Str("client_ip", clientIP).
				Str("method", ctx.Request.Method).
				Str("path", ctx.FullPath()).
				Uint64("blocked_count", blockedCount).
				Int("retry_after_seconds", mid.retryAfterSeconds).
				Msg("request blocked by rate limiter")
		}

		mid.reject(ctx)
	}
}

func (mid *RateLimitingMiddleware) RunCleanup(ctx context.Context) {
	ticker := time.NewTicker(mid.cleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case now := <-ticker.C:
			removed := mid.removeIdleClients(now)

			if removed > 0 {
				mid.logger.Debug().
					Int("removed_clients", removed).
					Int("remaining_clients", mid.clientCount()).
					Msg("removed idle rate-limit clients")
			}

		case <-ctx.Done():
			mid.logger.Debug().
				Msg("rate limiter cleanup stopped")
			return
		}
	}
}

func (mid *RateLimitingMiddleware) getOrCreateClient(
	clientKey string,
	now time.Time,
) (*clientLimiter, bool) {
	mid.clientsMu.Lock()
	defer mid.clientsMu.Unlock()

	client, exists := mid.clients[clientKey]
	if exists {
		client.mu.Lock()
		client.lastSeenAt = now
		client.mu.Unlock()

		return client, true
	}

	if len(mid.clients) >= mid.maxClients {
		return nil, false
	}

	client = &clientLimiter{
		limiter:    rate.NewLimiter(mid.limit, mid.burst),
		lastSeenAt: now,
	}

	mid.clients[clientKey] = client

	return client, true
}

func (mid *RateLimitingMiddleware) removeIdleClients(
	now time.Time,
) int {
	mid.clientsMu.Lock()
	defer mid.clientsMu.Unlock()

	removed := 0

	for clientKey, client := range mid.clients {
		client.mu.Lock()
		idleFor := now.Sub(client.lastSeenAt)
		client.mu.Unlock()

		if idleFor < mid.idleTTL {
			continue
		}

		delete(mid.clients, clientKey)
		removed++
	}

	return removed
}

func (mid *RateLimitingMiddleware) clientCount() int {
	mid.clientsMu.Lock()
	defer mid.clientsMu.Unlock()

	return len(mid.clients)
}

func (client *clientLimiter) recordBlocked(
	now time.Time,
	logInterval time.Duration,
) (uint64, bool) {
	client.mu.Lock()
	defer client.mu.Unlock()

	client.lastSeenAt = now
	client.blockedSinceLastLog++

	shouldLog := client.lastLogAt.IsZero() ||
		now.Sub(client.lastLogAt) >= logInterval

	if !shouldLog {
		return 0, false
	}

	blockedCount := client.blockedSinceLastLog

	client.blockedSinceLastLog = 0
	client.lastLogAt = now

	return blockedCount, true
}

func (mid *RateLimitingMiddleware) reject(ctx *gin.Context) {
	ctx.Header(
		"Retry-After",
		strconv.Itoa(mid.retryAfterSeconds),
	)
	ctx.Header("Cache-Control", "no-store")

	ctx.AbortWithStatusJSON(
		http.StatusTooManyRequests,
		rateLimitErrorResponse{
			Error: rateLimitError{
				Code:    "RATE_LIMITED",
				Message: "Too many requests",
				Details: rateLimitDetails{
					RetryAfterSeconds: mid.retryAfterSeconds,
				},
				RequestID: requestIDFromContext(ctx),
			},
		},
	)
}

func requestIDFromContext(ctx *gin.Context) string {
	if requestID := ctx.GetString("request_id"); requestID != "" {
		return requestID
	}

	return utils.RequestIDFromContext(ctx.Request.Context())
}

func calculateRetryAfterSeconds(limit rate.Limit) int {

	refillSeconds := 1 / float64(limit)

	// Retry-After dạng số nguyên được tính theo giây.
	// Với rate lớn hơn một request/giây, vẫn trả tối thiểu một giây.
	return max(1, int(math.Ceil(refillSeconds)))
}
