package domain

import (
	"errors"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"uuid"
)

var ErrInvalidCPF = errors.New("invalid cpf")
var ErrInvalidEmail = errors.New("invalid email")

var reNonDigits = regexp.MustCompile(`\D`)

type CPF string
type Email string

type User struct {
	ID           uuid.UUID
	Name         string
	CPF          CPF
	Email        Email
	PasswordHash []byte
	CreatedAt    time.Time
	UpdatedAt    *time.Time
}

func ParseCPF(raw string) (CPF, error) {
	digits := reNonDigits.ReplaceAllString(raw, "")
	cpf := CPF(digits)
	if !cpf.isValid() {
		return "", ErrInvalidCPF
	}
	return cpf, nil
}

func (c CPF) String() string {
	return string(c)
}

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
func (e Email) String() string {
	return string(e)
}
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
