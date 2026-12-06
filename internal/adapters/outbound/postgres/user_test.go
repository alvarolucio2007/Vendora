package postgres_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/postgres"
	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)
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
func TestUserRepo_Create(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	duplicatedID := uuid.New()
	duplicatedEmail := domain.Email("duplicate@example.com")
	duplicatedCPF := domain.CPF("87067123801")

	cleanupUsers(t, testDB)

	tests := []struct {
		name string // description of this test case
		// Named input parameters for receiver constructor.
		pool *pgxpool.Pool
		// Named input parameters for target function.
		user    domain.User
		wantErr bool
	}{
		{
			name: "should accept valid user",
			pool: testDB,
			user: domain.User{
				ID:           uuid.New(),
				Name:         "Valid User",
				CPF:          domain.CPF("70350483833"),
				Email:        domain.Email("valid@example.com"),
				PasswordHash: []byte("$2a$10$examplehashvalue12345678901234567890123456"),
				CreatedAt:    now,
			},
			wantErr: false,
		},
		{
			name: "should accept user with updated_at set",
			pool: testDB,
			user: domain.User{
				ID:           uuid.New(),
				Name:         "Updated User",
				CPF:          domain.CPF("05289412058"),
				Email:        domain.Email("updated@example.com"),
				PasswordHash: []byte("$2a$10$anotherhashvalue123456789012345678901234"),
				CreatedAt:    now,
				UpdatedAt:    &now,
			},
			wantErr: false,
		},
		{
			name: "should fail on duplicate email",
			pool: testDB,
			user: domain.User{
				ID:           uuid.New(),
				Name:         "Duplicate Email User",
				CPF:          domain.CPF("75174548898"),
				Email:        duplicatedEmail,
				PasswordHash: []byte("$2a$10$hashforduplicateemail12345678901234567890"),
				CreatedAt:    now,
			},
			wantErr: true,
		},
		{
			name: "should fail on duplicate CPF",
			pool: testDB,
			user: domain.User{
				ID:           uuid.New(),
				Name:         "Duplicate CPF User",
				CPF:          duplicatedCPF,
				Email:        domain.Email("unique-cpf-test@example.com"),
				PasswordHash: []byte("$2a$10$hashforduplicatecpf123456789012345678901"),
				CreatedAt:    now,
			},
			wantErr: true,
		},
		{
			name: "should fail on duplicate ID",
			pool: testDB,
			user: domain.User{
				ID:           duplicatedID,
				Name:         "Duplicate ID User",
				CPF:          domain.CPF("33730818821"),
				Email:        domain.Email("unique-id-test@example.com"),
				PasswordHash: []byte("$2a$10$hashforduplicateid1234567890123456789012"),
				CreatedAt:    now,
			},
			wantErr: true,
		},{
					name: "should fail when required email is empty",
					pool: testDB,
					user: domain.User{
						ID:           uuid.New(),
						Name:         "Missing Email User",
						CPF:          domain.CPF("33730818821"),
						Email:        domain.Email(""),
						PasswordHash: []byte("$2a$10$hashformissingemail123456789012345678901"),
						CreatedAt:    now,
					},
					wantErr: true,
				},
	}

	seedUser := domain.User{
		ID:           duplicatedID,
		Name:         "Seed User",
		CPF:          duplicatedCPF,
		Email:        duplicatedEmail,
		PasswordHash: []byte("$2a$10$seedhashvalue1234567890123456789012345678"),
		CreatedAt:    now,
	}
	require.NoError(t, postgres.NewUserRepo(testDB).Create(t.Context(), seedUser))

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := postgres.NewUserRepo(tt.pool)
			gotErr := u.Create(t.Context(), tt.user)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("Create() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("Create() succeeded unexpectedly")
			}
		})
	}
}
func TestUserRepo_Delete(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)

	existingID := uuid.New()
	existingUser := domain.User{
		ID:           existingID,
		Name:         "User To Delete",
		CPF:          domain.CPF("87067123801"),
		Email:        domain.Email("delete-me@example.com"),
		PasswordHash: []byte("$2a$10$examplehashvalue12345678901234567890123456"),
		CreatedAt:    now,
	}

	cleanupUsers(t, testDB)
	createUserTest(t, testDB, existingUser)

	tests := []struct {
		name string // description of this test case
		// Named input parameters for receiver constructor.
		pool *pgxpool.Pool
		// Named input parameters for target function.
		userID  uuid.UUID
		wantErr bool
	}{
		{
			name:    "should delete existing user",
			pool:    testDB,
			userID:  existingID,
			wantErr: false,
		},
		{
			name:    "should succeed when deleting non-existent user ID",
			pool:    testDB,
			userID:  uuid.New(),
			wantErr: false,
		},
		{
			name:    "should succeed when deleting already deleted user",
			pool:    testDB,
			userID:  existingID,
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := postgres.NewUserRepo(tt.pool)
			gotErr := u.Delete(t.Context(), tt.userID)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("Delete() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("Delete() succeeded unexpectedly")
			}
		})
	}
}
func TestUserRepo_GetByEmail(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)

	existingUser := domain.User{
		ID:           uuid.New(),
		Name:         "Existing User",
		CPF:          domain.CPF("87067123801"),
		Email:        domain.Email("existing@example.com"),
		PasswordHash: []byte("$2a$10$examplehashvalue12345678901234567890123456"),
		CreatedAt:    now,
	}

	cleanupUsers(t, testDB)
	createUserTest(t, testDB, existingUser)

	tests := []struct {
		name string // description of this test case
		// Named input parameters for receiver constructor.
		pool *pgxpool.Pool
		// Named input parameters for target function.
		email   string
		want    domain.User
		wantErr bool
	}{
		{
			name:    "should return user when email exists",
			pool:    testDB,
			email:   "existing@example.com",
			want:    existingUser,
			wantErr: false,
		},
		{
			name:    "should fail when email does not exist",
			pool:    testDB,
			email:   "notfound@example.com",
			want:    domain.User{},
			wantErr: true,
		},
		{
			name:    "should fail when email is empty",
			pool:    testDB,
			email:   "",
			want:    domain.User{},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := postgres.NewUserRepo(tt.pool)
			got, gotErr := u.GetByEmail(t.Context(), tt.email)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("GetByEmail() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("GetByEmail() succeeded unexpectedly")
			}
			if got.ID != tt.want.ID ||
				got.Name != tt.want.Name ||
				got.CPF != tt.want.CPF ||
				got.Email != tt.want.Email ||
				string(got.PasswordHash) != string(tt.want.PasswordHash) ||
				!got.CreatedAt.Equal(tt.want.CreatedAt) {
				t.Errorf("GetByEmail() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
func TestUserRepo_GetByID(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)

	existingID := uuid.New()
	existingUser := domain.User{
		ID:           existingID,
		Name:         "Existing User",
		CPF:          domain.CPF("87067123801"),
		Email:        domain.Email("existing-by-id@example.com"),
		PasswordHash: []byte("$2a$10$examplehashvalue12345678901234567890123456"),
		CreatedAt:    now,
	}

	cleanupUsers(t, testDB)
	createUserTest(t, testDB, existingUser)

	tests := []struct {
		name string // description of this test case
		// Named input parameters for receiver constructor.
		pool *pgxpool.Pool
		// Named input parameters for target function.
		userID  uuid.UUID
		want    domain.User
		wantErr bool
	}{
		{
			name:    "should return user when ID exists",
			pool:    testDB,
			userID:  existingID,
			want:    existingUser,
			wantErr: false,
		},
		{
			name:    "should fail when ID does not exist",
			pool:    testDB,
			userID:  uuid.New(),
			want:    domain.User{},
			wantErr: true,
		},
		{
			name:    "should fail when ID is uuid.Nil",
			pool:    testDB,
			userID:  uuid.Nil(),
			want:    domain.User{},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := postgres.NewUserRepo(tt.pool)
			got, gotErr := u.GetByID(t.Context(), tt.userID)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("GetByID() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("GetByID() succeeded unexpectedly")
			}
			if got.ID != tt.want.ID ||
				got.Name != tt.want.Name ||
				got.CPF != tt.want.CPF ||
				got.Email != tt.want.Email ||
				string(got.PasswordHash) != string(tt.want.PasswordHash) ||
				!got.CreatedAt.Equal(tt.want.CreatedAt) {
				t.Errorf("GetByID() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
func TestUserRepo_Update(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	updatedAt := now.Add(5 * time.Minute)

	targetID := uuid.New()
	initialUser := domain.User{
		ID:           targetID,
		Name:         "Initial User",
		CPF:          domain.CPF("87067123801"),
		Email:        domain.Email("initial@example.com"),
		PasswordHash: []byte("$2a$10$initialhashvalue123456789012345678901234"),
		CreatedAt:    now,
	}

	otherID := uuid.New()
	otherUser := domain.User{
		ID:           otherID,
		Name:         "Other User",
		CPF:          domain.CPF("70350483833"),
		Email:        domain.Email("other@example.com"),
		PasswordHash: []byte("$2a$10$otherhashvalue12345678901234567890123456"),
		CreatedAt:    now,
	}

	cleanupUsers(t, testDB)
	createUserTest(t, testDB, initialUser)
	createUserTest(t, testDB, otherUser)

	tests := []struct {
		name string // description of this test case
		// Named input parameters for receiver constructor.
		pool *pgxpool.Pool
		// Named input parameters for target function.
		user    domain.User
		wantErr bool
	}{
		{
			name: "should update existing user",
			pool: testDB,
			user: domain.User{
				ID:           targetID,
				Name:         "Updated User",
				CPF:          domain.CPF("05289412058"),
				Email:        domain.Email("updated@example.com"),
				PasswordHash: []byte("$2a$10$updatedhashvalue123456789012345678901234"),
				CreatedAt:    now,
				UpdatedAt:    &updatedAt,
			},
			wantErr: false,
		},
		{
			name: "should fail when email already belongs to another user",
			pool: testDB,
			user: domain.User{
				ID:           targetID,
				Name:         "Conflict Email User",
				CPF:          domain.CPF("75174548898"),
				Email:        otherUser.Email,
				PasswordHash: []byte("$2a$10$conflictemailhash1234567890123456789012"),
				CreatedAt:    now,
				UpdatedAt:    &updatedAt,
			},
			wantErr: true,
		},
		{
			name: "should fail when CPF already belongs to another user",
			pool: testDB,
			user: domain.User{
				ID:           targetID,
				Name:         "Conflict CPF User",
				CPF:          otherUser.CPF,
				Email:        domain.Email("conflict-cpf@example.com"),
				PasswordHash: []byte("$2a$10$conflictcpfhash12345678901234567890123"),
				CreatedAt:    now,
				UpdatedAt:    &updatedAt,
			},
			wantErr: true,
		},
		{
			name: "should fail when name is empty",
			pool: testDB,
			user: domain.User{
				ID:           targetID,
				Name:         "",
				CPF:          domain.CPF("33730818821"),
				Email:        domain.Email("empty-name@example.com"),
				PasswordHash: []byte("$2a$10$emptynamehash1234567890123456789012345"),
				CreatedAt:    now,
				UpdatedAt:    &updatedAt,
			},
			wantErr: true,
		},
		{
			name: "should not fail when updating non-existent user ID",
			pool: testDB,
			user: domain.User{
				ID:           uuid.New(),
				Name:         "Ghost User",
				CPF:          domain.CPF("52998224725"),
				Email:        domain.Email("ghost@example.com"),
				PasswordHash: []byte("$2a$10$ghosthashvalue1234567890123456789012345"),
				CreatedAt:    now,
				UpdatedAt:    &updatedAt,
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := postgres.NewUserRepo(tt.pool)
			gotErr := u.Update(t.Context(), tt.user)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("Update() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("Update() succeeded unexpectedly")
			}
		})
	}
}
