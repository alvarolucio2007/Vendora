// Package domain contains Vendora's core entities, value objects, sentinels,
// and validation rules.
package domain

import (
	"errors"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"uuid"
)

var (
	// ErrInvalidCPF indicates that a CPF string does not have 11 digits or fails check-digit validation.
	ErrInvalidCPF = errors.New("invalid cpf")
	// ErrCPFAlreadyExists indicates that a user with the given CPF already exists.
	ErrCPFAlreadyExists = errors.New("cpf already exists")
	// ErrInvalidEmail indicates that an email address is malformed or cannot be normalized.
	ErrInvalidEmail = errors.New("invalid email")
	// ErrEmailAlreadyExists indicates that a user with the given email already exists.
	ErrEmailAlreadyExists = errors.New("email already exists")
	// ErrInvalidName indicates that the inserted name is invalid, including, for example, only whitespaces.
	ErrInvalidName = errors.New("invalid name")
	// ErrInvalidCredentials indicates that either the username or password are wrong.
	ErrInvalidCredentials = errors.New("invalid credentials")
	// ErrNotFound indicates that the resource was not found.
	ErrNotFound = errors.New("not found")
	// ErrUnauthorized indicates that the caller is not authenticated or lacks permission for the requested operation.
	ErrUnauthorized = errors.New("unauthorized")

	reNonDigits = regexp.MustCompile(`\D`)
)

type (
	// CPF represents a validated Brazilian taxpayer identification number stored as 11 digits.
	CPF string
	// Email represents a trimmed, lowercased email address.
	Email string
)

// User represents a domain user entity.
type User struct {
	ID           uuid.UUID
	Name         string
	CPF          CPF
	Email        Email
	PasswordHash []byte
	CreatedAt    time.Time
	UpdatedAt    *time.Time
}

// ParseCPF strips non-digit characters from raw and validates the resulting 11-digit [CPF].
//
// Returns [ErrInvalidCPF] if the input is not a valid CPF.
func ParseCPF(raw string) (CPF, error) {
	digits := reNonDigits.ReplaceAllString(raw, "")
	cpf := CPF(digits)
	if !cpf.isValid() {
		return "", ErrInvalidCPF
	}
	return cpf, nil
}

// String returns the underlying digit string of [CPF].
func (c CPF) String() string {
	return string(c)
}

// allSame reports whether s is non-empty and consists of a single repeated byte.
func allSame(s string) bool {
	if len(s) == 0 {
		return false
	}
	for i := 1; i < len(s); i++ {
		if s[i] != s[0] {
			return false
		}
	}
	return true
}

// isValid validates the length, repeated-digit guard, and check digits of [CPF].
func (c CPF) isValid() bool {
	s := c.String()
	if len(s) != 11 || allSame(s) {
		return false
	}
	for i := 9; i < 11; i++ {
		soma := 0
		for j := 0; j < i; j++ {
			soma += int(s[j]-'0') * ((i + 1) - j)
		}
		dv := (soma * 10 % 11) % 10
		if dv != int(s[i]-'0') {
			return false
		}
	}
	return true
}

// String returns the underlying normalized address of [Email].
func (e Email) String() string {
	return string(e)
}

// ParseEmail trims whitespace, lowercases email, and validates its structure and domain part.
//
// Returns [ErrInvalidEmail] if the address is invalid.
func ParseEmail(email string) (Email, error) {
	normalized := strings.ToLower(strings.TrimSpace(email))
	addr, err := mail.ParseAddress(normalized)
	if err != nil || addr.Address != normalized {
		return "", ErrInvalidEmail
	}

	atIdx := strings.LastIndexByte(addr.Address, '@')
	if atIdx <= 0 || atIdx == len(addr.Address)-1 {
		return "", ErrInvalidEmail
	}

	domainPart := addr.Address[atIdx+1:]
	if !strings.Contains(domainPart, ".") || strings.HasPrefix(domainPart, ".") || strings.HasSuffix(domainPart, ".") {
		return "", ErrInvalidEmail
	}
	return Email(addr.Address), nil
}
