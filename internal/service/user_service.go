// Package service coordinates application use cases with domain logic and
// outbound ports.
package service

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/domain"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

var tracer = otel.Tracer("vendora/internal/service")

// DerefOrZero dereferences ptr when non-nil and returns the zero value of T
// otherwise.
//
// Useful for normalizing optional pointer fields before passing values to
// queries or APIs that use zero values (such as "", 0, false, or [uuid.Nil])
// as sentinels to leave a field unchanged.
func DerefOrZero[T any](ptr *T) T {
	if ptr == nil {
		var null T
		return null
	}
	return *ptr
}

// UserService orchestrates user-related use cases: registration, lookup,
// update, deletion and authentication.
//
// It depends on outbound ports only ([ports.UserRepository],
// [ports.Hasher], [ports.Authenticator]) and does not know about concrete
// adapters, keeping it implementation-agnostic.
type UserService struct {
	repo   ports.UserRepository
	hasher ports.Hasher
	auth   ports.Authenticator
}

// NewUserService wires the outbound ports required by [UserService] into a
// ready-to-use instance.
//
// All three dependencies are mandatory: a nil [ports.UserRepository],
// [ports.Hasher] or [ports.Authenticator] yields a service that panics on the
// first method call that needs the missing port. Construction does not validate
// the arguments; validation is deferred until use time so the
// composition root can decide how to report misconfiguration.
func NewUserService(repo ports.UserRepository, hasher ports.Hasher, auth ports.Authenticator) *UserService {
	return &UserService{repo: repo, hasher: hasher, auth: auth}
}

// CreateUserPayload carries the raw input for [UserService.CreateNewUser].
//
// [CreateUserPayload.CPF] and [CreateUserPayload.Email] are validated against
// the domain rules before use. [CreateUserPayload.Password] is hashed with
// [ports.Hasher] before persistence and is never stored in plain form.
type CreateUserPayload struct {
	Name     string
	CPF      string
	Email    string
	Password string
}

// CreateNewUser implements the user registration use case.
//
// It validates [CreateUserPayload.CPF] and [CreateUserPayload.Email] through
// the domain parsers, generates a new [domain.User.ID] (UUIDv7), hashes
// [CreateUserPayload.Password] via [ports.Hasher], and persists the resulting
// [domain.User] through [ports.UserRepository.Create].
//
// The plain password is never persisted; only its hash reaches the repository.
//
// Can return the domain validation errors from [domain.ParseCPF] and
// [domain.ParseEmail].
//
// Can return [domain.ErrEmailAlreadyExists] or [domain.ErrCPFAlreadyExists]
// when the repository enforces these constraints.
//
// Can return an error if hashing fails or if the persistence layer rejects
// the insert for any other reason.
func (s *UserService) CreateNewUser(ctx context.Context, payload CreateUserPayload) (string, error) {
	ctx, span := tracer.Start(ctx, "UserService.CreateNewUser")
	defer span.End()

	cpf, err := domain.ParseCPF(payload.CPF)
	if err != nil {
		return "", err
	}
	email, err := domain.ParseEmail(payload.Email)
	if err != nil {
		return "", err
	}
	id := uuid.NewV7()
	span.SetAttributes(attribute.String("user.id", id.String()))

	user := domain.User{
		ID:        id,
		Name:      payload.Name,
		CPF:       cpf,
		Email:     email,
		CreatedAt: time.Now(),
	}
	hash, err := s.hasher.Hash(payload.Password)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return "", err
	}
	user.PasswordHash = []byte(hash)
	if err := s.repo.Create(ctx, user); err != nil {
		if !errors.Is(err, domain.ErrEmailAlreadyExists) && !errors.Is(err, domain.ErrCPFAlreadyExists) {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		return "", err
	}
	return id.String(), nil
}

// UserResponse contains the public user fields returned by lookup operations.
// It deliberately excludes password hashes and persistence metadata.
type UserResponse struct {
	ID    uuid.UUID
	Name  string
	CPF   string
	Email string
}

// GetByEmail validates and normalizes email before returning the matching
// user.
//
// Returns an error from [domain.ParseEmail] for an invalid address or an error
// from the repository if the user cannot be loaded.
func (s *UserService) GetByEmail(ctx context.Context, email string) (UserResponse, error) {
	ctx, span := tracer.Start(ctx, "UserService.GetByEmail")
	defer span.End()

	verifiedEmail, err := domain.ParseEmail(email)
	if err != nil {
		return UserResponse{}, err
	}
	user, err := s.repo.GetByEmail(ctx, verifiedEmail.String())
	if err != nil {
		if !errors.Is(err, domain.ErrNotFound) {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		return UserResponse{}, err
	}
	return UserResponse{ID: user.ID, Name: user.Name, CPF: user.CPF.String(), Email: user.Email.String()}, nil
}

// GetByID returns the [UserResponse] identified by id.
//
// Can return [domain.ErrNotFound] when no user matches the given id.
//
// Can return other errors from the repository layer.
func (s *UserService) GetByID(ctx context.Context, id uuid.UUID) (UserResponse, error) {
	ctx, span := tracer.Start(ctx, "UserService.GetByID",
		trace.WithAttributes(attribute.String("user.id", id.String())),
	)
	defer span.End()

	user, err := s.repo.GetByID(ctx, id)
	if err != nil {
		if !errors.Is(err, domain.ErrNotFound) {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		return UserResponse{}, err
	}
	return UserResponse{ID: user.ID, Name: user.Name, CPF: user.CPF.String(), Email: user.Email.String()}, nil
}

// UpdateUserPayload carries the input for [UserService.UpdateUser].
//
// Every field except [UpdateUserPayload.ID] is optional: nil means "leave
// unchanged". A pointer to an empty string also leaves that field unchanged.
// Non-empty CPF and email values are validated, and non-empty passwords are
// hashed, before the update is sent to the repository.
type UpdateUserPayload struct {
	ID       uuid.UUID
	Name     *string
	CPF      *string
	Email    *string
	Password *string
}

// UpdateUser implements the partial-update use case for users.
//
// Each field in [UpdateUserPayload] is applied independently:
//   - [UpdateUserPayload.Name] is applied when non-nil and non-empty.
//   - [UpdateUserPayload.CPF] is parsed with [domain.ParseCPF] and applied
//     when non-empty.
//   - [UpdateUserPayload.Email] is parsed with [domain.ParseEmail] and
//     applied when non-empty.
//   - [UpdateUserPayload.Password] is hashed with [ports.Hasher] and applied
//     when non-empty; the plain password is never persisted.
//
// Fields with a nil pointer (or a pointer to the empty string) are not
// modified.
//
// Can return domain validation errors from [domain.ParseCPF] and
// [domain.ParseEmail].
//
// Can return [domain.ErrInvalidName] when a supplied name contains only
// whitespace.
// Can return [domain.ErrEmailAlreadyExists] or [domain.ErrCPFAlreadyExists]
// when the update violates a uniqueness constraint.
//
// Can return an error if hashing fails or if the persistence layer rejects
// the update for any other reason.
func (s *UserService) UpdateUser(ctx context.Context, payload UpdateUserPayload) error {
	ctx, span := tracer.Start(ctx, "UserService.UpdateUser",
		trace.WithAttributes(attribute.String("user.id", payload.ID.String())),
	)
	defer span.End()

	now := time.Now()
	user := domain.User{ID: payload.ID, UpdatedAt: &now}
	if normalizedName := DerefOrZero(payload.Name); normalizedName != "" {
		user.Name = normalizedName
	}

	if raw := DerefOrZero(payload.CPF); raw != "" {
		normalizedCPF, err := domain.ParseCPF(raw)
		if err != nil {
			return err
		}
		user.CPF = normalizedCPF
	}
	if raw := DerefOrZero(payload.Email); raw != "" {
		normalizedEmail, err := domain.ParseEmail(raw)
		if err != nil {
			return err
		}
		user.Email = normalizedEmail
	}
	if normalizedPassword := DerefOrZero(payload.Password); normalizedPassword != "" {
		passHash, err := s.hasher.Hash(normalizedPassword)
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			return err
		}
		user.PasswordHash = []byte(passHash)
	}
	if err := s.repo.Update(ctx, user); err != nil {
		if !errors.Is(err, domain.ErrEmailAlreadyExists) && !errors.Is(err, domain.ErrCPFAlreadyExists) && !errors.Is(err, domain.ErrInvalidName) {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		return err
	}
	return nil
}

// DeleteUser removes the user identified by id.
//
// The operation is idempotent: deleting a user that does not exist must not
// be reported as an error by the repository.
//
// Returns an error if the repository refuses the deletion (for example
// because of a referential constraint such as existing orders) or for any
// other persistence-layer reason.
func (s *UserService) DeleteUser(ctx context.Context, id uuid.UUID) error {
	ctx, span := tracer.Start(ctx, "UserService.DeleteUser",
		trace.WithAttributes(attribute.String("user.id", id.String())),
	)
	defer span.End()

	if err := s.repo.Delete(ctx, id); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	return nil
}

// VerifyUser implements the authentication flow.
//
// It loads the user through [ports.UserRepository.GetByEmail], verifies the
// password against [ports.Hasher.Check], and, on success, issues a
// token via [ports.Authenticator.CreateToken] using claims built from the
// supplied email and the user's id with a 24-hour lifetime.
//
// The lookup is intentionally wrapped: a missing user is reported as
// [domain.ErrInvalidCredentials] instead of leaking whether the email is
// registered.
//
// Returns [domain.ErrInvalidCredentials] when the user is not found or when
// the password does not match.
//
// Returns an error if password checking fails, if claim construction fails,
// or if token generation fails. These errors are not masked because they
// indicate an infrastructure problem, not an invalid credential.
func (s *UserService) VerifyUser(ctx context.Context, email, password string) (string, error) {
	ctx, span := tracer.Start(ctx, "UserService.VerifyUser")
	defer span.End()

	parsedEmail, err := domain.ParseEmail(email)
	if err != nil {
		return "", err
	}
	user, err := s.repo.GetByEmail(ctx, parsedEmail.String())
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return "", domain.ErrInvalidCredentials
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return "", err
	}
	span.SetAttributes(attribute.String("user.id", user.ID.String()))

	isSame, err := s.hasher.Check(password, string(user.PasswordHash))
	if err != nil {
		err = fmt.Errorf("service: check password: %w", err)
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return "", err
	}
	if !isSame {
		return "", domain.ErrInvalidCredentials
	}
	claims, err := ports.NewClaims(email, user.ID, 24*time.Hour)
	if err != nil {
		err = fmt.Errorf("service: create claims: %w", err)
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return "", err
	}
	token, err := s.auth.CreateToken(claims)
	if err != nil {
		err = fmt.Errorf("service: create token: %w", err)
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return "", err
	}
	return token, nil
}
