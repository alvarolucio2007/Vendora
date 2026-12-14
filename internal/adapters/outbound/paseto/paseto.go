// Package paseto implements the authentication port with local PASETO v4
// tokens.
package paseto

import (
	"fmt"
	"uuid"

	"aidanwoods.dev/go-paseto"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
)

var _ ports.Authenticator = (*PasetoAuthenticator)(nil)

// PasetoAuthenticator creates and verifies PASETO v4 local tokens.
type PasetoAuthenticator struct {
	key paseto.V4SymmetricKey
}

// NewPasetoAuthenticator creates a new [PasetoAuthenticator].
//
// Returns an error if, for whatever reason, the symmetric key is invalid.
func NewPasetoAuthenticator(symmetricKey []byte) (*PasetoAuthenticator, error) {
	key, err := paseto.V4SymmetricKeyFromBytes(symmetricKey)
	if err != nil {
		return nil, fmt.Errorf("paseto: invalid symmetric key: %w", err)
	}
	return &PasetoAuthenticator{key: key}, nil
}

// CreateToken implements [ports.Authenticator] by encrypting claims into a
// PASETO v4 local token.
//
// Returns [ports.ErrInvalidID] if claims.ID is the zero UUID.
// Returns [ports.ErrInvalidUserID] if claims.UserID is the zero UUID.
// Returns an error if claims cannot be encoded into the token.
func (p *PasetoAuthenticator) CreateToken(claims ports.Claims) (string, error) {
	if a := uuid.Nil().Compare(claims.ID); a == 0 {
		return "", ports.ErrInvalidID
	}
	if claims.UserID == uuid.Nil() {
		return "", ports.ErrInvalidUserID
	}
	token := paseto.NewToken()
	token.SetIssuedAt(claims.IssuedAt)
	token.SetExpiration(claims.ExpiresAt)
	token.SetString("id", claims.ID.String())
	token.SetString("email", claims.Email)
	err := token.Set("user_id", claims.UserID)
	if err != nil {
		return "", fmt.Errorf("paseto: CreateToken: couldn't set user_id: %w", err)
	}
	return token.V4Encrypt(p.key, nil), nil
}

// VerifyToken implements [ports.Authenticator] by decrypting and validating a
// PASETO v4 local token before extracting its claims.
//
// Returns [ports.ErrInvalidToken] if parsing, decryption, or token validation
// fails. Returns a wrapped extraction error if a required claim is missing or
// malformed.
func (p *PasetoAuthenticator) VerifyToken(tokenString string) (ports.Claims, error) {
	parser := paseto.NewParser()
	parsedToken, err := parser.ParseV4Local(p.key, tokenString, nil)
	if err != nil {
		return ports.Claims{}, ports.ErrInvalidToken
	}
	idStr, err := parsedToken.GetString("id")
	if err != nil {
		return ports.Claims{}, fmt.Errorf("paseto: failed to parse id: %w", err)
	}
	parsedID, err := uuid.Parse(idStr)
	if err != nil {
		return ports.Claims{}, fmt.Errorf("paseto: failed to parse uuid: %w", err)
	}
	email, err := parsedToken.GetString("email")
	if err != nil {
		return ports.Claims{}, fmt.Errorf("paseto: failed to parse email: %w", err)
	}
	issuedAt, err := parsedToken.GetIssuedAt()
	if err != nil {
		return ports.Claims{}, fmt.Errorf("paseto: failed to parse issued_at: %w", err)
	}
	expiresAt, err := parsedToken.GetExpiration()
	if err != nil {
		return ports.Claims{}, fmt.Errorf("paseto: failed to parse expires_at: %w", err)
	}
	var userID uuid.UUID
	err = parsedToken.Get("user_id", &userID)
	if err != nil {
		return ports.Claims{}, fmt.Errorf("paseto: failed to parse user_id: %w", err)
	}
	claims := ports.Claims{
		ID:        parsedID,
		Email:     email,
		IssuedAt:  issuedAt,
		ExpiresAt: expiresAt,
		UserID:    userID,
	}
	return claims, nil
}
