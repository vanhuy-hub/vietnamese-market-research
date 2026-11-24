package repositories

import (
	dbgen "app/internal/platform/database/sqlc"
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type refreshSessionRepository struct {
	pool *pgxpool.Pool
}

func NewSQLCRefreshSessionRepository(
	pool *pgxpool.Pool,
) IRefreshSessionRepository {
	return &refreshSessionRepository{pool: pool}
}

func (repo *refreshSessionRepository) CreateForLogin(
	ctx context.Context,
	input CreateLoginSessionInput,
) (dbgen.User, error) {
	var user dbgen.User

	err := pgx.BeginFunc(
		ctx,
		repo.pool,
		func(tx pgx.Tx) error {
			queries := dbgen.New(tx)

			lockedUser, err := queries.GetUserByIDForAuth(
				ctx,
				pgUUID(input.UserID),
			)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrUserNotFound
			}
			if err != nil {
				return fmt.Errorf("lock user for login: %w", err)
			}

			if lockedUser.Status != dbgen.AccountStatusActive {
				return ErrAccountInactive
			}

			_, err = queries.CreateRefreshSession(
				ctx,
				dbgen.CreateRefreshSessionParams{
					UserID:        pgUUID(input.UserID),
					FamilyID:      pgUUID(input.FamilyID),
					TokenHash:     input.TokenHash,
					UserAgentHash: input.UserAgentHash,
					IpHash:        input.IPHash,
					ExpiresAt: pgtype.Timestamptz{
						Time:  input.ExpiresAt.UTC(),
						Valid: true,
					},
				},
			)
			if err != nil {
				return fmt.Errorf("create login refresh session: %w", err)
			}

			user, err = queries.UpdateUserLastLogin(
				ctx,
				pgUUID(input.UserID),
			)
			if err != nil {
				return fmt.Errorf("update last login: %w", err)
			}

			return nil
		},
	)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) ||
			errors.Is(err, ErrAccountInactive) {
			return dbgen.User{}, err
		}

		return dbgen.User{}, fmt.Errorf(
			"create login session transaction: %w",
			err,
		)
	}

	return user, nil
}

func (repo *refreshSessionRepository) Rotate(
	ctx context.Context,
	input RotateRefreshSessionInput,
) (RefreshRotationResult, error) {
	var result RefreshRotationResult
	reuseDetected := false

	err := pgx.BeginFunc(
		ctx,
		repo.pool,
		func(tx pgx.Tx) error {
			queries := dbgen.New(tx)

			currentSession, err :=
				queries.GetRefreshSessionByTokenHashForUpdate(
					ctx,
					input.CurrentTokenHash,
				)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrRefreshSessionInvalid
			}
			if err != nil {
				return fmt.Errorf("lock refresh session: %w", err)
			}

			revoke_reason := "refresh_reuse_detected"
			if currentSession.RevokedAt.Valid {
				_, err = queries.RevokeRefreshSessionFamily(
					ctx,
					dbgen.RevokeRefreshSessionFamilyParams{
						RevokeReason: &revoke_reason,
						FamilyID:     currentSession.FamilyID,
					},
				)
				if err != nil {
					return fmt.Errorf(
						"revoke reused refresh family: %w",
						err,
					)
				}

				reuseDetected = true
				return nil
			}

			if !currentSession.ExpiresAt.Valid ||
				!input.Now.UTC().Before(
					currentSession.ExpiresAt.Time.UTC(),
				) {
				return ErrRefreshSessionExpired
			}

			user, err := queries.GetUserByIDForAuth(
				ctx,
				currentSession.UserID,
			)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrUserNotFound
			}
			if err != nil {
				return fmt.Errorf("lock refresh user: %w", err)
			}

			if user.Status != dbgen.AccountStatusActive {
				return ErrAccountInactive
			}

			newSession, err := queries.CreateRefreshSession(
				ctx,
				dbgen.CreateRefreshSessionParams{
					UserID:        currentSession.UserID,
					FamilyID:      currentSession.FamilyID,
					TokenHash:     input.NewTokenHash,
					UserAgentHash: input.UserAgentHash,
					IpHash:        input.IPHash,
					ExpiresAt:     currentSession.ExpiresAt,
				},
			)
			if err != nil {
				return fmt.Errorf(
					"create replacement refresh session: %w",
					err,
				)
			}

			_, err = queries.MarkRefreshSessionRotated(
				ctx,
				dbgen.MarkRefreshSessionRotatedParams{
					ReplacedBySessionID: newSession.ID,
					SessionID:           currentSession.ID,
				},
			)
			if err != nil {
				return fmt.Errorf(
					"mark refresh session rotated: %w",
					err,
				)
			}

			result = RefreshRotationResult{
				User: user,
				RefreshExpiresAt: currentSession.
					ExpiresAt.
					Time.
					UTC(),
			}

			return nil
		},
	)
	if err != nil {
		switch {
		case errors.Is(err, ErrRefreshSessionInvalid),
			errors.Is(err, ErrRefreshSessionExpired),
			errors.Is(err, ErrAccountInactive),
			errors.Is(err, ErrUserNotFound):
			return RefreshRotationResult{}, err
		default:
			return RefreshRotationResult{}, fmt.Errorf(
				"rotate refresh session transaction: %w",
				err,
			)
		}
	}

	if reuseDetected {
		return RefreshRotationResult{}, ErrRefreshSessionReused
	}

	return result, nil
}

func pgUUIDFromBytes(value pgtype.UUID) (uuid.UUID, error) {
	if !value.Valid {
		return uuid.Nil, errors.New("PostgreSQL UUID is null")
	}

	return uuid.UUID(value.Bytes), nil
}
