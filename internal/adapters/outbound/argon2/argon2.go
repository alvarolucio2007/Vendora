package argon2

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
	"golang.org/x/crypto/argon2"
)

const (
	SaltLength = 16
	format     = "$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s"
	KeyLength  = 32
)

var ErrInvalidHashFormat = errors.New("argon2: invalid hash format")

var _ ports.Hasher = (*Argon2Hasher)(nil)

type Argon2Hasher struct {
	Memory      uint32
	Iterations  uint32
	Parallelism uint8
	KeyLength   uint32
}

// NewArgon2Hasher builds a new argon2 hasher pointer.
//
// Standard OWASP recommended values are:
//   - memory: 64 * 1024 (64 MB)
//   - iterations: 3
//   - parallelism: 2
func NewArgon2Hasher(memory, iterations uint32, parallelism uint8) *Argon2Hasher {
	return &Argon2Hasher{
		Memory:      memory,
		Iterations:  iterations,
		Parallelism: parallelism,
		KeyLength:   KeyLength,
	}
}

// Hash implements [ports.Hasher].
// It hashes a password with the argon2id algorithm and returns a standard formatted string.
//
// Returns an error if the system's secure random number generator fails.
func (a *Argon2Hasher) Hash(password string) (string, error) {
	salt := make([]byte, SaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hashedBytes := argon2.IDKey([]byte(password), salt, a.Iterations, a.Memory, a.Parallelism, a.KeyLength)

	saltBase64 := base64.RawStdEncoding.EncodeToString(salt)
	hashBase64 := base64.RawStdEncoding.EncodeToString(hashedBytes)

	fullHash := fmt.Sprintf(format, a.Memory, a.Iterations, a.Parallelism, saltBase64, hashBase64)
	return fullHash, nil
}

// Check implements [ports.Hasher].
// It compares a plaintext password with a hashed password, returning true if they match.
//
// Returns [ErrInvalidHashFormat] if the hash format is malformed, or a base64 decoding
// error if the salt or hash cannot be decoded.
func (a *Argon2Hasher) Check(password string, hash string) (bool, error) {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 {
		return false, ErrInvalidHashFormat
	}
	if parts[0]!=""{
		return false,ErrInvalidHashFormat
	}
	if parts[1]!="argon2id"{
		return false,ErrInvalidHashFormat
	}
	if parts[2] != "v=19" {
		return false, ErrInvalidHashFormat
	}
	if len(parts[4]) == 0 {
		return false,ErrInvalidHashFormat
	}
	if len(parts[5]) == 0 {
		return false,ErrInvalidHashFormat
	}

	var memory uint32
	var iterations uint32
	var parallelism uint8

	_, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &parallelism)
	if err != nil {
		return false, ErrInvalidHashFormat
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, err
	}
	originalHash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, err
	}
	if len(originalHash)==0{
		return false,ErrInvalidHashFormat
	}
	computedHash := argon2.IDKey(
		[]byte(password),
		salt,
		iterations,
		memory,
		parallelism,
		uint32(len(originalHash)),
	)

	if subtle.ConstantTimeCompare(computedHash, originalHash) == 1 {
		return true, nil
	}
	return false, nil
}
