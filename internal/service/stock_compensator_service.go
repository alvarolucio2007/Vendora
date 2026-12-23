package service

import (
	"context"
	"errors"
	"log"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/domain"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
)

// StockCompensatorService restores reserved product stock for failed or
// cancelled orders using idempotent release markers in
// [ports.StockReleaseRepository].
type StockCompensatorService struct {
	orderRepo   ports.OrderRepository
	productRepo ports.ProductRepository
	releaseRepo ports.StockReleaseRepository
}

// NewStockCompensatorService creates a [StockCompensatorService] wired to the
// required repository ports.
func NewStockCompensatorService(order ports.OrderRepository, product ports.ProductRepository, release ports.StockReleaseRepository) *StockCompensatorService {
	return &StockCompensatorService{orderRepo: order, productRepo: product, releaseRepo: release}
}

// Compensate restores stock for each item in the order identified by orderID.
//
// Paid orders are treated as a no-op and return nil. Orders in
// [domain.StatusProcessing] or [domain.StatusPending] return
// [domain.ErrOrderAlreadyProcessing]; unrecognized statuses return
// [domain.ErrInvalidStatus].
//
// BUG(compensator): If [ports.ProductRepository.IncrementStock] fails after
// [ports.StockReleaseRepository.InsertIfAbsent] inserts a marker, a retry
// skips the item and leaves stock unrestored. Partial failures across
// multi-item orders also abort immediately and return the first error.
func (s *StockCompensatorService) Compensate(ctx context.Context, orderID uuid.UUID, reason string) error {
	order, err := s.orderRepo.GetOrderByID(ctx, orderID)
	if err != nil {
		return err
	}

	switch order.Status {
	case domain.StatusFailed, domain.StatusCancelled:
	case domain.StatusPaid:
		log.Printf("order %v counted as paid", order.ID.String())
		return nil
	case domain.StatusProcessing, domain.StatusPending:
		return domain.ErrOrderAlreadyProcessing
	default:
		return domain.ErrInvalidStatus
	}

	now := time.Now().UTC()
	for _, item := range order.Items {
		inserted, err := s.releaseRepo.InsertIfAbsent(ctx, orderID, item.ProductID, now)
		if err != nil {
			return err
		}
		if !inserted {
			continue
		}
		if err := s.productRepo.IncrementStock(ctx, item.ProductID, int64(item.Quantity)); err != nil {
			// FIXME: if there are multiple products inside an order and IncrementStock fails inside one of them, stock is not compensated properly
			// IDK how to do this lol
			if errors.Is(err, domain.ErrProductNotFound) {
				return errors.Join(err, domain.ErrNotFound)
			}
			return err
		}
	}
	return nil
}
