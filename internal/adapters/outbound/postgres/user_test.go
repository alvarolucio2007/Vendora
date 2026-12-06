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

	tests := []struct {
		name string // description of this test case
		// Named input parameters for receiver constructor.
		pool *pgxpool.Pool
		// Named input parameters for target function.
		ctx     context.Context
		user    domain.User
		wantErr bool
	}{
		{
			name: "should accept valid user",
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
			wantErr: false,
		},
		{
			name: "should accept user with updated_at set",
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
			wantErr: false,
		},
		{
			name: "should accept user with empty password hash bytes when not empty bytes",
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
			wantErr: false,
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
			wantErr: true,
		},
		{
			name: "should fail on duplicate email with different case",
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
			wantErr: true,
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
			wantErr: true,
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
			wantErr: true,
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
			wantErr: true,
		},
		{
			name: "should fail when name contains only whitespace",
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
			wantErr: true,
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
			wantErr: true,
		},
		{
			name: "should fail when context is already canceled",
			pool: testDB,
			ctx:  createCanceledContext(t),
			user: domain.User{
				ID:           uuid.New(),
				Name:         "Canceled Context User",
				CPF:          domain.CPF("66699933310"),
				Email:        domain.Email("canceled-create@example.com"),
				PasswordHash: []byte("$2a$10$hashforcanceled1234567890123456789012345"),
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
			gotErr := u.Create(tt.ctx, tt.user)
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
		ctx     context.Context
		userID  uuid.UUID
		wantErr bool
	}{
		{
			name:    "should delete existing user",
			pool:    testDB,
			ctx:     t.Context(),
			userID:  existingID,
			wantErr: false,
		},
		{
			name:    "should succeed when deleting non-existent user ID",
			pool:    testDB,
			ctx:     t.Context(),
			userID:  uuid.New(),
			wantErr: false,
		},
		{
			name:    "should succeed when deleting already deleted user",
			pool:    testDB,
			ctx:     t.Context(),
			userID:  existingID,
			wantErr: false,
		},
		{
			name:    "should succeed when deleting uuid.Nil",
			pool:    testDB,
			ctx:     t.Context(),
			userID:  uuid.Nil(),
			wantErr: false,
		},
		{
			name:    "should fail when context is already canceled",
			pool:    testDB,
			ctx:     createCanceledContext(t),
			userID:  existingID,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := postgres.NewUserRepo(tt.pool)
			gotErr := u.Delete(tt.ctx, tt.userID)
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
		ctx     context.Context
		email   string
		want    domain.User
		wantErr bool
	}{
		{
			name:    "should return user when email exists",
			pool:    testDB,
			ctx:     t.Context(),
			email:   "existing@example.com",
			want:    existingUser,
			wantErr: false,
		},
		{
			name:    "should fail when email does not exist",
			pool:    testDB,
			ctx:     t.Context(),
			email:   "notfound@example.com",
			want:    domain.User{},
			wantErr: true,
		},
		{
			name:    "should fail when email is empty",
			pool:    testDB,
			ctx:     t.Context(),
			email:   "",
			want:    domain.User{},
			wantErr: true,
		},
		{
			name:    "should fail when email has leading or trailing spaces",
			pool:    testDB,
			ctx:     t.Context(),
			email:   "  existing@example.com  ",
			want:    domain.User{},
			wantErr: true,
		},
		{
			name:    "should fail when context is already canceled",
			pool:    testDB,
			ctx:     createCanceledContext(t),
			email:   "existing@example.com",
			want:    domain.User{},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := postgres.NewUserRepo(tt.pool)
			got, gotErr := u.GetByEmail(tt.ctx, tt.email)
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
		ctx     context.Context
		userID  uuid.UUID
		want    domain.User
		wantErr bool
	}{
		{
			name:    "should return user when ID exists",
			pool:    testDB,
			ctx:     t.Context(),
			userID:  existingID,
			want:    existingUser,
			wantErr: false,
		},
		{
			name:    "should fail when ID does not exist",
			pool:    testDB,
			ctx:     t.Context(),
			userID:  uuid.New(),
			want:    domain.User{},
			wantErr: true,
		},
		{
			name:    "should fail when ID is uuid.Nil",
			pool:    testDB,
			ctx:     t.Context(),
			userID:  uuid.Nil(),
			want:    domain.User{},
			wantErr: true,
		},
		{
			name:    "should fail when context is already canceled",
			pool:    testDB,
			ctx:     createCanceledContext(t),
			userID:  existingID,
			want:    domain.User{},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := postgres.NewUserRepo(tt.pool)
			got, gotErr := u.GetByID(tt.ctx, tt.userID)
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
		ctx     context.Context
		user    domain.User
		wantErr bool
	}{
		{
			name: "should update existing user",
			pool: testDB,
			ctx:  t.Context(),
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
			ctx:  t.Context(),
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
			name: "should fail when email conflicts with another user in different case",
			pool: testDB,
			ctx:  t.Context(),
			user: domain.User{
				ID:           targetID,
				Name:         "Conflict Case Email User",
				CPF:          domain.CPF("24982564040"),
				Email:        domain.Email("OTHER@EXAMPLE.COM"),
				PasswordHash: []byte("$2a$10$conflictcaseemail123456789012345678901"),
				CreatedAt:    now,
				UpdatedAt:    &updatedAt,
			},
			wantErr: true,
		},
		{
			name: "should fail when CPF already belongs to another user",
			pool: testDB,
			ctx:  t.Context(),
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
			ctx:  t.Context(),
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
			name: "should fail when name contains only whitespace",
			pool: testDB,
			ctx:  t.Context(),
			user: domain.User{
				ID:           targetID,
				Name:         "   \t\n  ",
				CPF:          domain.CPF("11144477735"),
				Email:        domain.Email("space-name-update@example.com"),
				PasswordHash: []byte("$2a$10$spacenameupdate1234567890123456789012"),
				CreatedAt:    now,
				UpdatedAt:    &updatedAt,
			},
			wantErr: true,
		},
		{
			name: "should fail when CPF format is invalid",
			pool: testDB,
			ctx:  t.Context(),
			user: domain.User{
				ID:           targetID,
				Name:         "Invalid CPF Update",
				CPF:          domain.CPF("999"),
				Email:        domain.Email("invalid-cpf-update@example.com"),
				PasswordHash: []byte("$2a$10$invalidcpfupdate123456789012345678901"),
				CreatedAt:    now,
				UpdatedAt:    &updatedAt,
			},
			wantErr: true,
		},
		{
			name: "should not fail when updating non-existent user ID",
			pool: testDB,
			ctx:  t.Context(),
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
		{
			name: "should fail when context is already canceled",
			pool: testDB,
			ctx:  createCanceledContext(t),
			user: domain.User{
				ID:           targetID,
				Name:         "Canceled Context Update",
				CPF:          domain.CPF("22255588809"),
				Email:        domain.Email("canceled-update@example.com"),
				PasswordHash: []byte("$2a$10$canceledupdate123456789012345678901234"),
				CreatedAt:    now,
				UpdatedAt:    &updatedAt,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := postgres.NewUserRepo(tt.pool)
			gotErr := u.Update(tt.ctx, tt.user)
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
