package activity

import (
	"context"
	"time"

	"orderservice/api/client/paymentinternal"
	"orderservice/api/client/productinternal"
)

type OrderActivities struct {
	productClient productinternal.ProductInternalServiceClient
	paymentClient paymentinternal.PaymentInternalServiceClient
}

func NewOrderActivities(
	productClient productinternal.ProductInternalServiceClient,
	paymentClient paymentinternal.PaymentInternalServiceClient,
) *OrderActivities {
	return &OrderActivities{
		productClient: productClient,
		paymentClient: paymentClient,
	}
}

func (a *OrderActivities) ReserveStock(ctx context.Context, productID string, quantity int32) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, err := a.productClient.ReserveStock(ctx, &productinternal.ReserveStockRequest{
		ProductID: productID,
		Quantity:  quantity,
	})
	return err
}

func (a *OrderActivities) ReleaseStock(ctx context.Context, productID string, quantity int32) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, err := a.productClient.ReleaseStock(ctx, &productinternal.ReleaseStockRequest{
		ProductID: productID,
		Quantity:  quantity,
	})
	return err
}

func (a *OrderActivities) ProcessPayment(ctx context.Context, userID string, amount int64) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	resp, err := a.paymentClient.ProcessPayment(ctx, &paymentinternal.ProcessPaymentRequest{
		UserID: userID,
		Amount: amount,
	})
	if err != nil {
		return false, err
	}
	return resp.Success, nil
}
