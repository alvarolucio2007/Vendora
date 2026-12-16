package service

import (
	"context"
	"strings"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/domain"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
)

type ProductService struct {
	repo ports.ProductRepository
}

func NewProductService(repo ports.ProductRepository) *ProductService {
	return &ProductService{repo: repo}
}

type CreateProductPayload struct {
	Name         string
	Description  string
	PriceInCents int64
	Category     string
	Stock        int64
	Specs        map[string]any
}

func (p *ProductService) CreateProduct(ctx context.Context, payload CreateProductPayload) (uuid.UUID, error) {
	productID := uuid.NewV7()
	product := domain.Product{
		ID:           productID,
		Name:         payload.Name,
		Description:  payload.Description,
		PriceInCents: payload.PriceInCents,
		Category:     payload.Category,
		Stock:        payload.Stock,
		Specs:        payload.Specs,
		CreatedAt:    time.Now(),
		Version:      0,
	}
	if err := product.Validate(); err != nil {
		return uuid.Nil(), err
	}
	if err := p.repo.Create(ctx, product); err != nil {
		return uuid.Nil(), err
	}
	return productID, nil
}
func (p *ProductService) ReadByID(ctx context.Context, productID uuid.UUID) (domain.Product, error) {
	product, err := p.repo.ReadByID(ctx, productID)
	if err != nil {
		return domain.Product{}, err
	}
	return product, nil
}
func (p *ProductService) ListByName(ctx context.Context, name string) ([]domain.Product, error) {
	if strings.TrimSpace(name) == "" {
		return nil, domain.ErrInvalidInput
	}
	products, err := p.repo.ListByName(ctx, name)
	if err != nil {
		return nil, err
	}
	return products, nil
}
func (p *ProductService) ListAll(ctx context.Context, limit, offset int64) ([]domain.Product, error) {
	if limit <= 0 || offset < 0 {
		return nil, domain.ErrInvalidInput
	}
	if limit > 100 {
		limit = 100
	}
	products, err := p.repo.ListAll(ctx, limit, offset)
	if err != nil {
		return nil, err
	}
	return products, nil
}

type UpdateProductPayload struct {
	ID           uuid.UUID
	Name         *string
	Description  *string
	PriceInCents *int64
	Category     *string
	Stock        *int64
	Specs        *map[string]any
	Version      int64
}

func (p *ProductService) Update(ctx context.Context, payload UpdateProductPayload) (domain.Product, error) {
	product, err := p.repo.ReadByID(ctx, payload.ID)
	if err != nil {
		return domain.Product{}, err
	}
	if payload.Name != nil {
		product.Name = *payload.Name
	}
	if payload.Description != nil {
		product.Description = *payload.Description
	}
	if payload.PriceInCents != nil {
		product.PriceInCents = *payload.PriceInCents
	}
	if payload.Category != nil {
		product.Category = *payload.Category
	}
	if payload.Stock != nil {
		product.Stock = *payload.Stock
	}
	if payload.Specs != nil {
		product.Specs = *payload.Specs
	}
	now := time.Now()
	product.UpdatedAt = &now
	if err := product.Validate(); err != nil {
		return domain.Product{}, err
	}
	product.Version = payload.Version
	if err := p.repo.Update(ctx, product); err != nil {
		return domain.Product{}, err
	}
	product.Version++
	return product, nil
}
func (p *ProductService) Delete(ctx context.Context, productID uuid.UUID) error {
	if err := p.repo.Delete(ctx, productID); err != nil {
		return err
	}
	return nil
}
