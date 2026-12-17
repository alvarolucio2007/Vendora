package service_test

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/alvarolucio2007/vendora/internal/mocks"
	"github.com/alvarolucio2007/vendora/internal/service"
)

func setupProductServiceTest(t *testing.T) (
	*service.ProductService,
	*mocks.MockProductRepository,
) {
	t.Helper()
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockProductRepository(ctrl)
	return service.NewProductService(repo), repo
}

func validCreateProductPayload() service.CreateProductPayload {
	return service.CreateProductPayload{
		Name:         "Widget",
		Description:  "A useful widget",
		PriceInCents: 1500,
		Category:     "gadgets",
		Stock:        10,
		Specs:        map[string]any{"color": "blue"},
	}
}

func existingProduct(version int64) domain.Product {
	return domain.Product{
		ID:           uuid.New(),
		Name:         "Original",
		Description:  "Original description",
		PriceInCents: 1000,
		Category:     "original",
		Stock:        5,
		Specs:        map[string]any{"a": 1},
		Version:      version,
	}
}

func TestProductService_CreateProduct(t *testing.T) {
	t.Run("should create product with valid payload", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		payload := validCreateProductPayload()

		var captured domain.Product
		repo.EXPECT().Create(gomock.Any(), gomock.AssignableToTypeOf(domain.Product{})).
			DoAndReturn(func(_ context.Context, p domain.Product) error {
				captured = p
				return nil
			})

		productID, err := svc.CreateProduct(t.Context(), payload)
		require.NoError(t, err)
		require.NotEqual(t, uuid.Nil(), productID)
		require.Equal(t, productID, captured.ID)
		require.Equal(t, "Widget", captured.Name)
		require.Equal(t, "A useful widget", captured.Description)
		require.Equal(t, int64(1500), captured.PriceInCents)
		require.Equal(t, "gadgets", captured.Category)
		require.Equal(t, int64(10), captured.Stock)
		require.Equal(t, map[string]any{"color": "blue"}, captured.Specs)
		require.Equal(t, int64(0), captured.Version)
		require.Nil(t, captured.UpdatedAt)
		require.WithinDuration(t, time.Now(), captured.CreatedAt, time.Second)
	})

	t.Run("should generate UUIDv7 ids", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		payload := validCreateProductPayload()

		var id1, id2 uuid.UUID
		repo.EXPECT().Create(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, p domain.Product) error {
				id1 = p.ID
				return nil
			})
		repo.EXPECT().Create(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, p domain.Product) error {
				id2 = p.ID
				return nil
			})

		_, err := svc.CreateProduct(t.Context(), payload)
		require.NoError(t, err)
		_, err = svc.CreateProduct(t.Context(), payload)
		require.NoError(t, err)

		require.Equal(t, byte('7'), id1.String()[14])
		require.Equal(t, byte('7'), id2.String()[14])
	})

	t.Run("should fail when name is empty", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		payload := validCreateProductPayload()
		payload.Name = ""

		repo.EXPECT().Create(gomock.Any(), gomock.Any()).Times(0)

		id, err := svc.CreateProduct(t.Context(), payload)
		require.ErrorIs(t, err, domain.ErrInvalidProduct)
		require.Equal(t, uuid.Nil(), id)
	})

	t.Run("should not accept whitespace-only name", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		payload := validCreateProductPayload()
		payload.Name = "   "

		repo.EXPECT().Create(gomock.Any(), gomock.Any()).Times(0)

		_, err := svc.CreateProduct(t.Context(), payload)
		require.ErrorIs(t, err, domain.ErrInvalidProduct)
	})

	t.Run("should fail when price is negative", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		payload := validCreateProductPayload()
		payload.PriceInCents = -1

		repo.EXPECT().Create(gomock.Any(), gomock.Any()).Times(0)

		_, err := svc.CreateProduct(t.Context(), payload)
		require.ErrorIs(t, err, domain.ErrInvalidProduct)
	})

	t.Run("should fail when stock is negative", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		payload := validCreateProductPayload()
		payload.Stock = -1

		repo.EXPECT().Create(gomock.Any(), gomock.Any()).Times(0)

		_, err := svc.CreateProduct(t.Context(), payload)
		require.ErrorIs(t, err, domain.ErrInvalidProduct)
	})

	t.Run("should accept zero price and zero stock", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		payload := validCreateProductPayload()
		payload.PriceInCents = 0
		payload.Stock = 0

		repo.EXPECT().Create(gomock.Any(), gomock.Any()).Return(nil)

		_, err := svc.CreateProduct(t.Context(), payload)
		require.NoError(t, err)
	})

	t.Run("should accept nil specs", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		payload := validCreateProductPayload()
		payload.Specs = nil

		repo.EXPECT().Create(gomock.Any(), gomock.AssignableToTypeOf(domain.Product{})).
			DoAndReturn(func(_ context.Context, p domain.Product) error {
				require.Nil(t, p.Specs)
				return nil
			})

		_, err := svc.CreateProduct(t.Context(), payload)
		require.NoError(t, err)
	})

	t.Run("should propagate repo error", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		payload := validCreateProductPayload()

		repo.EXPECT().Create(gomock.Any(), gomock.Any()).Return(errors.New("mongo down"))

		id, err := svc.CreateProduct(t.Context(), payload)
		require.ErrorContains(t, err, "mongo down")
		require.Equal(t, uuid.Nil(), id)
	})
}

func TestProductService_ReadByID(t *testing.T) {
	t.Run("should return product", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		expected := existingProduct(3)

		repo.EXPECT().ReadByID(gomock.Any(), expected.ID).Return(expected, nil)

		got, err := svc.ReadByID(t.Context(), expected.ID)
		require.NoError(t, err)
		require.Equal(t, expected, got)
	})

	t.Run("should propagate ErrProductNotFound", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		id := uuid.New()

		repo.EXPECT().ReadByID(gomock.Any(), id).Return(domain.Product{}, domain.ErrProductNotFound)

		_, err := svc.ReadByID(t.Context(), id)
		require.ErrorIs(t, err, domain.ErrProductNotFound)
	})

	t.Run("should propagate generic repo error", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		id := uuid.New()

		repo.EXPECT().ReadByID(gomock.Any(), id).Return(domain.Product{}, errors.New("db error"))

		_, err := svc.ReadByID(t.Context(), id)
		require.ErrorContains(t, err, "db error")
	})
}

func TestProductService_ListByName(t *testing.T) {
	t.Run("should return products", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		expected := []domain.Product{existingProduct(0)}

		repo.EXPECT().ListByName(gomock.Any(), "Widget").Return(expected, nil)

		got, err := svc.ListByName(t.Context(), "Widget")
		require.NoError(t, err)
		require.Equal(t, expected, got)
	})

	t.Run("should return empty slice when no products match", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)

		repo.EXPECT().ListByName(gomock.Any(), "Nonexistent").Return([]domain.Product{}, nil)

		got, err := svc.ListByName(t.Context(), "Nonexistent")
		require.NoError(t, err)
		require.NotNil(t, got)
		require.Empty(t, got)
	})

	t.Run("should fail on empty name", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)

		repo.EXPECT().ListByName(gomock.Any(), gomock.Any()).Times(0)

		_, err := svc.ListByName(t.Context(), "")
		require.ErrorIs(t, err, domain.ErrInvalidInput)
	})

	t.Run("should fail on whitespace-only name", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)

		repo.EXPECT().ListByName(gomock.Any(), gomock.Any()).Times(0)

		_, err := svc.ListByName(t.Context(), "   ")
		require.ErrorIs(t, err, domain.ErrInvalidInput)
	})

	t.Run("should propagate repo error", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)

		repo.EXPECT().ListByName(gomock.Any(), "Widget").Return(nil, errors.New("db error"))

		_, err := svc.ListByName(t.Context(), "Widget")
		require.ErrorContains(t, err, "db error")
	})
}

func TestProductService_ListAll(t *testing.T) {
	t.Run("should return products with limit and offset", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		expected := []domain.Product{existingProduct(0)}

		repo.EXPECT().ListAll(gomock.Any(), int64(10), int64(0)).Return(expected, nil)

		got, err := svc.ListAll(t.Context(), 10, 0)
		require.NoError(t, err)
		require.Equal(t, expected, got)
	})

	t.Run("should fail when limit is zero", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)

		repo.EXPECT().ListAll(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		_, err := svc.ListAll(t.Context(), 0, 0)
		require.ErrorIs(t, err, domain.ErrInvalidInput)
	})

	t.Run("should fail when limit is negative", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)

		repo.EXPECT().ListAll(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		_, err := svc.ListAll(t.Context(), -1, 0)
		require.ErrorIs(t, err, domain.ErrInvalidInput)
	})

	t.Run("should fail when offset is negative", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)

		repo.EXPECT().ListAll(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		_, err := svc.ListAll(t.Context(), 10, -1)
		require.ErrorIs(t, err, domain.ErrInvalidInput)
	})

	t.Run("should accept limit exactly 100", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)

		repo.EXPECT().ListAll(gomock.Any(), int64(100), int64(0)).Return([]domain.Product{}, nil)

		_, err := svc.ListAll(t.Context(), 100, 0)
		require.NoError(t, err)
	})

	t.Run("should cap limit at 100 when 101 is passed", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)

		repo.EXPECT().ListAll(gomock.Any(), int64(100), int64(0)).Return([]domain.Product{}, nil)

		_, err := svc.ListAll(t.Context(), 101, 0)
		require.NoError(t, err)
	})

	t.Run("should cap limit at 100 when larger is passed", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)

		repo.EXPECT().ListAll(gomock.Any(), int64(100), int64(0)).Return([]domain.Product{}, nil)

		_, err := svc.ListAll(t.Context(), 1000, 0)
		require.NoError(t, err)
	})

	t.Run("should pass offset through", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)

		repo.EXPECT().ListAll(gomock.Any(), int64(10), int64(50)).Return([]domain.Product{}, nil)

		_, err := svc.ListAll(t.Context(), 10, 50)
		require.NoError(t, err)
	})

	t.Run("should propagate repo error", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)

		repo.EXPECT().ListAll(gomock.Any(), int64(10), int64(0)).Return(nil, errors.New("db error"))

		_, err := svc.ListAll(t.Context(), 10, 0)
		require.ErrorContains(t, err, "db error")
	})
}

func TestProductService_Update(t *testing.T) {
	t.Run("should update all fields and increment version", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		existing := existingProduct(3)
		name := "Updated"
		desc := "Updated description"
		price := int64(2000)
		category := "updated"
		stock := int64(20)
		specs := map[string]any{"b": 2}

		repo.EXPECT().ReadByID(gomock.Any(), existing.ID).Return(existing, nil)
		repo.EXPECT().Update(gomock.Any(), gomock.AssignableToTypeOf(domain.Product{})).
			DoAndReturn(func(_ context.Context, p domain.Product) error {
				require.Equal(t, existing.ID, p.ID)
				require.Equal(t, "Updated", p.Name)
				require.Equal(t, "Updated description", p.Description)
				require.Equal(t, int64(2000), p.PriceInCents)
				require.Equal(t, "updated", p.Category)
				require.Equal(t, int64(20), p.Stock)
				require.Equal(t, map[string]any{"b": 2}, p.Specs)
				require.Equal(t, int64(3), p.Version)
				require.NotNil(t, p.UpdatedAt)
				return nil
			})

		got, err := svc.Update(t.Context(), service.UpdateProductPayload{
			ID:           existing.ID,
			Name:         &name,
			Description:  &desc,
			PriceInCents: &price,
			Category:     &category,
			Stock:        &stock,
			Specs:        &specs,
			Version:      3,
		})
		require.NoError(t, err)
		require.Equal(t, int64(4), got.Version)
		require.NotNil(t, got.UpdatedAt)
	})

	t.Run("should keep unchanged fields when payload omits them", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		existing := existingProduct(2)
		name := "Only Name"

		repo.EXPECT().ReadByID(gomock.Any(), existing.ID).Return(existing, nil)
		repo.EXPECT().Update(gomock.Any(), gomock.AssignableToTypeOf(domain.Product{})).
			DoAndReturn(func(_ context.Context, p domain.Product) error {
				require.Equal(t, "Only Name", p.Name)
				require.Equal(t, "Original description", p.Description)
				require.Equal(t, int64(1000), p.PriceInCents)
				require.Equal(t, "original", p.Category)
				require.Equal(t, int64(5), p.Stock)
				require.Equal(t, map[string]any{"a": 1}, p.Specs)
				return nil
			})

		got, err := svc.Update(t.Context(), service.UpdateProductPayload{
			ID:      existing.ID,
			Name:    &name,
			Version: 2,
		})
		require.NoError(t, err)
		require.Equal(t, int64(3), got.Version)
	})

	t.Run("should accept empty payload and still set UpdatedAt", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		existing := existingProduct(0)

		repo.EXPECT().ReadByID(gomock.Any(), existing.ID).Return(existing, nil)
		repo.EXPECT().Update(gomock.Any(), gomock.AssignableToTypeOf(domain.Product{})).
			DoAndReturn(func(_ context.Context, p domain.Product) error {
				require.NotNil(t, p.UpdatedAt)
				return nil
			})

		got, err := svc.Update(t.Context(), service.UpdateProductPayload{
			ID:      existing.ID,
			Version: 0,
		})
		require.NoError(t, err)
		require.NotNil(t, got.UpdatedAt)
	})

	t.Run("should set Specs to empty map when pointer to empty map is passed", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		existing := existingProduct(0)
		empty := map[string]any{}

		repo.EXPECT().ReadByID(gomock.Any(), existing.ID).Return(existing, nil)
		repo.EXPECT().Update(gomock.Any(), gomock.AssignableToTypeOf(domain.Product{})).
			DoAndReturn(func(_ context.Context, p domain.Product) error {
				require.Equal(t, map[string]any{}, p.Specs)
				require.NotNil(t, p.Specs)
				return nil
			})

		_, err := svc.Update(t.Context(), service.UpdateProductPayload{
			ID:      existing.ID,
			Specs:   &empty,
			Version: 0,
		})
		require.NoError(t, err)
	})

	t.Run("should use payload.Version as optimistic lock filter, not DB version", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		existing := existingProduct(7)
		name := "X"

		repo.EXPECT().ReadByID(gomock.Any(), existing.ID).Return(existing, nil)
		repo.EXPECT().Update(gomock.Any(), gomock.AssignableToTypeOf(domain.Product{})).
			DoAndReturn(func(_ context.Context, p domain.Product) error {
				require.Equal(t, int64(5), p.Version)
				return domain.ErrProductVersionConflict
			})

		_, err := svc.Update(t.Context(), service.UpdateProductPayload{
			ID:      existing.ID,
			Name:    &name,
			Version: 5,
		})
		require.ErrorIs(t, err, domain.ErrProductVersionConflict)
	})

	t.Run("should accept update on fresh product with version zero", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		existing := existingProduct(0)
		name := "First Update"

		repo.EXPECT().ReadByID(gomock.Any(), existing.ID).Return(existing, nil)
		repo.EXPECT().Update(gomock.Any(), gomock.AssignableToTypeOf(domain.Product{})).
			DoAndReturn(func(_ context.Context, p domain.Product) error {
				require.Equal(t, int64(0), p.Version)
				return nil
			})

		got, err := svc.Update(t.Context(), service.UpdateProductPayload{
			ID:      existing.ID,
			Name:    &name,
			Version: 0,
		})
		require.NoError(t, err)
		require.Equal(t, int64(1), got.Version)
	})

	t.Run("should fail when reading product returns ErrProductNotFound", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		id := uuid.New()

		repo.EXPECT().ReadByID(gomock.Any(), id).Return(domain.Product{}, domain.ErrProductNotFound)
		repo.EXPECT().Update(gomock.Any(), gomock.Any()).Times(0)

		_, err := svc.Update(t.Context(), service.UpdateProductPayload{ID: id, Version: 0})
		require.ErrorIs(t, err, domain.ErrProductNotFound)
	})

	t.Run("should propagate generic error from ReadByID", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		id := uuid.New()

		repo.EXPECT().ReadByID(gomock.Any(), id).Return(domain.Product{}, errors.New("mongo timeout"))
		repo.EXPECT().Update(gomock.Any(), gomock.Any()).Times(0)

		_, err := svc.Update(t.Context(), service.UpdateProductPayload{ID: id, Version: 0})
		require.ErrorContains(t, err, "mongo timeout")
	})

	t.Run("should fail validation on empty name", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		existing := existingProduct(0)
		empty := ""

		repo.EXPECT().ReadByID(gomock.Any(), existing.ID).Return(existing, nil)
		repo.EXPECT().Update(gomock.Any(), gomock.Any()).Times(0)

		_, err := svc.Update(t.Context(), service.UpdateProductPayload{
			ID:      existing.ID,
			Name:    &empty,
			Version: 0,
		})
		require.ErrorIs(t, err, domain.ErrInvalidProduct)
	})

	t.Run("should fail validation on negative price", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		existing := existingProduct(0)
		neg := int64(-100)

		repo.EXPECT().ReadByID(gomock.Any(), existing.ID).Return(existing, nil)
		repo.EXPECT().Update(gomock.Any(), gomock.Any()).Times(0)

		_, err := svc.Update(t.Context(), service.UpdateProductPayload{
			ID:           existing.ID,
			PriceInCents: &neg,
			Version:      0,
		})
		require.ErrorIs(t, err, domain.ErrInvalidProduct)
	})

	t.Run("should fail validation on negative stock", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		existing := existingProduct(0)
		neg := int64(-1)

		repo.EXPECT().ReadByID(gomock.Any(), existing.ID).Return(existing, nil)
		repo.EXPECT().Update(gomock.Any(), gomock.Any()).Times(0)

		_, err := svc.Update(t.Context(), service.UpdateProductPayload{
			ID:      existing.ID,
			Stock:   &neg,
			Version: 0,
		})
		require.ErrorIs(t, err, domain.ErrInvalidProduct)
	})

	t.Run("should return updated product with new version", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		existing := existingProduct(5)
		name := "Renamed"

		repo.EXPECT().ReadByID(gomock.Any(), existing.ID).Return(existing, nil)
		repo.EXPECT().Update(gomock.Any(), gomock.Any()).Return(nil)

		got, err := svc.Update(t.Context(), service.UpdateProductPayload{
			ID:      existing.ID,
			Name:    &name,
			Version: 5,
		})
		require.NoError(t, err)
		require.Equal(t, existing.ID, got.ID)
		require.Equal(t, "Renamed", got.Name)
		require.Equal(t, "Original description", got.Description)
		require.Equal(t, int64(6), got.Version)
		require.NotNil(t, got.UpdatedAt)
	})
}

func TestProductService_Delete(t *testing.T) {
	t.Run("should delete product", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		id := uuid.New()

		repo.EXPECT().Delete(gomock.Any(), id).Return(nil)

		err := svc.Delete(t.Context(), id)
		require.NoError(t, err)
	})

	t.Run("should propagate ErrProductNotFound", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		id := uuid.New()

		repo.EXPECT().Delete(gomock.Any(), id).Return(domain.ErrProductNotFound)

		err := svc.Delete(t.Context(), id)
		require.ErrorIs(t, err, domain.ErrProductNotFound)
	})

	t.Run("should propagate repo error", func(t *testing.T) {
		svc, repo := setupProductServiceTest(t)
		id := uuid.New()

		repo.EXPECT().Delete(gomock.Any(), id).Return(errors.New("db error"))

		err := svc.Delete(t.Context(), id)
		require.ErrorContains(t, err, "db error")
	})
}
