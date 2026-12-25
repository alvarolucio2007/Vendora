package service

import (
	"context"
	"errors"
	"strings"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/domain"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// ProductService orchestrates product-related use cases: creation, lookup,
// update, deletion and listing.
//
// It depends on the outbound port [ports.ProductRepository] only and does not
// know about concrete adapters, keeping it implementation-agnostic.
//
// All write operations validate the aggregate through [domain.Product.Validate]
// before reaching the repository. Pagination and filter inputs are validated
// at this layer so the repository receives only well-formed arguments.
type ProductService struct {
	repo ports.ProductRepository
}

// NewProductService wires the outbound port required by [ProductService].
//
// The repository is mandatory: passing nil yields a service that panics on the
// first method call.
func NewProductService(repo ports.ProductRepository) *ProductService {
	return &ProductService{repo: repo}
}

// CreateProductPayload carries the raw input for [ProductService.CreateProduct].
//
// All fields except [CreateProductPayload.Specs] are required and validated
// through [domain.Product.Validate] before persistence. [CreateProductPayload.Specs]
// may be nil.
type CreateProductPayload struct {
	Name         string
	Description  string
	PriceInCents int64
	Category     string
	Stock        int64
	Specs        map[string]any
}

// CreateProduct implements the product-creation use case.
//
// It generates a UUIDv7 for the new product, sets [domain.Product.Version] to
// zero and [domain.Product.CreatedAt] to the current time, validates the
// aggregate through [domain.Product.Validate], and persists it through
// [ports.ProductRepository.Create].
//
// The plain [domain.Product.UpdatedAt] is left nil on creation; the repository
// is expected to store the field as-is.
//
// Returns the generated product ID on success.
//
// Can return [domain.ErrInvalidProduct] when [domain.Product.Validate] rejects
// the payload (empty or whitespace-only name, negative price, negative stock).
//
// Can return errors from the repository if the persistence fails (for example,
// a duplicate key on the generated ID, which is statistically unreachable with
// UUIDv7 but still propagates).
func (p *ProductService) CreateProduct(ctx context.Context, payload CreateProductPayload) (uuid.UUID, error) {
	ctx, span := tracer.Start(ctx, "ProductService.CreateProduct")
	defer span.End()

	productID := uuid.NewV7()
	span.SetAttributes(attribute.String("product.id", productID.String()))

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
		if !errors.Is(err, domain.ErrProductAlreadyExists) {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		return uuid.Nil(), err
	}
	return productID, nil
}

// ReadByID returns the [domain.Product] identified by productID.
//
// Can return [domain.ErrProductNotFound] when no product matches the given
// id.
//
// Can return other errors from the repository layer.
func (p *ProductService) ReadByID(ctx context.Context, productID uuid.UUID) (domain.Product, error) {
	ctx, span := tracer.Start(ctx, "ProductService.ReadByID",
		trace.WithAttributes(attribute.String("product.id", productID.String())),
	)
	defer span.End()

	product, err := p.repo.ReadByID(ctx, productID)
	if err != nil {
		if !errors.Is(err, domain.ErrProductNotFound) {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		return domain.Product{}, err
	}
	return product, nil
}

// ListByName returns all products whose name matches the given value.
//
// The input is checked with [strings.TrimSpace] before hitting the repository:
// empty or whitespace-only values yield [domain.ErrInvalidInput] without a
// round-trip.
//
// The match semantics are delegated to the repository (implementations are
// expected to perform an exact match).
//
// Returns an empty (non-nil) slice when no product matches.
//
// Can return [domain.ErrInvalidInput] when the name is empty or contains only
// whitespace.
//
// Can return other errors from the repository layer.
func (p *ProductService) ListByName(ctx context.Context, name string) ([]domain.Product, error) {
	ctx, span := tracer.Start(ctx, "ProductService.ListByName",
		trace.WithAttributes(attribute.String("product.name_query", name)),
	)
	defer span.End()

	if strings.TrimSpace(name) == "" {
		return nil, domain.ErrInvalidInput
	}
	products, err := p.repo.ListByName(ctx, name)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil, err
	}
	span.SetAttributes(attribute.Int("result.count", len(products)))
	return products, nil
}

// ListAll returns products in a deterministic order, paginated by limit and
// offset.
//
// The pagination contract enforced at this layer:
//   - [limit] must be strictly positive; zero or negative yields
//     [domain.ErrInvalidInput].
//   - [limit] is capped at 100; larger values are silently reduced to 100.
//   - [offset] must be non-negative; negative yields [domain.ErrInvalidInput].
//
// A valid [offset] that exceeds the total count is not an error: the returned
// slice is simply empty.
//
// Returns an empty (non-nil) slice when there are no products.
//
// Can return [domain.ErrInvalidInput] when limit is zero or negative, or when
// offset is negative.
//
// Can return other errors from the repository layer.
func (p *ProductService) ListAll(ctx context.Context, limit, offset int64) ([]domain.Product, error) {
	ctx, span := tracer.Start(ctx, "ProductService.ListAll",
		trace.WithAttributes(
			attribute.Int64("pagination.limit", limit),
			attribute.Int64("pagination.offset", offset),
		),
	)
	defer span.End()

	if limit <= 0 || offset < 0 {
		return nil, domain.ErrInvalidInput
	}
	if limit > 100 {
		limit = 100
	}
	span.SetAttributes(attribute.Int64("pagination.effective_limit", limit))

	products, err := p.repo.ListAll(ctx, limit, offset)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil, err
	}
	span.SetAttributes(attribute.Int("result.count", len(products)))
	return products, nil
}

// UpdateProductPayload carries the input for [ProductService.Update].
//
// Every field except [UpdateProductPayload.ID] and [UpdateProductPayload.Version]
// is optional: nil means "leave unchanged". Non-nil pointers override the
// corresponding field in the loaded product.
//
// [UpdateProductPayload.Version] is the optimistic-lock token the caller read
// before mutating. It is forwarded verbatim to [ports.ProductRepository.Update]
// and is used by the repository as the version filter: if the stored product's
// version differs, the repository must refuse the write.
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

// Update implements the partial-update use case for products with optimistic
// locking.
//
// The flow:
//  1. Load the current product through [ports.ProductRepository.ReadByID].
//  2. Apply only the non-nil pointer fields from the payload.
//  3. Stamp [domain.Product.UpdatedAt] with the current time.
//  4. Validate the resulting aggregate through [domain.Product.Validate].
//  5. Set [domain.Product.Version] to the value from [UpdateProductPayload.Version]
//     (not the version read from storage), so the repository's version filter
//     reflects the caller's expectation.
//  6. Persist through [ports.ProductRepository.Update].
//  7. Increment [domain.Product.Version] on the returned struct to match what
//     the repository persisted.
//
// Note that the repository is responsible for the actual version bump (e.g.
// via an atomic increment) and for the version-equality check. This service
// does not re-read the product after the update.
//
// On success, returns the updated [domain.Product] with [domain.Product.Version]
// already incremented.
//
// Can return [domain.ErrProductNotFound] when no product matches
// [UpdateProductPayload.ID] on the initial load.
//
// Can return [domain.ErrProductVersionConflict] when the repository refuses the
// write because the stored version differs from
// [UpdateProductPayload.Version].
//
// Can return [domain.ErrInvalidProduct] when [domain.Product.Validate] rejects
// the merged aggregate (empty or whitespace-only name, negative price, negative
// stock).
//
// Can return other errors from the repository layer.
func (p *ProductService) Update(ctx context.Context, payload UpdateProductPayload) (domain.Product, error) {
	ctx, span := tracer.Start(ctx, "ProductService.Update",
		trace.WithAttributes(
			attribute.String("product.id", payload.ID.String()),
			attribute.Int64("product.version", payload.Version),
		),
	)
	defer span.End()

	product, err := p.repo.ReadByID(ctx, payload.ID)
	if err != nil {
		if !errors.Is(err, domain.ErrProductNotFound) {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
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
		if !errors.Is(err, domain.ErrProductNotFound) && !errors.Is(err, domain.ErrProductVersionConflict) {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		return domain.Product{}, err
	}
	product.Version++
	return product, nil
}

// Delete removes the product identified by productID.
//
// Can return [domain.ErrProductNotFound] when no product matches the given id.
//
// Can return other errors from the repository layer (for example, a
// referential constraint refusal).
func (p *ProductService) Delete(ctx context.Context, productID uuid.UUID) error {
	ctx, span := tracer.Start(ctx, "ProductService.Delete",
		trace.WithAttributes(attribute.String("product.id", productID.String())),
	)
	defer span.End()

	if err := p.repo.Delete(ctx, productID); err != nil {
		if !errors.Is(err, domain.ErrProductNotFound) {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		return err
	}
	return nil
}
