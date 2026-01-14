package worker

import (
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"orderservice/pkg/order/infrastructure/temporal"
	"orderservice/pkg/order/infrastructure/temporal/activity"
	"orderservice/pkg/order/infrastructure/temporal/workflow"
)

func InterruptChannel() <-chan interface{} {
	return worker.InterruptCh()
}

func NewWorker(
	temporalClient client.Client,
	externalActivities *activity.OrderActivities,
	localActivities *activity.OrderServiceActivities,
) worker.Worker {
	w := worker.New(temporalClient, temporal.TaskQueue, worker.Options{})

	w.RegisterActivity(externalActivities)
	w.RegisterActivity(localActivities)

	w.RegisterWorkflow(workflow.PurchaseOrderWorkflow)

	return w
}
