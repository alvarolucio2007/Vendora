package domain_test

import (
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/domain"
)

func validProduct() domain.Product {
	now := time.Now()
	return domain.Product{
		ID:           uuid.New(),
		Name:         "Mechanical Keyboard",
		Description:  "Switch tactile",
		PriceInCents: 29900,
		Category:     "peripherals",
		Stock:        10,
		Specs:        nil,
		CreatedAt:    now,
		UpdatedAt:    &now,
	}
}

func TestProduct_Validate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(p *domain.Product)
		wantErr error
	}{
		{
			name:    "valid product",
			mutate:  func(p *domain.Product) {},
			wantErr: nil,
		},
		{
			name:    "zero uuid",
			mutate:  func(p *domain.Product) { p.ID = uuid.Nil() },
			wantErr: domain.ErrInvalidProduct,
		},
		{
			name:    "empty name",
			mutate:  func(p *domain.Product) { p.Name = "" },
			wantErr: domain.ErrInvalidProduct,
		},
		{
			name:    "negative price",
			mutate:  func(p *domain.Product) { p.PriceInCents = -1 },
			wantErr: domain.ErrInvalidProduct,
		},
		{
			name:    "negative stock",
			mutate:  func(p *domain.Product) { p.Stock = -1 },
			wantErr: domain.ErrInvalidProduct,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := validProduct()
			tc.mutate(&p)

			err := p.Validate()
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Validate() error = %v, want %v", err, tc.wantErr)
			}
		})
	}
}
