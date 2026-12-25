// Package postgres provides PostgreSQL implementations of Vendora's
// outbound repository interfaces.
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
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

var _ ports.UserRepository = (*UserRepo)(nil)
var tracer = otel.Tracer("vendora/internal/outbound/postgres")

// UserRepo implements [ports.UserRepository] using a PostgreSQL connection
// pool.
type UserRepo struct {
	pool    *pgxpool.Pool
	queries *postgresdb.Queries
}

// NewUserRepo creates a user repository backed by pool.
func NewUserRepo(pool *pgxpool.Pool) *UserRepo {
	return &UserRepo{
		pool:    pool,
		queries: postgresdb.New(pool),
	}
}

// Create implements [ports.UserRepository].
//
// Create inserts a user into PostgreSQL. It persists the user ID, name, CPF,
// email, password hash, and creation time:
//   - [domain.User.ID]
//   - [domain.User.Name]
//   - [domain.User.CPF]
//   - [domain.User.Email]
//   - [domain.User.PasswordHash]
//   - [domain.User.CreatedAt]
//
// The repository rejects names containing only whitespace with
// [domain.ErrInvalidName].
//
// Returns database errors, including uniqueness violations for email and CPF.
func (u *UserRepo) Create(ctx context.Context, user domain.User) error {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	ctx, span := tracer.Start(ctx, "UserRepo.Create",
		trace.WithAttributes(attribute.String("user.id", user.ID.String())),
	)
	defer span.End()

	if strings.TrimSpace(user.Name) == "" {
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
		mapped := translateUserError(err)
		if !errors.Is(mapped, domain.ErrEmailAlreadyExists) && !errors.Is(mapped, domain.ErrCPFAlreadyExists) {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		return mapped
	}
	return nil
}

// Delete implements [ports.UserRepository].
//
// Delete removes the user identified by userID from PostgreSQL.
//
// Returns an error if the database query fails.
func (u *UserRepo) Delete(ctx context.Context, userID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	ctx, span := tracer.Start(ctx, "UserRepo.Delete",
		trace.WithAttributes(attribute.String("user.id", userID.String())),
	)
	defer span.End()

	if err := u.queries.DeleteUser(ctx, userID); err != nil {
		mapped := translateUserError(err)
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return mapped
	}
	return nil
}

// GetByEmail implements [ports.UserRepository].
//
// GetByEmail fetches a user by email, matching without regard to case, and
// maps it to [domain.User].
//
// Returns [domain.ErrNotFound] if no user matches email, or a database error
// if the query fails.
func (u *UserRepo) GetByEmail(ctx context.Context, email string) (domain.User, error) {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	ctx, span := tracer.Start(ctx, "UserRepo.GetByEmail")
	defer span.End()

	pgUser, err := u.queries.GetUserByEmail(ctx, email)
	if err != nil {
		mapped := translateUserError(err)
		if !errors.Is(mapped, domain.ErrNotFound) {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		return domain.User{}, mapped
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
		UpdatedAt:    updatedAt,
	}
	return user, nil
}

// GetByID implements [ports.UserRepository].
//
// GetByID fetches a user by userID from PostgreSQL and maps it to
// [domain.User].
//
// Returns an error if no user matches userID or if the query fails.
func (u *UserRepo) GetByID(ctx context.Context, userID uuid.UUID) (domain.User, error) {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	ctx, span := tracer.Start(ctx, "UserRepo.GetByID",
		trace.WithAttributes(attribute.String("user.id", userID.String())),
	)
	defer span.End()

	pgUser, err := u.queries.GetUserByID(ctx, userID)
	if err != nil {
		mapped := translateUserError(err)
		if !errors.Is(mapped, domain.ErrNotFound) {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		return domain.User{}, mapped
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
		UpdatedAt:    updatedAt,
	}
	return user, nil
}

// Update implements [ports.UserRepository].
//
// Update partially updates the user identified by [domain.User.ID] using the
// supplied [domain.User] fields. Empty name, CPF, and email values, and a nil
// password hash, leave the corresponding stored values unchanged. The query
// does not report whether a matching row was updated.
//
// Returns [domain.ErrInvalidName] for a whitespace-only name, or an error if
// the database query fails.
func (u *UserRepo) Update(ctx context.Context, user domain.User) error {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	ctx, span := tracer.Start(ctx, "UserRepo.Update",
		trace.WithAttributes(attribute.String("user.id", user.ID.String())),
	)
	defer span.End()

	if len(user.Name) > 0 && strings.TrimSpace(user.Name) == "" { //preventing whitespace-only (len>0 and when trimmed, is empty = just whitespace)
		return domain.ErrInvalidName
	}
	if err := u.queries.UpdateUser(ctx, postgresdb.UpdateUserParams{
		ID:           user.ID,
		Column1:      user.Name, //for some reason sqlc compiles this to Column1. check users.sql
		Column2:      pgtype.Text{String: user.CPF.String(), Valid: true},
		Column3:      user.Email.String(),
		PasswordHash: user.PasswordHash,
		UpdatedAt:    &user.UpdatedAt,
	}); err != nil {
		mapped := translateUserError(err)
		if !errors.Is(mapped, domain.ErrEmailAlreadyExists) && !errors.Is(mapped, domain.ErrCPFAlreadyExists) {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		return mapped
	}
	return nil
}
