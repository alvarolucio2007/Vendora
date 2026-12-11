package postgres

import (
	"context"
	"errors"
	"strings"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/postgres/postgresdb"
	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/alvarolucio2007/vendora/internal/platform"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

var _ ports.UserRepository = (*UserRepo)(nil)

type UserRepo struct {
	pool    *pgxpool.Pool
	queries *postgresdb.Queries
}

func NewUserRepo(pool *pgxpool.Pool) *UserRepo {
	return &UserRepo{
		pool:    pool,
		queries: postgresdb.New(pool),
	}
}

// Create implements [ports.UserRepository].
//
// Create inserts a user into the DB.
// The only parameters [domain.User] needs are:
//   - [domain.User.Name]
//   - [domain.User.CPF]
//   - [domain.User.Email]
//   - [domain.User.PasswordHash]
//
// and the same user is seeded with the corresponding [domain.User.ID] and [domain.User.CreatedAt].
//
// Can return specific [domain.ErrEmailAlreadyExists].
//
// Can return specific [domain.ErrCPFAlreadyExists].
//
// Can return other DB errors.
func (u *UserRepo) Create(ctx context.Context, user domain.User) error {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	if strings.TrimSpace(user.Name)==""{
		return domain.ErrInvalidName
	}
	params := postgresdb.CreateUserParams{
		ID:           user.ID,
		Name:         user.Name,
		Cpf:          pgtype.Text{String: user.CPF.String(), Valid: true},
		Email:        user.Email.String(),
		PasswordHash: user.PasswordHash,
		CreatedAt:    pgtype.Timestamptz{Time: user.CreatedAt, InfinityModifier: 0, Valid: true},
	}
	if err := u.queries.CreateUser(ctx, params); err != nil {
		return err
	}
	return nil
}

// Delete implements [ports.UserRepository].
//
// Delete removes the user identified by userID from the DB.
//
// Returns DB errors if the query fails.
func (u *UserRepo) Delete(ctx context.Context, userID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	if err := u.queries.DeleteUser(ctx, userID); err != nil {
		return err
	}
	return nil
}

// GetByEmail implements [ports.UserRepository].
//
// GetByEmail fetches a user by email from the DB and maps it to [domain.User].
//
// Returns an error if the user is not found or if the query fails.
func (u *UserRepo) GetByEmail(ctx context.Context, email string) (domain.User, error) {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	pgUser, err := u.queries.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err,pgx.ErrNoRows){
			return domain.User{},domain.ErrNotFound
		}
		return domain.User{}, err
	}

	var updatedAt *time.Time
	if pgUser.UpdatedAt != nil {
		updatedAt = *pgUser.UpdatedAt
	}
	user := domain.User{
		ID:           uuid.UUID(pgUser.ID),
		Name:         pgUser.Name,
		CPF:          domain.CPF(pgUser.Cpf.String),
		Email:        domain.Email(pgUser.Email),
		PasswordHash: pgUser.PasswordHash,
		CreatedAt:    pgUser.CreatedAt.Time,
		UpdatedAt: 	  updatedAt,
	}
	return user, nil
}

// GetByID implements [ports.UserRepository].
//
// GetByID fetches a user by userID from the DB and maps it to [domain.User].
//
// Returns an error if the user is not found or if the query fails.
func (u *UserRepo) GetByID(ctx context.Context, userID uuid.UUID) (domain.User, error) {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	pgUser, err := u.queries.GetUserByID(ctx, userID)
	if err != nil {
		return domain.User{}, err
	}
	var updatedAt *time.Time
	if pgUser.UpdatedAt != nil {
		updatedAt = *pgUser.UpdatedAt
	}
	user := domain.User{
		ID:           pgUser.ID,
		Name:         pgUser.Name,
		CPF:          domain.CPF(pgUser.Cpf.String),
		Email:        domain.Email(pgUser.Email),
		PasswordHash: pgUser.PasswordHash,
		CreatedAt:    pgUser.CreatedAt.Time,
		UpdatedAt: updatedAt,
	}
	return user, nil
}

// Update implements [ports.UserRepository].
//
// Update updates an existing user record in the DB using the fields of [domain.User].
//
// Returns DB errors if the query fails.
func (u *UserRepo) Update(ctx context.Context, user domain.User) error {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	if len(user.Name)>0 && strings.TrimSpace(user.Name)==""{ //preventing whitespace-only (len>0 and when trimmed, is empty = just whitespace)
		return domain.ErrInvalidName
	}
	if err := u.queries.UpdateUser(ctx, postgresdb.UpdateUserParams{
		ID:           user.ID,
		Column1:         user.Name, //for some reason sqlc compiles this to Column1. check users.sql
		Column2:          pgtype.Text{String: user.CPF.String(), Valid: true},
		Column3:        user.Email.String(),
		PasswordHash: user.PasswordHash,
		UpdatedAt:    &user.UpdatedAt,
	}); err != nil {
		if errors.Is(err,pgx.ErrNoRows){
			return domain.ErrNotFound
		}
		return err
	}
	return nil
}
