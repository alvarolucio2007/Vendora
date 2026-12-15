package ports

import (
	"context"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/domain"
)

// UserRepository is the outbound port for persisting and querying
// [domain.User].
//
// Implementations live in the adapters layer and must not leak storage
// details: methods exchange [domain.User] and report failures as plain errors,
// optionally wrapping domain sentinel errors such as [domain.ErrInvalidName],
// [domain.ErrEmailAlreadyExists] or [domain.ErrCPFAlreadyExists].
//
// All methods honor the caller's [context.Context]: cancellation must abort
// the underlying operation and leave the repository in a consistent state.
type UserRepository interface {
	// Create persists a new user.
	//
	// Callers must populate [domain.User.ID], [domain.User.Name],
	// [domain.User.CPF], [domain.User.Email], [domain.User.PasswordHash] and
	// [domain.User.CreatedAt]. Validation of the aggregate is expected to have
	// happened before the call; adapters may still reject values that violate
	// storage-level constraints.
	//
	// Can return [domain.ErrInvalidName].
	// Can return [domain.ErrEmailAlreadyExists].
	// Can return [domain.ErrCPFAlreadyExists].
	//
	// Can return other errors from the underlying storage or if the context
	// is done.
	Create(ctx context.Context, user domain.User) error

	// GetByID returns the user identified by userID.
	//
	// Returns an error if the user does not exist, if the record cannot be
	// mapped to [domain.User], or if the context is done.
	GetByID(ctx context.Context, userID uuid.UUID) (domain.User, error)

	// GetByEmail returns the user identified by email.
	//
	// The email match is implementation-defined with respect to
	// case-sensitivity; adapters that normalize emails on write must also
	// normalize on read and document that behavior.
	//
	// Returns an error if the user does not exist, if the record cannot be
	// mapped to [domain.User], or if the context is done.
	GetByEmail(ctx context.Context, email string) (domain.User, error)

	// Update modifies the mutable fields of an existing user.
	//
	// The user is identified by [domain.User.ID]. Fields updated by this
	// method are implementation-defined, but at minimum
	// [domain.User.Name], [domain.User.CPF], [domain.User.Email] and
	// [domain.User.PasswordHash] must be persisted.
	//
	// Can return [domain.ErrInvalidName].
	// Can return [domain.ErrEmailAlreadyExists].
	// Can return [domain.ErrCPFAlreadyExists].
	//
	// Whether a missing user is reported as an error is adapter-specific; a
	// successful call does not necessarily prove that a row was updated.
	//
	// Returns an error if the update is refused for any other reason or if
	// the context is done.
	Update(ctx context.Context, user domain.User) error

	// Delete removes the user identified by userID.
	//
	// Deleting a user that does not exist is not an error: the operation is
	// idempotent from the caller's point of view.
	//
	// Returns an error if the delete is refused (e.g. because of a referential
	// constraint such as pending orders owned by the user) or if the context
	// is done.
	Delete(ctx context.Context, userID uuid.UUID) error
}
