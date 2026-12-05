package postgres

import (
	"context"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/postgres/postgresdb"
	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/alvarolucio2007/vendora/internal/platform"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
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
func (u *UserRepo) Create(ctx context.Context, user domain.User) error {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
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
func (u *UserRepo) Delete(ctx context.Context, userID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	if err := u.queries.DeleteUser(ctx, userID); err != nil {
		return err
	}
	return nil
}

// GetByEmail implements [ports.UserRepository].
func (u *UserRepo) GetByEmail(ctx context.Context, email string) (domain.User, error) {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	pgUser, err := u.queries.GetUserByEmail(ctx, email)
	if err != nil {
		return domain.User{}, err
	}
	user := domain.User{
		ID:           uuid.UUID(pgUser.ID),
		Name:         pgUser.Name,
		CPF:          domain.CPF(pgUser.Cpf.String),
		Email:        domain.Email(pgUser.Email),
		PasswordHash: pgUser.PasswordHash,
		CreatedAt:    pgUser.CreatedAt.Time,
	}
	return user, nil
}

// GetByID implements [ports.UserRepository].
func (u *UserRepo) GetByID(ctx context.Context, userID uuid.UUID) (domain.User, error) {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	pgUser, err := u.queries.GetUserByID(ctx, userID)
	if err != nil {
		return domain.User{}, err
	}
	user := domain.User{
		ID:           pgUser.ID,
		Name:         pgUser.Name,
		CPF:          domain.CPF(pgUser.Cpf.String),
		Email:        domain.Email(pgUser.Email),
		PasswordHash: pgUser.PasswordHash,
		CreatedAt:    pgUser.CreatedAt.Time,
	}
	return user, nil
}

// Update implements [ports.UserRepository].
func (u *UserRepo) Update(ctx context.Context, user domain.User) error {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	if err := u.queries.UpdateUser(ctx, postgresdb.UpdateUserParams{
		ID:           user.ID,
		Name:         user.Name,
		Cpf:          pgtype.Text{String: user.CPF.String(), Valid: true},
		Email:        user.Email.String(),
		PasswordHash: user.PasswordHash,
		UpdatedAt:    &user.UpdatedAt,
	}); err != nil {
		return err
	}
	return nil
}
