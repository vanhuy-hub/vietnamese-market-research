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

const loginAttemptRateLimitLua = `
local current = redis.call("INCR", KEYS[1])

if current == 1 then
	redis.call("PEXPIRE", KEYS[1], ARGV[1])
end

local ttl = redis.call("PTTL", KEYS[1])
return {current, ttl}
`

type loginAttemptRepository struct {
	client *redis.Client
	script *redis.Script
}

func NewRedisLoginAttemptRepository(
	client *redis.Client,
) ILoginAttemptRepository {
	return &loginAttemptRepository{
		client: client,
		script: redis.NewScript(loginAttemptRateLimitLua),
	}
}

func (repo *loginAttemptRepository) Allow(
	ctx context.Context,
	emailFingerprint string,
	limit int,
	window time.Duration,
) (domains.RateLimitResult, error) {
	key := "auth:login:email_rate:" + emailFingerprint

	values, err := repo.script.Run(
		ctx,
		repo.client,
		[]string{key},
		window.Milliseconds(),
	).Slice()
	if err != nil {
		return domains.RateLimitResult{}, fmt.Errorf(
			"apply login email rate limit: %w",
			err,
		)
	}

	if len(values) != 2 {
		return domains.RateLimitResult{}, errors.New(
			"invalid Redis login rate-limit response",
		)
	}

	current, err := loginRateInteger(values[0])
	if err != nil {
		return domains.RateLimitResult{}, err
	}

	ttlMilliseconds, err := loginRateInteger(values[1])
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

func (repo *loginAttemptRepository) Reset(
	ctx context.Context,
	emailFingerprint string,
) error {
	key := "auth:login:email_rate:" + emailFingerprint

	if err := repo.client.Del(ctx, key).Err(); err != nil {
		return fmt.Errorf("reset login email rate limit: %w", err)
	}

	return nil
}

func loginRateInteger(value any) (int64, error) {
	switch typedValue := value.(type) {
	case int64:
		return typedValue, nil
	case string:
		parsed, err := strconv.ParseInt(typedValue, 10, 64)
		if err != nil {
			return 0, fmt.Errorf(
				"parse Redis integer %q: %w",
				typedValue,
				err,
			)
		}
		return parsed, nil
	case []byte:
		parsed, err := strconv.ParseInt(string(typedValue), 10, 64)
		if err != nil {
			return 0, fmt.Errorf(
				"parse Redis integer %q: %w",
				string(typedValue),
				err,
			)
		}
		return parsed, nil
	default:
		return 0, fmt.Errorf(
			"unsupported Redis integer type %T",
			value,
		)
	}
}
