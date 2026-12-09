package ports

// Hasher is the outbound port for password hashing and verification.
//
// Implementations live in the adapters layer (Argon2id, Bcrypt, Scrypt, etc.)
// and must not leak their concrete algorithm or storage format to callers.
// Methods exchange plaintext strings and opaque, self-contained hash strings.
//
// Implementations must use a cryptographically secure random salt for every
// [Hasher.Hash] call, and must perform constant-time comparison during
// [Hasher.Check] to prevent timing attacks.
type Hasher interface {
	// Hash derives a secure, opaque hash string from the given plaintext password.
	//
	// The resulting string must encapsulate the algorithm parameters, the
	// random salt, and the resulting hash digest, so that [Hasher.Check] can
	// verify the password later without relying on external state.
	//
	// Implementations should not enforce password complexity rules; validation
	// is the responsibility of the domain layer.
	//
	// Returns an error if the system's secure random number generator fails,
	// or if the hashing operation cannot be completed.
	Hash(password string) (string, error)

	// Check reports whether the given plaintext password matches the
	// provided hash string.
	//
	// Returns true, nil if the password matches.
	// Returns false, nil if the password does not match.
	//
	// Returns an error if the hash string is malformed, truncated, uses an
	// unknown algorithm, or if the internal verification process fails.
	// Callers must treat any error as a validation failure and deny access.
	Check(password string, hash string) (bool, error)
}
