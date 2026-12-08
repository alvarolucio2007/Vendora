package ports

import (
	"errors"
	"time"
	"uuid"
)

// Authenticator is the outbound port for issuing and validating
// authentication tokens.
//
// Implementations live in the adapters layer (PASETO, JWT, opaque tokens,
// etc.) and must not leak their concrete format to callers: methods exchange
// [Claims] and a compact string token, nothing else.
//
// All errors returned by implementations are expected to be wrapped or
// resolved to the sentinels declared in this package:
//   - [ErrInvalidToken] for any structural, cryptographic or expiry failure.
//   - [ErrInvalidUserID] / [ErrInvalidID] / [ErrInvalidDuration] from
//     [NewClaims] for invalid claim inputs.
type Authenticator interface {
	// CreateToken signs the given claims into a compact token.
	//
	// Implementations must reject a zero [Claims.ID] and a zero
	// [Claims.UserID] with [ErrInvalidID] and [ErrInvalidUserID]
	// respectively, before signing.
	//
	// Returns the signed token and nil on success.
	// Returns an error if the claims are invalid or if signing fails.
	CreateToken(claims Claims) (string, error)

	// VerifyToken validates the token's authenticity, structure and
	// expiration, and returns the embedded [Claims].
	//
	// Returns [ErrInvalidToken] if the token is malformed, tampered with,
	// signed with an unknown key, or expired.
	//
	// Returns a non-[ErrInvalidToken] error if the token is
	// cryptographically valid but its payload cannot be mapped onto
	// [Claims] (missing fields, wrong types). This distinction lets
	// callers tell "invalid token" apart from "valid token, bad payload".
	VerifyToken(token string) (Claims, error)
}

// Claims is the payload carried by an authentication token.
//
// All fields are required by [Authenticator.VerifyToken]; a token missing
// any of them is considered malformed.
//
// [Claims.IssuedAt] and [Claims.ExpiresAt] are authoritative for expiration;
// implementations must reject tokens whose [Claims.ExpiresAt] is in the
// past.
type Claims struct {
	ID        uuid.UUID `json:"id"`
	Email     string    `json:"email"`
	UserID    uuid.UUID `json:"user_id"`
	IssuedAt  time.Time `json:"issued_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

var (
	// ErrInvalidToken indicates that a token is structurally invalid,
	// cryptographically invalid, malformed or expired.
	//
	// [Authenticator.VerifyToken] is expected to return this sentinel
	// (wrapped or direct) for every failure that should be reported to
	// the caller as "authentication failed", as opposed to
	// infrastructure errors.
	ErrInvalidToken = errors.New("auth: token is invalid")

	// ErrInvalidUserID indicates that a user identifier was missing or
	// the zero UUID. Returned by [NewClaims] and by
	// [Authenticator.CreateToken] when the claim's user id is invalid.
	ErrInvalidUserID = errors.New("auth: userID must not be the zero UUID")

	// ErrInvalidID indicates that a claim identifier was missing or the
	// zero UUID. Returned by [Authenticator.CreateToken] when
	// [Claims.ID] is invalid.
	ErrInvalidID = errors.New("auth: ID is invalid")

	// ErrInvalidDuration indicates that a token duration was negative.
	// Returned by [NewClaims].
	ErrInvalidDuration = errors.New("auth: token duration must be positive")
)

// NewClaims builds a fresh set of [Claims] for the given identity.
//
// The returned [Claims.ID] is a random UUID, [Claims.IssuedAt] is the
// current time, and [Claims.ExpiresAt] is [Claims.IssuedAt] plus duration.
//
// Returns [ErrInvalidUserID] if userID is the zero UUID.
// Returns [ErrInvalidDuration] if duration is negative.
//
// A zero duration is accepted and produces an already-expired token;
// callers that need a non-zero lifetime must validate duration themselves.
func NewClaims(email string, userID uuid.UUID, duration time.Duration) (Claims, error) {
	if userID == uuid.Nil() {
		return Claims{}, ErrInvalidUserID
	}
	if duration <= 0 {
		return Claims{}, ErrInvalidDuration
	}
	tokenID := uuid.New()
	timeNow := time.Now()
	payload := Claims{
		ID:        tokenID,
		Email:     email,
		UserID:    userID,
		IssuedAt:  timeNow,
		ExpiresAt: timeNow.Add(duration),
	}
	return payload, nil
}
