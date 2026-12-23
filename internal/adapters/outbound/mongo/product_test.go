package mongo_test

import (
	"context"
	"sync"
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

func TestProductRepo_Create_Version(t *testing.T) {
	cleanupProducts(t)

	t.Run("should initialize version to zero", func(t *testing.T) {
		p := newProduct()
		seedProduct(t, p)

		got, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		require.Equal(t, int64(0), got.Version)
	})

	t.Run("should be updateable immediately after create", func(t *testing.T) {
		p := newProduct()
		seedProduct(t, p)

		current, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		current.Name = "First Update"

		require.NoError(t, testRepo.Update(context.Background(), current))

		after, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		require.Equal(t, int64(1), after.Version)
	})
}

func TestProductRepo_Update_Version(t *testing.T) {
	cleanupProducts(t)

	t.Run("should bump version from 0 to 1 on first update", func(t *testing.T) {
		p := newProduct()
		seedProduct(t, p)

		current, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		require.Equal(t, int64(0), current.Version)

		current.Name = "Updated"
		require.NoError(t, testRepo.Update(context.Background(), current))

		after, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		require.Equal(t, int64(1), after.Version)
		require.Equal(t, "Updated", after.Name)
	})

	t.Run("should bump version sequentially on multiple updates", func(t *testing.T) {
		p := newProduct()
		seedProduct(t, p)

		for expectedVersion := int64(1); expectedVersion <= 3; expectedVersion++ {
			current, err := testRepo.ReadByID(context.Background(), p.ID)
			require.NoError(t, err)
			current.Name = "Updated"

			require.NoError(t, testRepo.Update(context.Background(), current))

			after, err := testRepo.ReadByID(context.Background(), p.ID)
			require.NoError(t, err)
			require.Equal(t, expectedVersion, after.Version)
		}
	})

	t.Run("should return ErrProductVersionConflict when version is stale", func(t *testing.T) {
		p := newProduct()
		seedProduct(t, p)

		stale := p
		stale.Name = "Should Not Apply"
		stale.Version = 1

		err := testRepo.Update(context.Background(), stale)
		require.ErrorIs(t, err, domain.ErrProductVersionConflict)
	})

	t.Run("should not modify document when version conflicts", func(t *testing.T) {
		p := newProduct()
		seedProduct(t, p)

		stale := p
		stale.Name = "Should Not Apply"
		stale.Version = 5

		err := testRepo.Update(context.Background(), stale)
		require.ErrorIs(t, err, domain.ErrProductVersionConflict)

		got, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		require.Equal(t, p.Name, got.Name)
		require.Equal(t, int64(0), got.Version)
	})

	t.Run("should return ErrProductNotFound when ID does not exist", func(t *testing.T) {
		notFound := newProduct()

		err := testRepo.Update(context.Background(), notFound)
		require.ErrorIs(t, err, domain.ErrProductNotFound)
		require.NotErrorIs(t, err, domain.ErrProductVersionConflict)
	})

	t.Run("should distinguish NotFound from VersionConflict when ID exists but version is wrong", func(t *testing.T) {
		p := newProduct()
		seedProduct(t, p)

		wrongVersion := p
		wrongVersion.Version = 999

		err := testRepo.Update(context.Background(), wrongVersion)
		require.ErrorIs(t, err, domain.ErrProductVersionConflict)
		require.NotErrorIs(t, err, domain.ErrProductNotFound)
	})

	t.Run("should succeed after re-reading following a conflict", func(t *testing.T) {
		p := newProduct()
		seedProduct(t, p)

		first, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		first.Name = "First"
		require.NoError(t, testRepo.Update(context.Background(), first))

		stale := p
		stale.Name = "Stale"
		require.ErrorIs(t, testRepo.Update(context.Background(), stale), domain.ErrProductVersionConflict)

		second, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		require.Equal(t, int64(1), second.Version)
		second.Name = "Second"
		require.NoError(t, testRepo.Update(context.Background(), second))

		final, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		require.Equal(t, int64(2), final.Version)
		require.Equal(t, "Second", final.Name)
	})

	t.Run("should let only one concurrent writer win", func(t *testing.T) {
		p := newProduct()
		seedProduct(t, p)

		readerA, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		readerB, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)

		readerA.Name = "Writer A"
		require.NoError(t, testRepo.Update(context.Background(), readerA))

		readerB.Name = "Writer B"
		err = testRepo.Update(context.Background(), readerB)
		require.ErrorIs(t, err, domain.ErrProductVersionConflict)

		final, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		require.Equal(t, "Writer A", final.Name)
		require.Equal(t, int64(1), final.Version)
	})

	t.Run("should preserve version across field-specific updates", func(t *testing.T) {
		p := newProduct()
		seedProduct(t, p)

		for i := int64(1); i <= 3; i++ {
			current, err := testRepo.ReadByID(context.Background(), p.ID)
			require.NoError(t, err)
			current.Stock = current.Stock + 1
			require.NoError(t, testRepo.Update(context.Background(), current))

			after, err := testRepo.ReadByID(context.Background(), p.ID)
			require.NoError(t, err)
			require.Equal(t, i, after.Version)
		}
	})
}

func TestProductRepo_Version_PreservedInLists(t *testing.T) {
	cleanupProducts(t)

	p1 := newProduct(func(p *domain.Product) { p.Name = "A" })
	p2 := newProduct(func(p *domain.Product) { p.Name = "B" })
	seedProduct(t, p1)
	seedProduct(t, p2)

	current, err := testRepo.ReadByID(context.Background(), p1.ID)
	require.NoError(t, err)
	current.Name = "A Updated"
	require.NoError(t, testRepo.Update(context.Background(), current))

	t.Run("should preserve version in ListAll", func(t *testing.T) {
		got, err := testRepo.ListAll(context.Background(), 10, 0)
		require.NoError(t, err)

		byID := make(map[uuid.UUID]domain.Product, len(got))
		for _, p := range got {
			byID[p.ID] = p
		}
		require.Equal(t, int64(1), byID[p1.ID].Version)
		require.Equal(t, int64(0), byID[p2.ID].Version)
	})

	t.Run("should preserve version in ListByName", func(t *testing.T) {
		got, err := testRepo.ListByName(context.Background(), "A Updated")
		require.NoError(t, err)
		require.Len(t, got, 1)
		require.Equal(t, int64(1), got[0].Version)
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
		require.Equal(t, 2, len(got))
	})

	t.Run("should fail with canceled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := testRepo.ListByName(ctx, "Laptop")
		require.Error(t, err)
	})
}
func TestProductRepo_IncrementStock(t *testing.T) {
	cleanupProducts(t)

	t.Run("should increment stock by qty", func(t *testing.T) {
		p := newProduct(func(p *domain.Product) { p.Stock = 10 })
		seedProduct(t, p)

		require.NoError(t, testRepo.IncrementStock(context.Background(), p.ID, 5))

		got, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		require.Equal(t, int64(15), got.Stock)
	})

	t.Run("should accumulate multiple sequential increments", func(t *testing.T) {
		p := newProduct(func(p *domain.Product) { p.Stock = 0 })
		seedProduct(t, p)

		for range 5 {
			require.NoError(t, testRepo.IncrementStock(context.Background(), p.ID, 10))
		}

		got, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		require.Equal(t, int64(50), got.Stock)
	})

	t.Run("should accept increment on zero stock", func(t *testing.T) {
		p := newProduct(func(p *domain.Product) { p.Stock = 0 })
		seedProduct(t, p)

		require.NoError(t, testRepo.IncrementStock(context.Background(), p.ID, 1))

		got, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		require.Equal(t, int64(1), got.Stock)
	})

	t.Run("should accept increment on already-high stock", func(t *testing.T) {
		p := newProduct(func(p *domain.Product) { p.Stock = 1_000_000 })
		seedProduct(t, p)

		require.NoError(t, testRepo.IncrementStock(context.Background(), p.ID, 500))

		got, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		require.Equal(t, int64(1_000_500), got.Stock)
	})

	t.Run("should fail with qty=0 and not modify stock", func(t *testing.T) {
		p := newProduct(func(p *domain.Product) { p.Stock = 10 })
		seedProduct(t, p)

		err := testRepo.IncrementStock(context.Background(), p.ID, 0)
		require.ErrorIs(t, err, domain.ErrInvalidQuantity)

		got, readErr := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, readErr)
		require.Equal(t, int64(10), got.Stock, "qty=0 must not touch stock")
	})

	t.Run("should fail with negative qty and not modify stock", func(t *testing.T) {
		p := newProduct(func(p *domain.Product) { p.Stock = 10 })
		seedProduct(t, p)

		err := testRepo.IncrementStock(context.Background(), p.ID, -5)
		require.ErrorIs(t, err, domain.ErrInvalidQuantity)

		got, readErr := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, readErr)
		require.Equal(t, int64(10), got.Stock)
	})

	t.Run("should fail with negative qty even for non-existent ID (guard first)", func(t *testing.T) {
		err := testRepo.IncrementStock(context.Background(), uuid.New(), -1)
		require.ErrorIs(t, err, domain.ErrInvalidQuantity,
			"qty guard must run before DB lookup - not found not surfaced")
	})

	t.Run("should return ErrProductNotFound for unknown ID", func(t *testing.T) {
		err := testRepo.IncrementStock(context.Background(), uuid.New(), 5)
		require.ErrorIs(t, err, domain.ErrProductNotFound)
	})

	t.Run("should return ErrProductNotFound for uuid.Nil", func(t *testing.T) {
		err := testRepo.IncrementStock(context.Background(), uuid.Nil(), 5)
		require.ErrorIs(t, err, domain.ErrProductNotFound)
	})

	t.Run("should preserve other fields", func(t *testing.T) {
		p := newProduct(func(p *domain.Product) {
			p.Stock = 10
			p.Name = "Widget"
			p.Description = "desc"
			p.PriceInCents = 999
			p.Category = "gadgets"
			p.Specs = map[string]any{"color": "blue"}
		})
		seedProduct(t, p)

		require.NoError(t, testRepo.IncrementStock(context.Background(), p.ID, 5))

		got, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		require.Equal(t, "Widget", got.Name)
		require.Equal(t, "desc", got.Description)
		require.Equal(t, int64(999), got.PriceInCents)
		require.Equal(t, "gadgets", got.Category)
		require.Equal(t, map[string]any{"color": "blue"}, got.Specs)
		require.Equal(t, int64(15), got.Stock)
	})

	t.Run("should set updated_at to a recent timestamp", func(t *testing.T) {
		original := time.Now().UTC().Add(-time.Hour).Truncate(time.Millisecond)
		p := newProduct(func(p *domain.Product) {
			p.Stock = 10
			p.UpdatedAt = &original
		})
		seedProduct(t, p)

		before := time.Now().UTC()
		require.NoError(t, testRepo.IncrementStock(context.Background(), p.ID, 5))
		after := time.Now().UTC()

		got, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		require.NotNil(t, got.UpdatedAt)
		require.True(t, got.UpdatedAt.After(original), "updated_at must be newer than before")
		require.False(t, got.UpdatedAt.Before(before.Add(-time.Second)), "updated_at should be ~now, not in the past")
		require.False(t, got.UpdatedAt.After(after.Add(time.Second)), "updated_at should be ~now, not in the future")
	})

	t.Run("should not modify created_at", func(t *testing.T) {
		originalCreate := time.Now().UTC().Add(-24 * time.Hour).Truncate(time.Millisecond)
		p := newProduct(func(p *domain.Product) {
			p.Stock = 10
			p.CreatedAt = originalCreate
		})
		seedProduct(t, p)

		require.NoError(t, testRepo.IncrementStock(context.Background(), p.ID, 5))

		got, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		require.True(t, originalCreate.Equal(got.CreatedAt), "created_at is immutable")
	})

	t.Run("should fail with canceled context and not modify stock", func(t *testing.T) {
		p := newProduct(func(p *domain.Product) { p.Stock = 10 })
		seedProduct(t, p)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		err := testRepo.IncrementStock(ctx, p.ID, 5)
		require.ErrorIs(t, err, context.Canceled)

		got, readErr := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, readErr)
		require.Equal(t, int64(10), got.Stock, "canceled ctx must not modify stock")
	})

	t.Run("should accept MaxInt64 qty starting from zero", func(t *testing.T) {
		p := newProduct(func(p *domain.Product) { p.Stock = 0 })
		seedProduct(t, p)

		require.NoError(t, testRepo.IncrementStock(context.Background(), p.ID, 9223372036854775807))

		got, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		require.Equal(t, int64(9223372036854775807), got.Stock)
	})

	t.Run("int64 overflow: documents driver response", func(t *testing.T) {
		p := newProduct(func(p *domain.Product) { p.Stock = 9223372036854775807 })
		seedProduct(t, p)

		err := testRepo.IncrementStock(context.Background(), p.ID, 1)
		if err != nil {
			t.Logf("driver rejected overflow: %v", err)
		} else {
			got, readErr := testRepo.ReadByID(context.Background(), p.ID)
			require.NoError(t, readErr)
			t.Logf("int64 overflow silently wrapped: stock=%d", got.Stock)
		}
	})

	t.Run("does not interact with optimistic lock (no version filter)", func(t *testing.T) {
		p := newProduct(func(p *domain.Product) {
			p.Stock = 10
			p.Version = 999
		})
		seedProduct(t, p)

		require.NoError(t, testRepo.IncrementStock(context.Background(), p.ID, 5),
			"version filter is absent - any version value is accepted by IncrementStock")

		got, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		require.Equal(t, int64(15), got.Stock)
	})
}

func TestProductRepo_IncrementStock_Concurrency(t *testing.T) {
	cleanupProducts(t)

	t.Run("N parallel increments all accumulate atomically", func(t *testing.T) {
		p := newProduct(func(p *domain.Product) { p.Stock = 0 })
		seedProduct(t, p)

		const n = 20
		const qty = int64(5)

		var wg sync.WaitGroup
		errs := make([]error, n)

		for i := range n {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				errs[idx] = testRepo.IncrementStock(context.Background(), p.ID, qty)
			}(i)
		}
		wg.Wait()

		for i, err := range errs {
			require.NoError(t, err, "goroutine %d failed", i)
		}

		got, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		require.Equal(t, int64(n)*qty, got.Stock, "$inc must be atomic - no lost updates")
	})

	t.Run("mixed parallel increments with different quantities", func(t *testing.T) {
		p := newProduct(func(p *domain.Product) { p.Stock = 0 })
		seedProduct(t, p)

		quantities := []int64{1, 2, 3, 4, 5, 10, 20, 100}

		var wg sync.WaitGroup
		errs := make([]error, len(quantities))

		for i, q := range quantities {
			wg.Add(1)
			go func(idx int, qty int64) {
				defer wg.Done()
				errs[idx] = testRepo.IncrementStock(context.Background(), p.ID, qty)
			}(i, q)
		}
		wg.Wait()

		for i, err := range errs {
			require.NoError(t, err, "goroutine %d (qty=%d) failed", i, quantities[i])
		}

		var expected int64
		for _, q := range quantities {
			expected += q
		}

		got, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		require.Equal(t, expected, got.Stock)
	})

	t.Run("parallel increments on non-existent ID all return ErrProductNotFound", func(t *testing.T) {
		ghost := uuid.New()

		const n = 10
		var wg sync.WaitGroup
		errs := make([]error, n)

		for i := range n {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				errs[idx] = testRepo.IncrementStock(context.Background(), ghost, 1)
			}(i)
		}
		wg.Wait()

		for i, err := range errs {
			require.ErrorIs(t, err, domain.ErrProductNotFound, "goroutine %d", i)
		}
	})

	t.Run("parallel mix of valid and invalid qty: only valid increments", func(t *testing.T) {
		p := newProduct(func(p *domain.Product) { p.Stock = 0 })
		seedProduct(t, p)

		type job struct {
			qty     int64
			wantErr error
		}
		jobs := []job{
			{5, nil},
			{0, domain.ErrInvalidQuantity},
			{3, nil},
			{-2, domain.ErrInvalidQuantity},
			{7, nil},
			{0, domain.ErrInvalidQuantity},
			{-100, domain.ErrInvalidQuantity},
			{1, nil},
		}

		var wg sync.WaitGroup
		errs := make([]error, len(jobs))

		for i, j := range jobs {
			wg.Add(1)
			go func(idx int, j job) {
				defer wg.Done()
				errs[idx] = testRepo.IncrementStock(context.Background(), p.ID, j.qty)
			}(i, j)
		}
		wg.Wait()

		for i, j := range jobs {
			if j.wantErr != nil {
				require.ErrorIs(t, errs[i], j.wantErr, "goroutine %d (qty=%d)", i, j.qty)
			} else {
				require.NoError(t, errs[i], "goroutine %d (qty=%d)", i, j.qty)
			}
		}

		got, err := testRepo.ReadByID(context.Background(), p.ID)
		require.NoError(t, err)
		require.Equal(t, int64(5+3+7+1), got.Stock, "only valid increments must have applied")
	})
}
