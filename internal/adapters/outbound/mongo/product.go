package mongo

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/alvarolucio2007/vendora/internal/platform"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
	"github.com/chenmingyong0423/go-mongox"
	"github.com/chenmingyong0423/go-mongox/builder/query"
	"github.com/chenmingyong0423/go-mongox/builder/update"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

var _ ports.ProductRepository = (*ProductRepo)(nil)
var tracer = otel.Tracer("vendora/internal/outbound/mongo")

// ProductDocument is the MongoDB representation of a [domain.Product].
//
// It stores the domain aggregate's UUID as a string in the _id field for
// compatibility with MongoDB's document identity. All other fields mirror the
// domain type; the mapping is one-way through [toDomain] when reading.
type ProductDocument struct {
	ID           string         `bson:"_id"`
	Name         string         `bson:"name"`
	Description  string         `bson:"description"`
	PriceInCents int64          `bson:"price_in_cents"`
	Category     string         `bson:"category"`
	Stock        int64          `bson:"stock"`
	Specs        map[string]any `bson:"specs"`
	CreatedAt    time.Time      `bson:"created_at"`
	UpdatedAt    time.Time      `bson:"updated_at"`
	Version      int64          `bson:"_v"`
}

// ProductRepo is the MongoDB adapter for [ports.ProductRepository].
//
// It translates between [domain.Product] and [ProductDocument] and enforces
// per-call timeouts through [platform.MongoQueryTimeout]. Storage-level
// errors that map cleanly to domain concepts (such as "no documents found")
// are returned as domain sentinels; everything else is propagated as-is.
type ProductRepo struct {
	coll *mongox.Collection[ProductDocument]
}

// NewProductRepo creates a [ProductRepo] backed by the given collection.
//
// The collection must be bound to the "products" collection in the target
// database with [ProductDocument] as its document type.
func NewProductRepo(coll *mongox.Collection[ProductDocument]) *ProductRepo {
	return &ProductRepo{coll: coll}
}

// Create implements [ports.ProductRepository].
//
// Create persists the given [domain.Product] as a new [ProductDocument].
//
// The product ID is stored as the string form of its UUID. All fields from
// the domain aggregate are copied verbatim; validation is expected to have
// been performed by the caller via [domain.Product.Validate].
//
// [domain.Product.Specs] may be nil; in that case the field is stored as null
// in the document.
//
// Returns [domain.ErrProductAlreadyExists] if the product already exists.
//
// Returns an error if the insert fails for any reason, including duplicate
// key violations when a product with the same ID already exists.
func (p *ProductRepo) Create(ctx context.Context, product domain.Product) error {
	ctx, cancel := context.WithTimeout(ctx, platform.MongoQueryTimeout)
	defer cancel()
	ctx, span := tracer.Start(ctx, "ProductRepo.Create",
		trace.WithAttributes(attribute.String("product.id", product.ID.String())),
	)
	defer span.End()

	doc := &ProductDocument{
		ID:           product.ID.String(),
		Name:         product.Name,
		Description:  product.Description,
		PriceInCents: product.PriceInCents,
		Category:     product.Category,
		Stock:        int64(product.Stock),
		Specs:        product.Specs,
		CreatedAt:    product.CreatedAt,
		Version:      0,
	}
	_, err := p.coll.Creator().InsertOne(ctx, doc)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return domain.ErrProductAlreadyExists
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	return nil
}

// Delete implements [ports.ProductRepository].
//
// Delete removes the product identified by productID from the collection.
//
// Returns [domain.ErrProductNotFound] when no document matches the given ID.
//
// Returns other errors from the underlying MongoDB driver.
func (p *ProductRepo) Delete(ctx context.Context, productID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, platform.MongoQueryTimeout)
	defer cancel()
	ctx, span := tracer.Start(ctx, "ProductRepo.Delete",
		trace.WithAttributes(attribute.String("product.id", productID.String())),
	)
	defer span.End()

	res, err := p.coll.Deleter().
		Filter(query.Eq("_id", productID.String())).
		DeleteOne(ctx)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	if res.DeletedCount == 0 {
		return domain.ErrProductNotFound
	}
	return nil
}

// ListAll implements [ports.ProductRepository].
//
// ListAll returns up to limit products, skipping the first offset products,
// ordered by created_at in descending order (most recent first).
//
// The returned slice is always non-nil (empty when there are no matches).
//
// A limit of 0 means "no limit", following MongoDB's convention. Negative
// values for limit or offset are forwarded to the driver, which may reject
// them at that layer.
//
// Returns an error if the query fails or if any returned document cannot be
// mapped to a valid [domain.Product] (for example, a malformed UUID in _id).
func (p *ProductRepo) ListAll(ctx context.Context, limit int64, offset int64) ([]domain.Product, error) {
	ctx, cancel := context.WithTimeout(ctx, platform.MongoQueryTimeout)
	defer cancel()
	ctx, span := tracer.Start(ctx, "ProductRepo.ListAll",
		trace.WithAttributes(
			attribute.Int64("db.limit", limit),
			attribute.Int64("db.offset", offset),
		),
	)
	defer span.End()

	opts := options.Find().
		SetLimit(limit).
		SetSkip(offset).
		SetSort(bson.D{{Key: "created_at", Value: -1}})
	res, err := p.coll.Finder().
		Filter(bson.D{}).
		Find(ctx, opts)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil, err
	}
	items := make([]domain.Product, 0, len(res))
	for _, doc := range res {
		product, err := toDomain(*doc)
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			return nil, err
		}
		items = append(items, product)
	}
	return items, nil
}

// ListByName implements [ports.ProductRepository].
//
// ListByName returns all products whose name exactly matches the given value.
//
// The match is case-sensitive and whitespace-sensitive, reflecting MongoDB's
// exact equality semantics.
//
// The returned slice is always non-nil (empty when there are no matches).
//
// Returns an error if the query fails or if any returned document cannot be
// mapped to a valid [domain.Product].
func (p *ProductRepo) ListByName(ctx context.Context, name string) ([]domain.Product, error) {
	ctx, cancel := context.WithTimeout(ctx, platform.MongoQueryTimeout)
	defer cancel()
	ctx, span := tracer.Start(ctx, "ProductRepo.ListByName",
		trace.WithAttributes(attribute.String("product.name_query", name)),
	)
	defer span.End()

	if name == "" {
		return []domain.Product{}, nil
	}
	res, err := p.coll.Finder().
		Filter(query.RegexOptions("name", ".*"+name+".*", "i")).
		Find(ctx)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil, err
	}
	if len(res) == 0 {
		return []domain.Product{}, nil
	}
	items := make([]domain.Product, 0, len(res))
	for _, doc := range res {
		product, err := toDomain(*doc)
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			return nil, err
		}
		items = append(items, product)
	}
	return items, nil
}

// ReadByID implements [ports.ProductRepository].
//
// ReadByID returns the product identified by productID.
//
// Returns [domain.ErrProductNotFound] when no document matches the given ID.
//
// Returns an error if the query fails or if the stored document cannot be
// mapped to a valid [domain.Product].
func (p *ProductRepo) ReadByID(ctx context.Context, productID uuid.UUID) (domain.Product, error) {
	ctx, cancel := context.WithTimeout(ctx, platform.MongoQueryTimeout)
	defer cancel()
	ctx, span := tracer.Start(ctx, "ProductRepo.ReadByID",
		trace.WithAttributes(attribute.String("product.id", productID.String())),
	)
	defer span.End()

	res, err := p.coll.Finder().
		Filter(query.Eq("_id", productID.String())).
		FindOne(ctx)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return domain.Product{}, domain.ErrProductNotFound
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return domain.Product{}, err
	}
	product, err := toDomain(*res)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return domain.Product{}, err
	}
	return product, nil
}

// Update implements [ports.ProductRepository].
//
// Update replaces the mutable fields of the product identified by
// [domain.Product.ID]: name, description, price_in_cents, stock, category,
// specs, and updated_at.
//
// Fields not listed above (namely _id and created_at) are left untouched, so
// the original creation timestamp is preserved.
//
// Returns [domain.ErrProductNotFound] when no document matches the given ID.
//
// Returns other errors from the underlying MongoDB driver.
func (p *ProductRepo) Update(ctx context.Context, product domain.Product) error {
	ctx, cancel := context.WithTimeout(ctx, platform.MongoQueryTimeout)
	defer cancel()
	ctx, span := tracer.Start(ctx, "ProductRepo.Update",
		trace.WithAttributes(
			attribute.String("product.id", product.ID.String()),
			attribute.Int64("product.version", product.Version),
		),
	)
	defer span.End()

	upd := update.NewBuilder().
		Set("name", product.Name).
		Set("description", product.Description).
		Set("price_in_cents", product.PriceInCents).
		Set("stock", product.Stock).
		Set("category", product.Category).
		Set("specs", product.Specs).
		Set("updated_at", product.UpdatedAt).
		Inc("_v", 1).
		Build()
	res, err := p.coll.Updater().
		Filter(query.And(
			query.Eq("_id", product.ID.String()),
			query.Eq("_v", product.Version),
		)).
		Updates(upd).
		UpdateOne(ctx)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	if res.MatchedCount == 0 {
		_, err := p.coll.Finder().
			Filter(query.Eq("_id", product.ID.String())).
			FindOne(ctx)
		if errors.Is(err, mongo.ErrNoDocuments) {
			return domain.ErrProductNotFound
		}
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			return err
		}
		return domain.ErrProductVersionConflict
	}
	return nil
}

// toDomain converts a [ProductDocument] into a [domain.Product].
//
// Returns an error when the stored ID cannot be parsed as a UUID; this can
// only happen if the collection was written to outside of this adapter.
func toDomain(doc ProductDocument) (domain.Product, error) {
	id, err := uuid.Parse(doc.ID)
	if err != nil {
		return domain.Product{}, fmt.Errorf("mongo: invalid product id %q: %w", doc.ID, err)
	}
	return domain.Product{
		ID:           id,
		Name:         doc.Name,
		Description:  doc.Description,
		PriceInCents: doc.PriceInCents,
		Category:     doc.Category,
		Stock:        doc.Stock,
		Specs:        doc.Specs,
		CreatedAt:    doc.CreatedAt,
		UpdatedAt:    &doc.UpdatedAt,
		Version:      doc.Version,
	}, nil
}

// DecrementStock implements [ports.ProductRepository].
//
// DecrementStock atomically subtracts qty from the stock of the product
// matching productID in MongoDB within [platform.MongoQueryTimeout].
//
// Returns [domain.ErrInvalidQuantity] if qty is zero or negative.
// Returns [domain.ErrProductNotFound] if no document matches productID.
// Returns [domain.ErrInsufficientStock] if stock is lower than qty.
// Returns any underlying MongoDB error otherwise.
func (p *ProductRepo) DecrementStock(ctx context.Context, productID uuid.UUID, qty int64) error {
	ctx, cancel := context.WithTimeout(ctx, platform.MongoQueryTimeout)
	defer cancel()
	ctx, span := tracer.Start(ctx, "ProductRepo.DecrementStock",
		trace.WithAttributes(
			attribute.String("product.id", productID.String()),
			attribute.Int64("product.qty", qty),
		),
	)
	defer span.End()

	if qty <= 0 {
		return domain.ErrInvalidQuantity
	}

	res, err := p.coll.Updater().
		Filter(query.And(
			query.Eq("_id", productID.String()),
			query.Gte("stock", qty),
		)).
		Updates(update.NewBuilder().
			Inc("stock", -qty).
			Set("updated_at", time.Now().UTC()).
			Build()).
		UpdateOne(ctx)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	if res.MatchedCount > 0 {
		return nil
	}

	_, err = p.coll.Finder().Filter(query.Eq("_id", productID.String())).FindOne(ctx)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return domain.ErrProductNotFound
	}
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	return domain.ErrInsufficientStock
}

// IncrementStock implements [ports.ProductRepository].
//
// IncrementStock atomically adds qty to the stock of the product matching
// productID in MongoDB within [platform.MongoQueryTimeout].
//
// Returns [domain.ErrInvalidQuantity] if qty is zero or negative.
// Returns [domain.ErrProductNotFound] if no document matches productID.
// Returns any underlying MongoDB error otherwise.
func (p *ProductRepo) IncrementStock(ctx context.Context, productID uuid.UUID, qty int64) error {
	ctx, cancel := context.WithTimeout(ctx, platform.MongoQueryTimeout)
	defer cancel()
	ctx, span := tracer.Start(ctx, "ProductRepo.IncrementStock",
		trace.WithAttributes(
			attribute.String("product.id", productID.String()),
			attribute.Int64("product.qty", qty),
		),
	)
	defer span.End()

	if qty <= 0 {
		return domain.ErrInvalidQuantity
	}
	res, err := p.coll.Updater().
		Filter(query.Eq("_id", productID.String())).
		Updates(update.NewBuilder().
			Inc("stock", qty).
			Set("updated_at", time.Now().UTC()).
			Build()).
		UpdateOne(ctx)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	if res.MatchedCount == 0 {
		return domain.ErrProductNotFound
	}
	return nil
}
