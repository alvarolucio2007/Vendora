package domain

import (
	"errors"
	"strings"
	"time"
	"uuid"
)

var (
	// ErrInvalidProduct indicates that a [Product] failed domain validation.
	//
	// Returned by [Product.Validate] when any required field is missing or any
	// numeric field is negative.
	ErrInvalidProduct = errors.New("invalid product")

	// ErrProductNotFound indicates that a requested product does not exist.
	//
	// Returned by product repository implementations when a lookup, update, or
	// delete targets an identifier that is not present in storage.
	ErrProductNotFound = errors.New("product not found")

	ErrProductAlreadyExists = errors.New("product already exists")

	ErrProductVersionConflict = errors.New("product version conflict")
)

// Product is the core aggregate representing a sellable item.
//
// All fields are required for a valid product except [Product.Specs], which
// may be nil. Use [Product.Validate] to check invariants before persisting.
type Product struct {
	ID           uuid.UUID
	Name         string
	Description  string
	PriceInCents int64
	Category     string
	Stock        int64
	Specs        map[string]any
	CreatedAt    time.Time
	UpdatedAt    *time.Time
	Version      int64
}

// Validate checks the product's domain invariants.
//
// Returns [ErrInvalidProduct] if any of the following holds:
//   - [Product.ID] is the zero UUID.
//   - [Product.Name] is empty.
//   - [Product.PriceInCents] is negative.
//   - [Product.Stock] is negative.
//
// Returns nil otherwise. Note that [Product.Description], [Product.Category],
// [Product.Specs], [Product.CreatedAt] and [Product.UpdatedAt] are not
// validated by this method.
func (p Product) Validate() error {
	if p.ID == uuid.Nil() {
		return ErrInvalidProduct
	}
	if strings.TrimSpace(p.Name) == "" {
		return ErrInvalidProduct
	}
	if p.PriceInCents < 0 {
		return ErrInvalidProduct
	}
	if p.Stock < 0 {
		return ErrInvalidProduct
	}
	return nil
}
