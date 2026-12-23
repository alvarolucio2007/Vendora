package ports

import (
	"context"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/domain"
)

// ProductRepository is the outbound port for persisting and querying
// [domain.Product].
//
// Implementations live in the adapters layer (MongoDB, in-memory, mocks) and
// must not leak storage details: methods exchange [domain.Product] and report
// failures as plain errors, optionally wrapping domain sentinels such as
// [domain.ErrProductNotFound] or [domain.ErrInvalidProduct].
//
// All methods honor the caller's [context.Context]: cancellation must abort
// the underlying operation and leave the repository in a consistent state.
type ProductRepository interface {
	// Create persists a new product.
	//
	// Callers must populate [domain.Product.ID], [domain.Product.Name],
	// [domain.Product.PriceInCents] and [domain.Product.Stock] with valid
	// values. Validation is expected to have happened before the call via
	// [domain.Product.Validate]; implementations may still reject values
	// that violate storage-level constraints.
	//
	// [domain.Product.Specs] may be nil.
	//
	// Returns an error if the product cannot be persisted, including when a
	// product with the same [domain.Product.ID] already exists.
	Create(ctx context.Context, product domain.Product) error

	// ReadByID returns the product identified by productID.
	//
	// Returns [domain.ErrProductNotFound] when no product matches the given
	// id.
	//
	// Returns an error if the record cannot be loaded or mapped to
	// [domain.Product].
	ReadByID(ctx context.Context, productID uuid.UUID) (domain.Product, error)

	// ListByName returns all products whose name exactly matches the given
	// value.
	//
	// The match is exact: case and whitespace are significant. Implementations
	// that normalize names on write must normalize on read as well and
	// document that behavior.
	//
	// The returned slice is empty (never nil) when no product matches.
	//
	// Returns an error if the query fails or if any record cannot be mapped
	// to [domain.Product].
	ListByName(ctx context.Context, name string) ([]domain.Product, error)

	// ListAll returns products in a deterministic order, paginated by limit
	// and offset.
	//
	// The pagination contract:
	//   - [limit] is the maximum number of products to return. A limit of 0
	//     means "no limit".
	//   - [offset] is the number of products to skip before returning results.
	//
	// The returned slice is empty (never nil) when there are no matches or
	// when the offset exceeds the total count.
	//
	// Implementations should use a stable sort so that consecutive calls with
	// the same limit and offset return consistent pages. The specific sort
	// order is implementation-defined.
	//
	// Returns an error if the query fails or if any record cannot be mapped
	// to [domain.Product].
	ListAll(ctx context.Context, limit, offset int64) ([]domain.Product, error)

	// Update replaces the mutable fields of an existing product.
	//
	// The product is identified by [domain.Product.ID]. Fields updated by
	// this method are implementation-defined, but at minimum
	// [domain.Product.Name], [domain.Product.Description],
	// [domain.Product.PriceInCents], [domain.Product.Category],
	// [domain.Product.Stock], [domain.Product.Specs] and
	// [domain.Product.UpdatedAt] must be persisted.
	//
	// [domain.Product.CreatedAt] is expected to be immutable and must not be
	// changed by this method.
	//
	// Returns [domain.ErrProductNotFound] when no product matches the given
	// id.
	//
	// Returns other errors if the update is refused for any other reason.
	Update(ctx context.Context, product domain.Product) error

	// Delete removes the product identified by productID.
	//
	// Returns [domain.ErrProductNotFound] when no product matches the given
	// id.
	//
	// Returns other errors if the deletion is refused (for example, by a
	// referential constraint such as existing orders referencing the
	// product).
	Delete(ctx context.Context, productID uuid.UUID) error

	// DecrementStock atomically subtracts qty from the stock of the product
	// identified by productID.
	//
	// Implementations must reject negative or zero qty and prevent stock from
	// dropping below zero (returning a domain error when insufficient).
	//
	// Returns [domain.ErrProductNotFound] when no product matches productID.
	DecrementStock(ctx context.Context, productID uuid.UUID, qty int64) error

	// IncrementStock atomically adds qty to the stock of the product
	// identified by productID.
	//
	// Implementations must reject negative or zero qty.
	//
	// Returns [domain.ErrProductNotFound] when no product matches productID.
	IncrementStock(ctx context.Context, productID uuid.UUID, qty int64) error
}
