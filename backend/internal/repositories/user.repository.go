package repositories

import (
	dbgen "app/internal/platform/database/sqlc"
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type userRepository struct {
	querier dbgen.Querier
}

func (repo *userRepository) CreateVerifiedUser(
	ctx context.Context,
	registrationID uuid.UUID,
	email string,
	passwordHash string,
	fullName string,
	phone string,
) (dbgen.User, error) {
	var phoneValue *string
	if phone != "" {
		phoneCopy := phone
		phoneValue = &phoneCopy
	}

	user, err := repo.querier.CreateUser(
		ctx,
		dbgen.CreateUserParams{
			RegistrationID: pgUUID(registrationID),
			Email:          email,
			PasswordHash:   passwordHash,
			FullName:       fullName,
			Phone:          phoneValue,
		},
	)
	if err == nil {
		return user, nil
	}

	var postgresError *pgconn.PgError
	if errors.As(err, &postgresError) && postgresError.Code == "23505" {
		switch postgresError.ConstraintName {
		case "users_registration_id_unique_idx":
			return dbgen.User{}, ErrRegistrationUserExists
		case "users_email_lower_unique_idx":
			return dbgen.User{}, ErrUserEmailExists
		case "users_phone_unique_idx":
			return dbgen.User{}, ErrUserPhoneExists
		}
	}

	return dbgen.User{}, fmt.Errorf("create verified user: %w", err)
}

func (repo *userRepository) GetUserByRegistrationID(
	ctx context.Context,
	registrationID uuid.UUID,
) (dbgen.User, error) {
	user, err := repo.querier.GetUserByRegistrationID(
		ctx,
		pgUUID(registrationID),
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return dbgen.User{}, ErrUserNotFound
	}
	if err != nil {
		return dbgen.User{}, fmt.Errorf(
			"get user by registration ID: %w",
			err,
		)
	}

	return user, nil
}

func pgUUID(value uuid.UUID) pgtype.UUID {
	return pgtype.UUID{
		Bytes: value,
		Valid: true,
	}
}

func NewSQLCUserRepository(
	databasePool *pgxpool.Pool,
) IUserRepository {
	return &userRepository{
		querier: dbgen.New(databasePool),
	}
}

func (repo *userRepository) GetUserByEmail(
	ctx context.Context,
	email string,
) (dbgen.User, error) {
	user, err := repo.querier.GetUserByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return dbgen.User{}, ErrUserNotFound
	}

	if err != nil {
		return dbgen.User{}, fmt.Errorf("get user by email: %w", err)
	}

	return user, nil
}

func (repo *userRepository) ExistsByEmail(
	ctx context.Context,
	email string,
) (bool, error) {
	exists, err := repo.querier.UserExistsByEmail(ctx, email)
	if err != nil {
		return false, fmt.Errorf("check user email: %w", err)
	}

	return exists, nil
}

func (repo *userRepository) ExistsByPhone(
	ctx context.Context,
	phone string,
) (bool, error) {
	exists, err := repo.querier.UserExistsByPhone(ctx, phone)
	if err != nil {
		return false, fmt.Errorf("check user phone: %w", err)
	}

	return exists, nil
}
