package paseto_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
	"time"
	"uuid"

	"aidanwoods.dev/go-paseto"
	auth "github.com/alvarolucio2007/vendora/internal/adapters/outbound/paseto"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
	"github.com/stretchr/testify/require"
)

var testPasetoSymmetricKey = []byte("0123456789abcdef0123456789abcdef") // 32 bytes

func newTestAuthenticator(t *testing.T) *auth.PasetoAuthenticator {
	t.Helper()
	a, err := auth.NewPasetoAuthenticator(testPasetoSymmetricKey)
	require.NoError(t, err)
	return a
}

func validClaims() ports.Claims {
	now := time.Now().Truncate(time.Second)
	return ports.Claims{
		ID:        uuid.New(),
		UserID:    uuid.New(),
		Email:     "user@example.com",
		IssuedAt:  now,
		ExpiresAt: now.Add(1 * time.Hour),
	}
}

func mustCreateToken(t *testing.T, a *auth.PasetoAuthenticator, claims ports.Claims) string {
	t.Helper()
	tok, err := a.CreateToken(claims)
	require.NoError(t, err)
	require.NotEmpty(t, tok)
	return tok
}
func TestNewPasetoAuthenticator(t *testing.T) {
	tests := []struct {
		name    string
		key     []byte
		wantErr bool
	}{
		{"nil key", nil, true},
		{"empty key", []byte{}, true},
		{"16-byte key (too short)", make([]byte, 16), true},
		{"31-byte key (one short)", make([]byte, 31), true},
		{"32-byte key (valid)", make([]byte, 32), false},
		{"33-byte key (one long)", make([]byte, 33), true},
		{"64-byte key (too long)", make([]byte, 64), true},
		{"all-zeros 32 bytes", make([]byte, 32), false},
		{"all-0xFF 32 bytes", bytes.Repeat([]byte{0xFF}, 32), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, err := auth.NewPasetoAuthenticator(tt.key)
			if tt.wantErr {
				require.Error(t, err)
				require.Nil(t, a)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, a)
		})
	}
}
func TestPasetoAuthenticator_CreateToken(t *testing.T) {
	a := newTestAuthenticator(t)
	now := time.Now().Truncate(time.Second)

	tests := []struct {
		name         string
		claims       ports.Claims
		wantErr      bool
		wantSentinel error
	}{
		{
			name: "nil ID",
			claims: ports.Claims{
				ID: uuid.Nil(), UserID: uuid.New(), Email: "a@b.c",
				IssuedAt: now, ExpiresAt: now.Add(time.Hour),
			},
			wantErr: true,
		},
		{
			name: "nil UserID",
			claims: ports.Claims{
				ID: uuid.New(), UserID: uuid.Nil(), Email: "a@b.c",
				IssuedAt: now, ExpiresAt: now.Add(time.Hour),
			},
			wantErr:      true,
			wantSentinel: ports.ErrInvalidUserID,
		},
		{
			name: "both nil",
			claims: ports.Claims{
				ID: uuid.Nil(), UserID: uuid.Nil(), Email: "a@b.c",
				IssuedAt: now, ExpiresAt: now.Add(time.Hour),
			},
			wantErr: true,
		},
		{
			name: "empty email",
			claims: ports.Claims{
				ID: uuid.New(), UserID: uuid.New(), Email: "",
				IssuedAt: now, ExpiresAt: now.Add(time.Hour),
			},
			wantErr: false,
		},
		{
			name: "unicode email",
			claims: ports.Claims{
				ID: uuid.New(), UserID: uuid.New(), Email: "usuário@exemplo.com",
				IssuedAt: now, ExpiresAt: now.Add(time.Hour),
			},
			wantErr: false,
		},
		{
			name: "very long email (1000 chars)",
			claims: ports.Claims{
				ID: uuid.New(), UserID: uuid.New(),
				Email:    strings.Repeat("a", 988) + "@example.com",
				IssuedAt: now, ExpiresAt: now.Add(time.Hour),
			},
			wantErr: false,
		},
		{
			name: "zero IssuedAt",
			claims: ports.Claims{
				ID: uuid.New(), UserID: uuid.New(), Email: "a@b.c",
				IssuedAt: time.Time{}, ExpiresAt: now.Add(time.Hour),
			},
			wantErr: false,
		},
		{
			name: "zero ExpiresAt",
			claims: ports.Claims{
				ID: uuid.New(), UserID: uuid.New(), Email: "a@b.c",
				IssuedAt: now, ExpiresAt: time.Time{},
			},
			wantErr: false,
		},
		{
			name: "expires before issued",
			claims: ports.Claims{
				ID: uuid.New(), UserID: uuid.New(), Email: "a@b.c",
				IssuedAt: now, ExpiresAt: now.Add(-time.Hour),
			},
			wantErr: false,
		},
		{
			name:    "valid claims",
			claims:  validClaims(),
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token, err := a.CreateToken(tt.claims)
			if tt.wantErr {
				require.Error(t, err)
				require.Empty(t, token)
				if tt.wantSentinel != nil {
					require.ErrorIs(t, err, tt.wantSentinel)
				}
				return
			}
			require.NoError(t, err)
			require.NotEmpty(t, token)
		})
	}
}
func TestPasetoAuthenticator_CreateToken_Format(t *testing.T) {
	a := newTestAuthenticator(t)
	token := mustCreateToken(t, a, validClaims())

	require.True(t, strings.HasPrefix(token, "v4.local."),
		"V4 local token should start with 'v4.local.', got %q", token)

	parts := strings.SplitN(token, ".", 3)
	require.Len(t, parts, 3)
	require.Equal(t, "v4", parts[0])
	require.Equal(t, "local", parts[1])
	require.NotEmpty(t, parts[2])

	_, err := base64.RawURLEncoding.DecodeString(parts[2])
	require.NoError(t, err, "payload should be valid base64url")
}
func TestPasetoAuthenticator_CreateToken_UniqueNonce(t *testing.T) {
	a := newTestAuthenticator(t)
	claims := validClaims()

	tok1 := mustCreateToken(t, a, claims)
	tok2 := mustCreateToken(t, a, claims)

	require.NotEqual(t, tok1, tok2,
		"same claims should produce diff tokens")
}
func TestPasetoAuthenticator_VerifyToken_ValidToken(t *testing.T) {
	a := newTestAuthenticator(t)
	claims := validClaims()
	token := mustCreateToken(t, a, claims)

	got, err := a.VerifyToken(token)
	require.NoError(t, err)
	require.Equal(t, claims.ID, got.ID)
	require.Equal(t, claims.UserID, got.UserID)
	require.Equal(t, claims.Email, got.Email)
	require.True(t, claims.IssuedAt.Equal(got.IssuedAt))
	require.True(t, claims.ExpiresAt.Equal(got.ExpiresAt))
}
func TestPasetoAuthenticator_VerifyToken_Malformed(t *testing.T) {
	a := newTestAuthenticator(t)

	tests := []string{
		"",
		" ",
		"\n\t",
		"garbage",
		"v4.local.",
		"v4.local.!!!!",
		"v4.local.not-base64-@#$%",
		"v4.local",
		"v4.",
		".local.",
		"v3.local.abc",
		"v2.local.abc",
		"v1.local.abc",
		"v4.public.abc",
		"v4.local.abc.def",
	}

	for _, tok := range tests {
		t.Run(fmt.Sprintf("%q", tok), func(t *testing.T) {
			claims, err := a.VerifyToken(tok)
			require.Error(t, err)
			require.ErrorIs(t, err, ports.ErrInvalidToken)
			require.Equal(t, ports.Claims{}, claims)
		})
	}
}
func TestPasetoAuthenticator_VerifyToken_Tampered(t *testing.T) {
	a := newTestAuthenticator(t)

	t.Run("flip byte in tag", func(t *testing.T) {
		token := mustCreateToken(t, a, validClaims())
		parts := strings.SplitN(token, ".", 3)
		payload, err := base64.RawURLEncoding.DecodeString(parts[2])
		require.NoError(t, err)

		payload[len(payload)-1] ^= 0xFF
		tampered := parts[0] + "." + parts[1] + "." +
			base64.RawURLEncoding.EncodeToString(payload)

		got, err := a.VerifyToken(tampered)
		require.Error(t, err)
		require.ErrorIs(t, err, ports.ErrInvalidToken)
		require.Equal(t, ports.Claims{}, got)
	})

	t.Run("flip byte in nonce", func(t *testing.T) {
		token := mustCreateToken(t, a, validClaims())
		parts := strings.SplitN(token, ".", 3)
		payload, err := base64.RawURLEncoding.DecodeString(parts[2])
		require.NoError(t, err)

		payload[0] ^= 0xFF
		tampered := parts[0] + "." + parts[1] + "." +
			base64.RawURLEncoding.EncodeToString(payload)

		got, err := a.VerifyToken(tampered)
		require.Error(t, err)
		require.ErrorIs(t, err, ports.ErrInvalidToken)
		require.Equal(t, ports.Claims{}, got)
	})

	t.Run("truncate payload", func(t *testing.T) {
		token := mustCreateToken(t, a, validClaims())
		parts := strings.SplitN(token, ".", 3)
		payload, err := base64.RawURLEncoding.DecodeString(parts[2])
		require.NoError(t, err)

		truncated := parts[0] + "." + parts[1] + "." +
			base64.RawURLEncoding.EncodeToString(payload[:len(payload)/2])

		_, err = a.VerifyToken(truncated)
		require.Error(t, err)
		require.ErrorIs(t, err, ports.ErrInvalidToken)
	})
}
func TestPasetoAuthenticator_VerifyToken_WrongKey(t *testing.T) {
	a := newTestAuthenticator(t)

	otherKey := []byte("fedcba9876543210fedcba9876543210")
	b, err := auth.NewPasetoAuthenticator(otherKey)
	require.NoError(t, err)

	token := mustCreateToken(t, a, validClaims())

	got, err := b.VerifyToken(token)
	require.Error(t, err)
	require.ErrorIs(t, err, ports.ErrInvalidToken)
	require.Equal(t, ports.Claims{}, got)

	token2 := mustCreateToken(t, b, validClaims())
	_, err = a.VerifyToken(token2)
	require.Error(t, err)
	require.ErrorIs(t, err, ports.ErrInvalidToken)
}
func TestPasetoAuthenticator_VerifyToken_Expired(t *testing.T) {
	a := newTestAuthenticator(t)
	now := time.Now().Truncate(time.Second)

	tests := []struct {
		name   string
		claims ports.Claims
	}{
		{
			name: "expired 1 hour ago",
			claims: ports.Claims{
				ID: uuid.New(), UserID: uuid.New(), Email: "a@b.c",
				IssuedAt:  now.Add(-2 * time.Hour),
				ExpiresAt: now.Add(-1 * time.Hour),
			},
		},
		{
			name: "expired 1 second ago",
			claims: ports.Claims{
				ID: uuid.New(), UserID: uuid.New(), Email: "a@b.c",
				IssuedAt:  now.Add(-1 * time.Hour),
				ExpiresAt: now.Add(-1 * time.Second),
			},
		},
		{
			name: "zero ExpiresAt (year 1)",
			claims: ports.Claims{
				ID: uuid.New(), UserID: uuid.New(), Email: "a@b.c",
				IssuedAt:  now,
				ExpiresAt: time.Time{},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token, err := a.CreateToken(tt.claims)
			require.NoError(t, err, "CreateToken não valida expiração")

			got, err := a.VerifyToken(token)
			require.Error(t, err)
			require.ErrorIs(t, err, ports.ErrInvalidToken)
			require.Equal(t, ports.Claims{}, got)
		})
	}
}
func TestPasetoAuthenticator_VerifyToken_MissingFields(t *testing.T) {
	a := newTestAuthenticator(t)
	key, err := paseto.V4SymmetricKeyFromBytes(testPasetoSymmetricKey)
	require.NoError(t, err)

	now := time.Now().Truncate(time.Second)

	forge := func(setup func(tok *paseto.Token)) string {
		tok := paseto.NewToken()
		tok.SetIssuedAt(now)
		tok.SetExpiration(now.Add(time.Hour))
		setup(&tok)
		return tok.V4Encrypt(key, nil)
	}

	tests := []struct {
		name  string
		setup func(tok *paseto.Token)
	}{
		{
			name: "missing id",
			setup: func(tok *paseto.Token) {
				tok.SetString("email", "a@b.c")
				require.NoError(t, tok.Set("user_id", uuid.New()))
			},
		},
		{
			name: "invalid id (not a UUID)",
			setup: func(tok *paseto.Token) {
				tok.SetString("id", "not-a-uuid")
				tok.SetString("email", "a@b.c")
				require.NoError(t, tok.Set("user_id", uuid.New()))
			},
		},
		{
			name: "missing email",
			setup: func(tok *paseto.Token) {
				tok.SetString("id", uuid.New().String())
				require.NoError(t, tok.Set("user_id", uuid.New()))
			},
		},
		{
			name: "missing user_id",
			setup: func(tok *paseto.Token) {
				tok.SetString("id", uuid.New().String())
				tok.SetString("email", "a@b.c")
			},
		},
		{
			name: "user_id with wrong type (int)",
			setup: func(tok *paseto.Token) {
				tok.SetString("id", uuid.New().String())
				tok.SetString("email", "a@b.c")
				require.NoError(t, tok.Set("user_id", 42))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token := forge(tt.setup)

			got, err := a.VerifyToken(token)
			require.Error(t, err, "deve falhar na validação semântica")
			require.NotErrorIs(t, err, ports.ErrInvalidToken,
				"criptografia está OK — falha deve ser no field parsing, não no parse do token")
			require.Equal(t, ports.Claims{}, got)
		})
	}
}
func TestPasetoAuthenticator_RoundTrip(t *testing.T) {
	a := newTestAuthenticator(t)
	now := time.Now().Truncate(time.Second)

	cases := []ports.Claims{
		{
			ID: uuid.New(), UserID: uuid.New(),
			Email:    "simple@example.com",
			IssuedAt: now, ExpiresAt: now.Add(time.Hour),
		},
		{
			ID: uuid.NewV7(), UserID: uuid.NewV7(),
			Email:    "user+tag@sub.example.com",
			IssuedAt: now.Add(-time.Minute), ExpiresAt: now.Add(24 * time.Hour),
		},
		{
			ID: uuid.New(), UserID: uuid.New(),
			Email:    "usuário+日本@exemplo.com",
			IssuedAt: now, ExpiresAt: now.Add(time.Hour),
		},
	}

	for i, claims := range cases {
		t.Run(fmt.Sprintf("case_%d", i), func(t *testing.T) {
			token, err := a.CreateToken(claims)
			require.NoError(t, err)

			got, err := a.VerifyToken(token)
			require.NoError(t, err)
			require.Equal(t, claims.ID, got.ID)
			require.Equal(t, claims.UserID, got.UserID)
			require.Equal(t, claims.Email, got.Email)
			require.True(t, claims.IssuedAt.Equal(got.IssuedAt))
			require.True(t, claims.ExpiresAt.Equal(got.ExpiresAt))
		})
	}
}
