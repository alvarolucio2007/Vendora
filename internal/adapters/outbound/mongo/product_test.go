package mongo_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"
)

func cleanupProducts(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	_, err := testColl.Deleter().Filter(bson.D{}).DeleteMany(ctx)
	require.NoError(t, err)
}

func seedProduct(t *testing.T, product domain.Product) {
	t.Helper()
	require.NoError(t, testRepo.Create(context.Background(), product))
}

func newProduct(overrides ...func(*domain.Product)) domain.Product {
	now := time.Now().UTC().Truncate(time.Millisecond)
	p := domain.Product{
		ID:           uuid.New(),
		Name:         "Test Product",
		Description:  "Test Description",
		PriceInCents: 1000,
		Category:     "test",
		Stock:        10,
		Specs:        map[string]any{"color": "black"},
		CreatedAt:    now,
		UpdatedAt:    &now,
	}
	for _, fn := range overrides {
		fn(&p)
	}
	return p
}

func TestProductRepo_Create(t *testing.T) {
	cleanupProducts(t)

	t.Run("should persist a valid product", func(t *testing.T) {
		p := newProduct()
		require.NoError(t, testRepo.Create(context.Background(), p))

		got, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		require.Equal(t, p.ID, got.ID)
		require.Equal(t, p.Name, got.Name)
		require.Equal(t, p.Description, got.Description)
		require.Equal(t, p.PriceInCents, got.PriceInCents)
		require.Equal(t, p.Category, got.Category)
		require.Equal(t, p.Stock, got.Stock)
		require.Equal(t, p.Specs, got.Specs)
	})

	t.Run("should accept product with nil specs", func(t *testing.T) {
		p := newProduct(func(p *domain.Product) { p.Specs = nil })
		require.NoError(t, testRepo.Create(context.Background(), p))

		got, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		require.Nil(t, got.Specs)
	})

	t.Run("should accept product with zero stock and price", func(t *testing.T) {
		p := newProduct(func(p *domain.Product) {
			p.Stock = 0
			p.PriceInCents = 0
		})
		require.NoError(t, testRepo.Create(context.Background(), p))

		got, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		require.Equal(t, int64(0), got.Stock)
		require.Equal(t, int64(0), got.PriceInCents)
	})

	t.Run("should fail on duplicate ID", func(t *testing.T) {
		p := newProduct()
		require.NoError(t, testRepo.Create(context.Background(), p))

		err := testRepo.Create(context.Background(), p)
		require.Error(t, err)
	})

	t.Run("should fail with canceled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		err := testRepo.Create(ctx, newProduct())
		require.Error(t, err)
	})
}

func TestProductRepo_ReadByID(t *testing.T) {
	cleanupProducts(t)

	t.Run("should return existing product", func(t *testing.T) {
		p := newProduct()
		seedProduct(t, p)

		got, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		require.Equal(t, p.ID, got.ID)
		require.Equal(t, p.Name, got.Name)
	})

	t.Run("should return ErrProductNotFound when ID does not exist", func(t *testing.T) {
		_, err := testRepo.ReadByID(context.Background(), uuid.New())
		require.ErrorIs(t, err, domain.ErrProductNotFound)
	})

	t.Run("should return ErrProductNotFound for uuid.Nil", func(t *testing.T) {
		_, err := testRepo.ReadByID(context.Background(), uuid.Nil())
		require.ErrorIs(t, err, domain.ErrProductNotFound)
	})

	t.Run("should fail with canceled context", func(t *testing.T) {
		p := newProduct()
		seedProduct(t, p)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := testRepo.ReadByID(ctx, p.ID)
		require.Error(t, err)
	})
}

func TestProductRepo_Update(t *testing.T) {
	cleanupProducts(t)

	t.Run("should update all mutable fields", func(t *testing.T) {
		p := newProduct()
		seedProduct(t, p)
		now := time.Now().UTC().Truncate(time.Millisecond)
		updated := p
		updated.Name = "Updated Name"
		updated.Description = "Updated Description"
		updated.PriceInCents = 9999
		updated.Stock = 99
		updated.Category = "updated-category"
		updated.Specs = map[string]any{"size": "XL"}
		updated.UpdatedAt = &now

		require.NoError(t, testRepo.Update(context.Background(), updated))

		got, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		require.Equal(t, "Updated Name", got.Name)
		require.Equal(t, "Updated Description", got.Description)
		require.Equal(t, int64(9999), got.PriceInCents)
		require.Equal(t, int64(99), got.Stock)
		require.Equal(t, "updated-category", got.Category)
		require.Equal(t, map[string]any{"size": "XL"}, got.Specs)
	})

	t.Run("should return ErrProductNotFound when ID does not exist", func(t *testing.T) {
		err := testRepo.Update(context.Background(), newProduct())
		require.ErrorIs(t, err, domain.ErrProductNotFound)
	})

	t.Run("should allow updating stock to zero", func(t *testing.T) {
		p := newProduct()
		seedProduct(t, p)

		updated := p
		updated.Stock = 0

		require.NoError(t, testRepo.Update(context.Background(), updated))

		got, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		require.Equal(t, int64(0), got.Stock)
	})

	t.Run("should fail with canceled context", func(t *testing.T) {
		p := newProduct()
		seedProduct(t, p)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		err := testRepo.Update(ctx, p)
		require.Error(t, err)
	})
}

func TestProductRepo_Delete(t *testing.T) {
	cleanupProducts(t)

	t.Run("should delete existing product", func(t *testing.T) {
		p := newProduct()
		seedProduct(t, p)

		require.NoError(t, testRepo.Delete(context.Background(), p.ID))

		_, err := testRepo.ReadByID(context.Background(), p.ID)
		require.ErrorIs(t, err, domain.ErrProductNotFound)
	})

	t.Run("should return ErrProductNotFound when ID does not exist", func(t *testing.T) {
		err := testRepo.Delete(context.Background(), uuid.New())
		require.ErrorIs(t, err, domain.ErrProductNotFound)
	})

	t.Run("should fail with canceled context", func(t *testing.T) {
		p := newProduct()
		seedProduct(t, p)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		err := testRepo.Delete(ctx, p.ID)
		require.Error(t, err)

		got, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		require.Equal(t, p.ID, got.ID)
	})
}

func TestProductRepo_ListAll(t *testing.T) {
	cleanupProducts(t)

	p1 := newProduct(func(p *domain.Product) { p.Name = "A" })
	p2 := newProduct(func(p *domain.Product) { p.Name = "B" })
	p3 := newProduct(func(p *domain.Product) { p.Name = "C" })
	seedProduct(t, p1)
	seedProduct(t, p2)
	seedProduct(t, p3)

	t.Run("should return all products", func(t *testing.T) {
		got, err := testRepo.ListAll(context.Background(), 10, 0)
		require.NoError(t, err)
		require.Len(t, got, 3)
	})

	t.Run("should respect limit", func(t *testing.T) {
		got, err := testRepo.ListAll(context.Background(), 2, 0)
		require.NoError(t, err)
		require.Len(t, got, 2)
	})

	t.Run("should respect offset", func(t *testing.T) {
		got, err := testRepo.ListAll(context.Background(), 10, 2)
		require.NoError(t, err)
		require.Len(t, got, 1)
	})

	t.Run("should return empty slice for offset beyond count", func(t *testing.T) {
		got, err := testRepo.ListAll(context.Background(), 10, 100)
		require.NoError(t, err)
		require.NotNil(t, got)
		require.Empty(t, got)
	})

	t.Run("should return empty slice on empty collection", func(t *testing.T) {
		cleanupProducts(t)

		got, err := testRepo.ListAll(context.Background(), 10, 0)
		require.NoError(t, err)
		require.NotNil(t, got)
		require.Empty(t, got)

		seedProduct(t, p1)
		seedProduct(t, p2)
		seedProduct(t, p3)
	})

	t.Run("should fail with canceled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := testRepo.ListAll(ctx, 10, 0)
		require.Error(t, err)
	})
}

func TestProductRepo_ListByName(t *testing.T) {
	cleanupProducts(t)

	p1 := newProduct(func(p *domain.Product) { p.Name = "Laptop" })
	p2 := newProduct(func(p *domain.Product) { p.Name = "Laptop" })
	p3 := newProduct(func(p *domain.Product) { p.Name = "Phone" })
	seedProduct(t, p1)
	seedProduct(t, p2)
	seedProduct(t, p3)

	t.Run("should return all products matching name", func(t *testing.T) {
		got, err := testRepo.ListByName(context.Background(), "Laptop")
		require.NoError(t, err)
		require.Len(t, got, 2)
		for _, p := range got {
			require.Equal(t, "Laptop", p.Name)
		}
	})

	t.Run("should return empty slice when name does not exist", func(t *testing.T) {
		got, err := testRepo.ListByName(context.Background(), "NonExistent")
		require.NoError(t, err)
		require.NotNil(t, got)
		require.Empty(t, got)
	})

	t.Run("should return empty slice for empty name", func(t *testing.T) {
		got, err := testRepo.ListByName(context.Background(), "")
		require.NoError(t, err)
		require.NotNil(t, got)
		require.Empty(t, got)
	})

	t.Run("should be case-sensitive", func(t *testing.T) {
		got, err := testRepo.ListByName(context.Background(), "laptop")
		require.NoError(t, err)
		require.NotNil(t, got)
		require.Empty(t, got)
	})

	t.Run("should fail with canceled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := testRepo.ListByName(ctx, "Laptop")
		require.Error(t, err)
	})
}
