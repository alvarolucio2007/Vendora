package service

import (
	"context"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/domain"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
)

type OrderService struct{
	repo ports.OrderRepository
}

type CreateOrderPayload struct{
	UserID uuid.UUID
	Status string
	TotalCents int64
	Items []CreateOrderItemPayload
}
type CreateOrderItemPayload struct{
	ProductID uuid.UUID
	ProductName string
	SKU string
	Quantity int32
	UnitPriceCents int64
}
func (o *OrderService) CreateOrder(ctx context.Context,payload CreateOrderPayload)(uuid.UUID,error){
	orderStatus,err:=domain.ToStatus(payload.Status)
	if err!=nil{
		return uuid.Nil(),domain.ErrInvalidStatus
	}
	orderID:=uuid.NewV7()
	order:=domain.Order{
		ID:orderID,
		UserID: payload.UserID,
		Status:orderStatus,
		TotalCents: payload.TotalCents,
		CreatedAt: time.Now(),
	}
	orderItems:=make([]domain.OrderItem,0,len(payload.Items))
	for _,item:=range payload.Items{
		orderItem:=domain.OrderItem{
			ID: uuid.NewV7(),
			ProductID: item.ProductID,
			ProductName: item.ProductName,
			SKU: item.SKU,
			Quantity: item.Quantity,
			UnitPriceCents: item.UnitPriceCents,
		}
		orderItems = append(orderItems, orderItem)
	}
	order.Items=orderItems
	if err:=o.repo.CreateOrder(ctx,order);err!=nil{
		return uuid.Nil(),err
	}
	return orderID,nil
}
