package activity

import (
	"context"

	"github.com/google/uuid"

	"orderservice/pkg/order/application/service"
)

func NewOrderServiceActivities(orderService service.OrderService) *OrderServiceActivities {
	return &OrderServiceActivities{
		orderService: orderService,
	}
}

type OrderServiceActivities struct {
	orderService service.OrderService
}

func (a *OrderServiceActivities) MarkOrderAsPaid(_ context.Context, orderIDStr string) error {
	id, err := uuid.Parse(orderIDStr)
	if err != nil {
		return err
	}
	return a.orderService.MarkAsPaid(id)
}

func (a *OrderServiceActivities) CancelOrder(_ context.Context, orderIDStr, reason string) error {
	id, err := uuid.Parse(orderIDStr)
	if err != nil {
		return err
	}
	return a.orderService.CancelOrder(id, reason)
}
