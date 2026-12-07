package argon2_test

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/argon2"
	"github.com/stretchr/testify/require"
)
func newTestHasher() *argon2.Argon2Hasher {
	return &argon2.Argon2Hasher{
		      1024, // 1 Mb
		  1,
		1,
	  32,
	}
}

func mustHash(t *testing.T, h *argon2.Argon2Hasher, password string) string {
	t.Helper()
	hash, err := h.Hash(password)
	require.NoError(t, err)
	require.NotEmpty(t, hash)
	return hash
}
func TestArgon2Hasher_Hash(t *testing.T) {
	tests := []struct {
		name     string
		password string
	}{
		{"regular password", "correct horse battery staple"},
		{"empty password", ""},
		{"whitespace-only password", "   \t\n  "},
		{"password with leading/trailing spaces", "  password  "},
		{"single character", "a"},
		{"long password (1000 chars)", strings.Repeat("a", 1000)},
		{"unicode password", "pässwörd-日本-🎉"},
		{"password with null byte", "pass\x00word"},
		{"password with $ signs", "pa$$word"},
		{"password with newlines", "line1\nline2\r\nline3"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newTestHasher()
			hash, err := h.Hash(tt.password)
			require.NoError(t, err)
			require.NotEmpty(t, hash)

			parts := strings.Split(hash, "$")
			require.Len(t, parts, 6)
			require.Equal(t, "", parts[0])
			require.Equal(t, "argon2id", parts[1])
			require.Equal(t, "v=19", parts[2])
			require.Equal(t, "m=1024,t=1,p=1", parts[3])
			require.NotEmpty(t, parts[4]) // salt
			require.NotEmpty(t, parts[5]) // hash

			ok, err := h.Check(tt.password, hash)
			require.NoError(t, err)
			require.True(t, ok)
		})
	}
}
func TestArgon2Hasher_Hash_UniqueSalt(t *testing.T) {
	h := newTestHasher()
	hash1 := mustHash(t, h, "same password")
	hash2 := mustHash(t, h, "same password")
	require.NotEqual(t, hash1, hash2,
		"mesma senha deve produzir hashes diferentes (salt aleatório)")
}
func TestArgon2Hasher_Check_ValidHash(t *testing.T) {
	h := newTestHasher()
	hashedEmpty    := mustHash(t, h, "")
	hashedSpaces   := mustHash(t, h, "   \t\n  ")
	hashedCase     := mustHash(t, h, "Password")
	hashedPadded   := mustHash(t, h, "  password  ")

	tests := []struct {
		name     string
		password string
		hash     string
		want     bool
	}{
		{"correct password", "hunter2", mustHash(t, h, "hunter2"), true},
		{"wrong password", "hunter3", mustHash(t, h, "hunter2"), false},
		{"wrong password differs by one char", "hunterX", mustHash(t, h, "hunter2"), false},
		{"case sensitivity: wrong case", "password", hashedCase, false},
		{"case sensitivity: exact case", "Password", hashedCase, true},
		{"empty password matches empty-password hash", "", hashedEmpty, true},
		{"non-empty password does not match empty hash", "x", hashedEmpty, false},
		{"empty does not match non-empty hash", "", mustHash(t, h, "x"), false},
		{"whitespace preserved: exact", "   \t\n  ", hashedSpaces, true},
		{"whitespace is not trimmed: empty", "", hashedSpaces, false},
		{"trimmed does not match padded hash", "password", hashedPadded, false},
		{"padded matches padded", "  password  ", hashedPadded, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := h.Check(tt.password, tt.hash)
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}
func TestArgon2Hasher_Check_Malformed(t *testing.T) {
	tests := []struct {
		name string
		hash string
	}{
		{"empty string", ""},
		{"random text", "not-a-hash"},
		{"single $", "$"},
		{"double $", "$$"},
		{"five parts (missing hash segment)", "$argon2id$v=19$m=1024,t=1,p=1$c2FsdA"},
		{"seven parts (extra segment)", "$argon2id$v=19$m=1024,t=1,p=1$c2FsdA$aGFzaA$extra"},
		{"non-numeric memory", "$argon2id$v=19$m=abc,t=1,p=1$c2FsdA$aGFzaA"},
		{"missing m param", "$argon2id$v=19$t=1,p=1$c2FsdA$aGFzaA"},
		{"wrong param names", "$argon2id$v=19$memory=1024$c2FsdA$aGFzaA"},
		{"params with spaces", "$argon2id$v=19$m=1024, t=1, p=1$c2FsdA$aGFzaA"},
		{"invalid base64 salt", "$argon2id$v=19$m=1024,t=1,p=1$!!!$aGFzaA"},
		{"invalid base64 hash", "$argon2id$v=19$m=1024,t=1,p=1$c2FsdA$!!!"},
	}

	h := newTestHasher()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ok, err := h.Check("any", tt.hash)
			require.False(t, ok)
			require.Error(t, err)
		})
	}
}
func TestArgon2Hasher_Check_InvalidHashFormatIdentity(t *testing.T) {
	tests := []string{
		"",
		"not-a-hash",
		"$",
		"$argon2id$v=19$m=1024,t=1,p=1$c2FsdA",
		"$argon2id$v=19$m=1024,t=1,p=1$c2FsdA$aGFzaA$extra",
		"$argon2id$v=19$m=abc,t=1,p=1$c2FsdA$aGFzaA",
	}
	h := newTestHasher()
	for _, hash := range tests {
		t.Run(hash, func(t *testing.T) {
			ok, err := h.Check("any", hash)
			require.False(t, ok)
			require.ErrorIs(t, err, argon2.ErrInvalidHashFormat)
		})
	}
}
func TestArgon2Hasher_Check_TamperedHash(t *testing.T) {
	h := newTestHasher()
	password := "hunter2"
	validHash := mustHash(t, h, password)
	parts := strings.Split(validHash, "$")

	decoded, err := base64.RawStdEncoding.DecodeString(parts[5])
	require.NoError(t, err)
	decoded[len(decoded)-1] ^= 0xFF
	tamperedHash := strings.Join([]string{
		parts[0], parts[1], parts[2], parts[3], parts[4],
		base64.RawStdEncoding.EncodeToString(decoded),
	}, "$")

	ok, err := h.Check(password, tamperedHash)
	require.NoError(t, err)
	require.False(t, ok)

	tamperedParams := strings.Join([]string{
		parts[0], parts[1], parts[2], "m=2048,t=1,p=1", parts[4], parts[5],
	}, "$")

	ok, err = h.Check(password, tamperedParams)
	require.NoError(t, err)
	require.False(t, ok)

	tamperedSalt := strings.Join([]string{
		parts[0], parts[1], parts[2], parts[3], "c2FsdA", parts[5],
	}, "$")

	ok, err = h.Check(password, tamperedSalt)
	require.NoError(t, err)
	require.False(t, ok)
}
func TestArgon2Hasher_Check_CrossConfig(t *testing.T) {
	hasherA := &argon2.Argon2Hasher{Memory: 1024, Iterations: 1, Parallelism: 1, KeyLength: 32}
	hasherB := &argon2.Argon2Hasher{Memory: 2048, Iterations: 2, Parallelism: 2, KeyLength: 16}

	password := "cross-config"

	hashA := mustHash(t, hasherA, password)
	hashB := mustHash(t, hasherB, password)

	ok, err := hasherB.Check(password, hashA)
	require.NoError(t, err)
	require.True(t, ok)

	ok, err = hasherA.Check(password, hashB)
	require.NoError(t, err)
	require.True(t, ok)
}
func TestArgon2Hasher_HashCheck_RoundTrip(t *testing.T) {
	h := newTestHasher()
	cases := []struct {
		name     string
		password string
	}{
		{"empty", ""},
		{"single char", "a"},
		{"whitespace only", "   "},
		{"newline", "\n"},
		{"null byte", "\x00"},
		{"battery staple", "correct horse battery staple"},
		{"1000 chars", strings.Repeat("x", 1000)},
		{"unicode", "pässwörd-日本-🎉"},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			hash := mustHash(t, h, tt.password)

			ok, err := h.Check(tt.password, hash)
			require.NoError(t, err)
			require.True(t, ok)

			ok, err = h.Check(tt.password+"x", hash)
			require.NoError(t, err)
			require.False(t, ok)
		})
	}
}
func TestArgon2Hasher_Check_EmptyHashSegment(t *testing.T) {
	h := newTestHasher()
	ok, err := h.Check("attacker-controlled", "$argon2id$v=19$m=1024,t=1,p=1$c2FsdA$")
	require.ErrorIs(t, err,argon2.ErrInvalidHashFormat)
	require.False(t, ok)
}
func TestArgon2Hasher_Check_WrongAlgorithmPrefix(t *testing.T) {
	h := newTestHasher()
	realHash := mustHash(t, h, "hunter2")
	parts := strings.Split(realHash, "$")
	parts[1] = "bcrypt"
	tampered := strings.Join(parts, "$")

	ok, err := h.Check("hunter2", tampered)
	require.Error(t, err)
	require.False(t, ok)
}
func TestArgon2Hasher_Check_WrongVersion_Rejected(t *testing.T) {
	h := newTestHasher()
	realHash := mustHash(t, h, "hunter2")
	parts := strings.Split(realHash, "$")
	parts[2] = "v=16"
	tampered := strings.Join(parts, "$")

	ok, err := h.Check("hunter2", tampered)
	require.Error(t, err)
	require.False(t, ok)
}
func TestArgon2Hasher_Check_RejectsUnknownAlgorithm(t *testing.T) {
	h := newTestHasher()
	realHash := mustHash(t, h, "hunter2")

	cases := []string{
		"argon2i",
		"argon2d",
		"ARGON2ID",
		"Argon2id",
		"bcrypt",
		"scrypt",
		"",
		"argon2id ",
		" argon2id",
	}

	for _, algo := range cases {
		t.Run("algo="+algo, func(t *testing.T) {
			parts := strings.Split(realHash, "$")
			parts[1] = algo
			ok, err := h.Check("hunter2", strings.Join(parts, "$"))
			require.False(t, ok)
			require.ErrorIs(t, err, argon2.ErrInvalidHashFormat)
		})
	}
}

func TestArgon2Hasher_Check_RejectsUnknownVersion(t *testing.T) {
	h := newTestHasher()
	realHash := mustHash(t, h, "hunter2")

	cases := []string{
		"v=16",
		"v=18",
		"v=20",
		"19",
		"v=0x13",
		"v=19 ",
		"V=19",
		"",
	}

	for _, v := range cases {
		t.Run("version="+v, func(t *testing.T) {
			parts := strings.Split(realHash, "$")
			parts[2] = v
			ok, err := h.Check("hunter2", strings.Join(parts, "$"))
			require.False(t, ok)
			require.ErrorIs(t, err, argon2.ErrInvalidHashFormat)
		})
	}
}

func TestArgon2Hasher_Check_RejectsNonEmptyLeadingSegment(t *testing.T) {
	h := newTestHasher()
	realHash := mustHash(t, h, "hunter2")

	tampered := "x" + realHash
	ok, err := h.Check("hunter2", tampered)
	require.False(t, ok)
	require.ErrorIs(t, err, argon2.ErrInvalidHashFormat)
}

func TestArgon2Hasher_Check_RejectsEmptySalt(t *testing.T) {
	h := newTestHasher()
	realHash := mustHash(t, h, "hunter2")
	parts := strings.Split(realHash, "$")
	parts[4] = "" // empty salt
	tampered := strings.Join(parts, "$")

	ok, err := h.Check("hunter2", tampered)
	require.False(t, ok)
	require.ErrorIs(t, err, argon2.ErrInvalidHashFormat)
}
