package postgres_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/postgres"
	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func assertUserEqual(t *testing.T, want, got domain.User) {
	t.Helper()
	require.Equal(t, want.ID, got.ID)
	require.Equal(t, want.Name, got.Name)
	require.Equal(t, want.CPF, got.CPF)
	require.Equal(t, want.Email, got.Email)
	require.True(t, bytes.Equal(want.PasswordHash, got.PasswordHash),
		"PasswordHash mismatch: want %x, got %x", want.PasswordHash, got.PasswordHash)
	require.True(t, want.CreatedAt.Equal(got.CreatedAt),
		"CreatedAt mismatch: want %v, got %v", want.CreatedAt, got.CreatedAt)
	if want.UpdatedAt == nil {
		require.Nil(t, got.UpdatedAt)
	} else {
		require.NotNil(t, got.UpdatedAt)
		require.True(t, want.UpdatedAt.Equal(*got.UpdatedAt),
			"UpdatedAt mismatch: want %v, got %v", *want.UpdatedAt, *got.UpdatedAt)
	}
}

func mustDeleteUser(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
	t.Helper()
	require.NoError(t, postgres.NewUserRepo(pool).Delete(t.Context(), id))
}
func createUserTest(t *testing.T, pool *pgxpool.Pool, user domain.User) {
	t.Helper()
	r := postgres.NewUserRepo(pool)
	err := r.Create(t.Context(), user)
	require.NoError(t, err)
}
func cleanupUsers(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		_, err := pool.Exec(ctx, "TRUNCATE TABLE users RESTART IDENTITY CASCADE")
		require.NoError(t, err)
	})
}
func createCanceledContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	return ctx
}

func TestUserRepo_Create(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	duplicatedID := uuid.New()
	duplicatedEmail := domain.Email("duplicate@example.com")
	duplicatedCPF := domain.CPF("87067123801")

	cleanupUsers(t, testDB)

	seedUser := domain.User{
		ID:           duplicatedID,
		Name:         "Seed User",
		CPF:          duplicatedCPF,
		Email:        duplicatedEmail,
		PasswordHash: []byte("$2a$10$seedhashvalue1234567890123456789012345678"),
		CreatedAt:    now,
	}
	createUserTest(t, testDB, seedUser)

	tests := []struct {
		name    string
		pool    *pgxpool.Pool
		ctx     context.Context
		user    domain.User
		wantErr error
		verify  func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID)
	}{
		{
			name: "should persist a valid user",
			pool: testDB,
			ctx:  t.Context(),
			user: domain.User{
				ID:           uuid.New(),
				Name:         "Valid User",
				CPF:          domain.CPF("70350483833"),
				Email:        domain.Email("valid@example.com"),
				PasswordHash: []byte("$2a$10$examplehashvalue12345678901234567890123456"),
				CreatedAt:    now,
			},
			verify: func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
				got, err := postgres.NewUserRepo(pool).GetByID(t.Context(), id)
				require.NoError(t, err)
				require.Equal(t, "Valid User", got.Name)
				require.Equal(t, domain.CPF("70350483833"), got.CPF)
				require.Equal(t, domain.Email("valid@example.com"), got.Email)
				require.True(t, got.CreatedAt.Equal(now))
				require.Nil(t, got.UpdatedAt)
			},
		},
		{
			name: "should ignore provided UpdatedAt on insert",
			pool: testDB,
			ctx:  t.Context(),
			user: domain.User{
				ID:           uuid.New(),
				Name:         "Updated User",
				CPF:          domain.CPF("05289412058"),
				Email:        domain.Email("updated@example.com"),
				PasswordHash: []byte("$2a$10$anotherhashvalue123456789012345678901234"),
				CreatedAt:    now,
				UpdatedAt:    &now,
			},
			verify: func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
				got, err := postgres.NewUserRepo(pool).GetByID(t.Context(), id)
				require.NoError(t, err)
				require.Nil(t, got.UpdatedAt)
			},
		},
		{
			name: "should accept empty (but non-nil) password hash",
			pool: testDB,
			ctx:  t.Context(),
			user: domain.User{
				ID:           uuid.New(),
				Name:         "Empty Hash User",
				CPF:          domain.CPF("52998224725"),
				Email:        domain.Email("empty-hash@example.com"),
				PasswordHash: []byte{},
				CreatedAt:    now,
			},
			verify: func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
				got, err := postgres.NewUserRepo(pool).GetByID(t.Context(), id)
				require.NoError(t, err)
				require.Empty(t, got.PasswordHash)
			},
		},
		{
			name: "should fail on duplicate email",
			pool: testDB,
			ctx:  t.Context(),
			user: domain.User{
				ID:           uuid.New(),
				Name:         "Duplicate Email User",
				CPF:          domain.CPF("75174548898"),
				Email:        duplicatedEmail,
				PasswordHash: []byte("$2a$10$hashforduplicateemail12345678901234567890"),
				CreatedAt:    now,
			},
			wantErr: domain.ErrEmailAlreadyExists, // Validando translateError
		},
		{
			name: "should fail on duplicate email in different case",
			pool: testDB,
			ctx:  t.Context(),
			user: domain.User{
				ID:           uuid.New(),
				Name:         "Duplicate Case Email User",
				CPF:          domain.CPF("24982564040"),
				Email:        domain.Email("DUPLICATE@EXAMPLE.COM"),
				PasswordHash: []byte("$2a$10$hashfordupcaseemail123456789012345678901"),
				CreatedAt:    now,
			},
			wantErr: domain.ErrEmailAlreadyExists, // Validando translateError (lowercase constraint)
		},
		{
			name: "should fail on duplicate CPF",
			pool: testDB,
			ctx:  t.Context(),
			user: domain.User{
				ID:           uuid.New(),
				Name:         "Duplicate CPF User",
				CPF:          duplicatedCPF,
				Email:        domain.Email("unique-cpf-test@example.com"),
				PasswordHash: []byte("$2a$10$hashforduplicatecpf123456789012345678901"),
				CreatedAt:    now,
			},
			wantErr: domain.ErrCPFAlreadyExists, // Validando translateError
		},
		{
			name: "should fail on duplicate ID",
			pool: testDB,
			ctx:  t.Context(),
			user: domain.User{
				ID:           duplicatedID,
				Name:         "Duplicate ID User",
				CPF:          domain.CPF("33730818821"),
				Email:        domain.Email("unique-id-test@example.com"),
				PasswordHash: []byte("$2a$10$hashforduplicateid1234567890123456789012"),
				CreatedAt:    now,
			},
			// Como o ID é PRIMARY KEY, o PGError não bate nas constraints de email/cpf,
			// então translateError deixa passar o erro cru do banco.
			wantErr: errors.New("duplicate key value violates unique constraint"),
		},
		{
			name: "should fail when name is empty",
			pool: testDB,
			ctx:  t.Context(),
			user: domain.User{
				ID:           uuid.New(),
				Name:         "",
				CPF:          domain.CPF("11144477735"),
				Email:        domain.Email("empty-name@example.com"),
				PasswordHash: []byte("$2a$10$hashforemptyname123456789012345678901234"),
				CreatedAt:    now,
			},
			wantErr: domain.ErrInvalidName,
		},
		{
			name: "should fail when name is whitespace-only",
			pool: testDB,
			ctx:  t.Context(),
			user: domain.User{
				ID:           uuid.New(),
				Name:         "   \t\n  ",
				CPF:          domain.CPF("22255588809"),
				Email:        domain.Email("space-name@example.com"),
				PasswordHash: []byte("$2a$10$hashforspacename12345678901234567890123"),
				CreatedAt:    now,
			},
			wantErr: domain.ErrInvalidName,
		},
		{
			name: "should fail when CPF does not have 11 digits",
			pool: testDB,
			ctx:  t.Context(),
			user: domain.User{
				ID:           uuid.New(),
				Name:         "Invalid CPF User",
				CPF:          domain.CPF("12345"),
				Email:        domain.Email("invalid-cpf@example.com"),
				PasswordHash: []byte("$2a$10$hashforinvalidcpf12345678901234567890123"),
				CreatedAt:    now,
			},
			wantErr: domain.ErrInvalidCPF,
		},
		{
			name:    "should fail when context is canceled",
			pool:    testDB,
			ctx:     createCanceledContext(t),
			user: domain.User{
				ID:           uuid.New(),
				Name:         "Canceled Context User",
				CPF:          domain.CPF("66699933310"),
				Email:        domain.Email("canceled-create@example.com"),
				PasswordHash: []byte("$2a$10$hashforcanceled1234567890123456789012345"),
				CreatedAt:    now,
			},
			wantErr: context.Canceled,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := postgres.NewUserRepo(tt.pool)
			gotErr := u.Create(tt.ctx, tt.user)

			if tt.wantErr != nil {
				require.Error(t, gotErr)
				// Se não for erro de contexto, usamos Contains para ignorar detalhes do driver
				if !errors.Is(tt.wantErr, context.Canceled) {
					require.ErrorContains(t, gotErr, tt.wantErr.Error())
				} else {
					require.ErrorIs(t, gotErr, tt.wantErr)
				}
				return
			}

			require.NoError(t, gotErr)
			if tt.verify != nil {
				tt.verify(t, tt.pool, tt.user.ID)
			}
		})
	}
}

func TestUserRepo_GetByID(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	existingID := uuid.New()
	existingUser := domain.User{
		ID: existingID, Name: "Existing User", CPF: domain.CPF("87067123801"),
		Email: domain.Email("existing-by-id@example.com"), PasswordHash: []byte("hash"), CreatedAt: now,
	}

	cleanupUsers(t, testDB)
	createUserTest(t, testDB, existingUser)

	tests := []struct {
		name    string
		userID  uuid.UUID
		want    *domain.User
		wantErr error
	}{
		{
			name: "should return user when ID exists", userID: existingID, want: &existingUser,
		},
		{
			name: "should return ErrNotFound when ID does not exist", userID: uuid.New(), wantErr: domain.ErrNotFound, // Validando translateError
		},
		{
			name: "should return ErrNotFound when ID is uuid.Nil", userID: uuid.Nil(), wantErr: domain.ErrNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := postgres.NewUserRepo(testDB)
			got, gotErr := u.GetByID(t.Context(), tt.userID)

			if tt.wantErr != nil {
				require.ErrorIs(t, gotErr, tt.wantErr) // Validando que translateError mapeou!
				return
			}

			require.NoError(t, gotErr)
			assertUserEqual(t, *tt.want, got)
		})
	}
}

func TestUserRepo_Update(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	updatedAt := now.Add(5 * time.Minute)

	updateTargetID := uuid.New()
	updateTarget := domain.User{
		ID: updateTargetID, Name: "Initial User", CPF: domain.CPF("87067123801"),
		Email: domain.Email("initial@example.com"), PasswordHash: []byte("initial"), CreatedAt: now,
	}

	partialTargetID := uuid.New()
	partialTarget := domain.User{
		ID: partialTargetID, Name: "Partial User", CPF: domain.CPF("75174548898"),
		Email: domain.Email("partial@example.com"), PasswordHash: []byte("partial"), CreatedAt: now,
	}

	cleanupUsers(t, testDB)
	createUserTest(t, testDB, updateTarget)
	createUserTest(t, testDB, partialTarget)

	tests := []struct {
		name    string
		user    domain.User
		wantErr error
		verify  func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID)
	}{
		{
			name: "should update all mutable fields",
			user: domain.User{
				ID: updateTargetID, Name: "Updated User", CPF: domain.CPF("05289412058"),
				Email: domain.Email("updated@example.com"), PasswordHash: []byte("updated"), UpdatedAt: &updatedAt,
			},
			verify: func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
				got, _ := postgres.NewUserRepo(pool).GetByID(t.Context(), id)
				require.Equal(t, "Updated User", got.Name)
				require.Equal(t, domain.Email("updated@example.com"), got.Email)
				require.NotNil(t, got.UpdatedAt)
			},
		},
		{
			name: "should perform partial update without wiping omitted fields",
			user: domain.User{
				ID: partialTargetID,
				Name: "New Name Only",
				UpdatedAt: &updatedAt,
			},
			verify: func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
				got, _ := postgres.NewUserRepo(pool).GetByID(t.Context(), id)
				require.Equal(t, "New Name Only", got.Name)
				require.Equal(t, domain.Email("partial@example.com"), got.Email) // Preservado
				require.Equal(t, domain.CPF("75174548898"), got.CPF)             // Preservado
				require.Equal(t, []byte("partial"), got.PasswordHash)            // Preservado
			},
		},
		{
			name: "should fail when name is whitespace-only",
			user: domain.User{
				ID: updateTargetID, Name: "   \t\n  ", UpdatedAt: &updatedAt,
			},
			wantErr: domain.ErrInvalidName,
		},
		{
			name: "should not fail on non-existent user ID (idempotent update)",
			user: domain.User{
				ID: uuid.New(), Name: "Ghost User", UpdatedAt: &updatedAt,
			},
			verify: func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
				_, err := postgres.NewUserRepo(pool).GetByID(t.Context(), id)
				require.ErrorIs(t, err, domain.ErrNotFound)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := postgres.NewUserRepo(testDB)
			gotErr := u.Update(t.Context(), tt.user)

			if tt.wantErr != nil {
				require.ErrorIs(t, gotErr, tt.wantErr)
				return
			}

			require.NoError(t, gotErr)
			if tt.verify != nil {
				tt.verify(t, testDB, tt.user.ID)
			}
		})
	}
}
