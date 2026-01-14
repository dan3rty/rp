package workflow

import (
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

type PurchaseOrderParams struct {
	OrderID string
	UserID  string
	Items   []OrderItemParams
	Total   int64
}

type OrderItemParams struct {
	ProductID string
	Quantity  int32
}

func PurchaseOrderWorkflow(ctx workflow.Context, params PurchaseOrderParams) error {
	options := workflow.ActivityOptions{
		StartToCloseTimeout: time.Minute,
		RetryPolicy: &temporal.RetryPolicy{
			MaximumAttempts: 3,
		},
	}
	ctx = workflow.WithActivityOptions(ctx, options)
	logger := workflow.GetLogger(ctx)

	reservedProducts := make([]OrderItemParams, 0)

	for _, item := range params.Items {
		err := workflow.ExecuteActivity(ctx, "ReserveStock", item.ProductID, item.Quantity).Get(ctx, nil)
		if err != nil {
			logger.Error("Failed to reserve stock", "product", item.ProductID, "error", err)
			compensateStock(ctx, reservedProducts)
			_ = workflow.ExecuteActivity(ctx, "CancelOrder", params.OrderID, "Failed to reserve stock").Get(ctx, nil)
			return err
		}
		reservedProducts = append(reservedProducts, item)
	}

	var paymentSuccess bool
	err := workflow.ExecuteActivity(ctx, "ProcessPayment", params.UserID, params.Total).Get(ctx, &paymentSuccess)
	if err != nil || !paymentSuccess {
		logger.Error("Payment failed", "order", params.OrderID)
		compensateStock(ctx, reservedProducts)
		_ = workflow.ExecuteActivity(ctx, "CancelOrder", params.OrderID, "Payment failed").Get(ctx, nil)
		return err
	}

	err = workflow.ExecuteActivity(ctx, "MarkOrderAsPaid", params.OrderID).Get(ctx, nil)
	if err != nil {
		return err
	}

	return nil
}

func compensateStock(ctx workflow.Context, items []OrderItemParams) {
	disconnectedCtx, _ := workflow.NewDisconnectedContext(ctx)
	for _, item := range items {
		_ = workflow.ExecuteActivity(disconnectedCtx, "ReleaseStock", item.ProductID, item.Quantity).Get(disconnectedCtx, nil)
	}
}
