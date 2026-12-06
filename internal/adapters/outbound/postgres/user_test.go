package postgres_test

import (
	"bytes"
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/postgres"
	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

// assertUserEqual compares two domain.User field by field, handling the
// optional UpdatedAt pointer and the nullable-behavior of PasswordHash bytes.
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
		wantErr bool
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
				require.Nil(t, got.UpdatedAt) // Create não persiste UpdatedAt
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
			wantErr: true,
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
			wantErr: true,
		},
	}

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
			if tt.verify != nil {
				tt.verify(t, tt.pool, tt.user.ID)
			}
		})
	}
}

func TestUserRepo_Delete(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)

	deleteMeID := uuid.New()
	deleteMeUser := domain.User{
		ID:           deleteMeID,
		Name:         "User To Delete",
		CPF:          domain.CPF("87067123801"),
		Email:        domain.Email("delete-me@example.com"),
		PasswordHash: []byte("$2a$10$examplehashvalue12345678901234567890123456"),
		CreatedAt:    now,
	}

	alreadyDeletedID := uuid.New()
	alreadyDeletedUser := domain.User{
		ID:           alreadyDeletedID,
		Name:         "Already Deleted User",
		CPF:          domain.CPF("70350483833"),
		Email:        domain.Email("already-deleted@example.com"),
		PasswordHash: []byte("$2a$10$alreadydeleted1234567890123456789012345"),
		CreatedAt:    now,
	}

	canceledCtxID := uuid.New()
	canceledCtxUser := domain.User{
		ID:           canceledCtxID,
		Name:         "Canceled Context User",
		CPF:          domain.CPF("05289412058"),
		Email:        domain.Email("canceled-delete@example.com"),
		PasswordHash: []byte("$2a$10$canceleddelete1234567890123456789012345"),
		CreatedAt:    now,
	}

	cleanupUsers(t, testDB)
	createUserTest(t, testDB, deleteMeUser)
	createUserTest(t, testDB, alreadyDeletedUser)
	createUserTest(t, testDB, canceledCtxUser)

	// Pre-delete so the "already deleted" case is self-contained
	mustDeleteUser(t, testDB, alreadyDeletedID)

	tests := []struct {
		name    string
		pool    *pgxpool.Pool
		ctx     context.Context
		userID  uuid.UUID
		wantErr bool
		verify  func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID)
	}{
		{
			name:   "should delete existing user",
			pool:   testDB,
			ctx:    t.Context(),
			userID: deleteMeID,
			verify: func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
				_, err := postgres.NewUserRepo(pool).GetByID(t.Context(), id)
				require.Error(t, err)
			},
		},
		{
			name:   "should not fail on non-existent user",
			pool:   testDB,
			ctx:    t.Context(),
			userID: uuid.New(),
			verify: func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
				_, err := postgres.NewUserRepo(pool).GetByID(t.Context(), id)
				require.Error(t, err)
			},
		},
		{
			name:   "should not fail on already deleted user (idempotent)",
			pool:   testDB,
			ctx:    t.Context(),
			userID: alreadyDeletedID,
		},
		{
			name:    "should fail when context is canceled",
			pool:    testDB,
			ctx:     createCanceledContext(t),
			userID:  canceledCtxID,
			wantErr: true,
			verify: func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
				// User must still exist
				_, err := postgres.NewUserRepo(pool).GetByID(t.Context(), id)
				require.NoError(t, err)
			},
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
			if tt.verify != nil {
				tt.verify(t, tt.pool, tt.userID)
			}
		})
	}
}
func TestUserRepo_Delete_WithOrders(t *testing.T) {
	cleanupOrdersAndUsers(t, testDB)

	user := seedOrderUser(t, testDB)
	createOrderTest(t, testDB, newTestOrder(user.ID, domain.StatusPending, 100, time.Now().UTC()))

	err := postgres.NewUserRepo(testDB).Delete(t.Context(), user.ID)
	require.Error(t, err, "delete should fail when the user has orders (FK violation)")

	// User must still exist
	_, getErr := postgres.NewUserRepo(testDB).GetByID(t.Context(), user.ID)
	require.NoError(t, getErr)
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
		name    string
		pool    *pgxpool.Pool
		ctx     context.Context
		email   string
		want    *domain.User
		wantErr bool
	}{
		{
			name:  "should return user when email exists",
			pool:  testDB,
			ctx:   t.Context(),
			email: "existing@example.com",
			want:  &existingUser,
		},
		{
			name:  "should return user regardless of email case",
			pool:  testDB,
			ctx:   t.Context(),
			email: "EXISTING@EXAMPLE.COM",
			want:  &existingUser,
		},
		{
			name:    "should fail when email does not exist",
			pool:    testDB,
			ctx:     t.Context(),
			email:   "notfound@example.com",
			wantErr: true,
		},
		{
			name:    "should fail when email is empty",
			pool:    testDB,
			ctx:     t.Context(),
			email:   "",
			wantErr: true,
		},
		{
			name:    "should fail when email has leading or trailing spaces",
			pool:    testDB,
			ctx:     t.Context(),
			email:   "  existing@example.com  ",
			wantErr: true,
		},
		{
			name:    "should fail when context is canceled",
			pool:    testDB,
			ctx:     createCanceledContext(t),
			email:   "existing@example.com",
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
			assertUserEqual(t, *tt.want, got)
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
		name    string
		pool    *pgxpool.Pool
		ctx     context.Context
		userID  uuid.UUID
		want    *domain.User
		wantErr bool
	}{
		{
			name:   "should return user when ID exists",
			pool:   testDB,
			ctx:    t.Context(),
			userID: existingID,
			want:   &existingUser,
		},
		{
			name:    "should fail when ID does not exist",
			pool:    testDB,
			ctx:     t.Context(),
			userID:  uuid.New(),
			wantErr: true,
		},
		{
			name:    "should fail when ID is uuid.Nil",
			pool:    testDB,
			ctx:     t.Context(),
			userID:  uuid.Nil(),
			wantErr: true,
		},
		{
			name:    "should fail when context is canceled",
			pool:    testDB,
			ctx:     createCanceledContext(t),
			userID:  existingID,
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
			assertUserEqual(t, *tt.want, got)
		})
	}
}

func TestUserRepo_Update(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	updatedAt := now.Add(5 * time.Minute)

	// Happy-path target: will be updated by the first subtest
	updateTargetID := uuid.New()
	updateTarget := domain.User{
		ID:           updateTargetID,
		Name:         "Initial User",
		CPF:          domain.CPF("87067123801"),
		Email:        domain.Email("initial@example.com"),
		PasswordHash: []byte("$2a$10$initialhashvalue123456789012345678901234"),
		CreatedAt:    now,
	}

	// "Other" user used for uniqueness conflicts
	otherUserID := uuid.New()
	otherUser := domain.User{
		ID:           otherUserID,
		Name:         "Other User",
		CPF:          domain.CPF("70350483833"),
		Email:        domain.Email("other@example.com"),
		PasswordHash: []byte("$2a$10$otherhashvalue12345678901234567890123456"),
		CreatedAt:    now,
	}

	// Target for conflict/failure tests (never changes since tests fail)
	conflictTargetID := uuid.New()
	conflictTarget := domain.User{
		ID:           conflictTargetID,
		Name:         "Conflict Target",
		CPF:          domain.CPF("52998224725"),
		Email:        domain.Email("conflict-target@example.com"),
		PasswordHash: []byte("$2a$10$conflicttarget1234567890123456789012345"),
		CreatedAt:    now,
	}

	// Target for "same email, same user" edge case
	sameEmailTargetID := uuid.New()
	sameEmailTarget := domain.User{
		ID:           sameEmailTargetID,
		Name:         "Same Email Target",
		CPF:          domain.CPF("75174548898"),
		Email:        domain.Email("same-email@example.com"),
		PasswordHash: []byte("$2a$10$sameemailtarget123456789012345678901234"),
		CreatedAt:    now,
	}

	cleanupUsers(t, testDB)
	createUserTest(t, testDB, updateTarget)
	createUserTest(t, testDB, otherUser)
	createUserTest(t, testDB, conflictTarget)
	createUserTest(t, testDB, sameEmailTarget)

	tests := []struct {
		name    string
		pool    *pgxpool.Pool
		ctx     context.Context
		user    domain.User
		wantErr bool
		verify  func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID)
	}{
		{
			name: "should update mutable fields and set updated_at",
			pool: testDB,
			ctx:  t.Context(),
			user: domain.User{
				ID:           updateTargetID,
				Name:         "Updated User",
				CPF:          domain.CPF("05289412058"),
				Email:        domain.Email("updated@example.com"),
				PasswordHash: []byte("$2a$10$updatedhashvalue123456789012345678901234"),
				CreatedAt:    now,
				UpdatedAt:    &updatedAt,
			},
			verify: func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
				got, err := postgres.NewUserRepo(pool).GetByID(t.Context(), id)
				require.NoError(t, err)
				require.Equal(t, "Updated User", got.Name)
				require.Equal(t, domain.CPF("05289412058"), got.CPF)
				require.Equal(t, domain.Email("updated@example.com"), got.Email)
				require.NotNil(t, got.UpdatedAt)
				require.True(t, got.UpdatedAt.Equal(updatedAt))
			},
		},
		{
			name: "should allow update keeping the same email and CPF",
			pool: testDB,
			ctx:  t.Context(),
			user: domain.User{
				ID:           sameEmailTargetID,
				Name:         "Same Email Target Renamed",
				CPF:          sameEmailTarget.CPF,
				Email:        sameEmailTarget.Email,
				PasswordHash: []byte("$2a$10$newsameemailhash1234567890123456789012"),
				CreatedAt:    now,
				UpdatedAt:    &updatedAt,
			},
			verify: func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
				got, err := postgres.NewUserRepo(pool).GetByID(t.Context(), id)
				require.NoError(t, err)
				require.Equal(t, "Same Email Target Renamed", got.Name)
				require.Equal(t, sameEmailTarget.Email, got.Email)
			},
		},
		{
			name: "should fail when email belongs to another user",
			pool: testDB,
			ctx:  t.Context(),
			user: domain.User{
				ID:           conflictTargetID,
				Name:         "Conflict Email User",
				CPF:          domain.CPF("24982564040"),
				Email:        otherUser.Email,
				PasswordHash: []byte("$2a$10$conflictemailhash1234567890123456789012"),
				CreatedAt:    now,
				UpdatedAt:    &updatedAt,
			},
			wantErr: true,
		},
		{
			name: "should fail when email conflicts in different case",
			pool: testDB,
			ctx:  t.Context(),
			user: domain.User{
				ID:           conflictTargetID,
				Name:         "Conflict Case Email User",
				CPF:          domain.CPF("33730818821"),
				Email:        domain.Email("OTHER@EXAMPLE.COM"),
				PasswordHash: []byte("$2a$10$conflictcaseemail123456789012345678901"),
				CreatedAt:    now,
				UpdatedAt:    &updatedAt,
			},
			wantErr: true,
		},
		{
			name: "should fail when CPF belongs to another user",
			pool: testDB,
			ctx:  t.Context(),
			user: domain.User{
				ID:           conflictTargetID,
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
				ID:           conflictTargetID,
				Name:         "",
				CPF:          domain.CPF("11144477735"),
				Email:        domain.Email("empty-name@example.com"),
				PasswordHash: []byte("$2a$10$emptynamehash1234567890123456789012345"),
				CreatedAt:    now,
				UpdatedAt:    &updatedAt,
			},
			wantErr: true,
		},
		{
			name: "should fail when name is whitespace-only",
			pool: testDB,
			ctx:  t.Context(),
			user: domain.User{
				ID:           conflictTargetID,
				Name:         "   \t\n  ",
				CPF:          domain.CPF("22255588809"),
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
				ID:           conflictTargetID,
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
			name: "should not fail on non-existent user ID (0 rows affected)",
			pool: testDB,
			ctx:  t.Context(),
			user: domain.User{
				ID:           uuid.New(),
				Name:         "Ghost User",
				CPF:          domain.CPF("66699933310"),
				Email:        domain.Email("ghost@example.com"),
				PasswordHash: []byte("$2a$10$ghosthashvalue1234567890123456789012345"),
				CreatedAt:    now,
				UpdatedAt:    &updatedAt,
			},
			verify: func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
				// No user should exist with this ID
				_, err := postgres.NewUserRepo(pool).GetByID(t.Context(), id)
				require.Error(t, err)
			},
		},
		{
			name:    "should fail when context is canceled",
			pool:    testDB,
			ctx:     createCanceledContext(t),
			user: domain.User{
				ID:           conflictTargetID,
				Name:         "Canceled Context Update",
				CPF:          domain.CPF("87067123801"),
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
			if tt.verify != nil {
				tt.verify(t, tt.pool, tt.user.ID)
			}
		})
	}
}
