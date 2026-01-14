package main

import (
	"context"
	"net/http"
	"time"

	"gitea.xscloud.ru/xscloud/golib/pkg/application/logging"
	libio "gitea.xscloud.ru/xscloud/golib/pkg/common/io"
	"gitea.xscloud.ru/xscloud/golib/pkg/infrastructure/mysql"
	"gitea.xscloud.ru/xscloud/golib/pkg/infrastructure/outbox"
	"github.com/gorilla/mux"
	"github.com/urfave/cli/v2"
	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/client"
	"golang.org/x/sync/errgroup"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"orderservice/api/client/paymentinternal"
	"orderservice/api/client/productinternal"

	appservice "orderservice/pkg/order/application/service"
	"orderservice/pkg/order/infrastructure/integrationevent"
	inframysql "orderservice/pkg/order/infrastructure/mysql"
	"orderservice/pkg/order/infrastructure/temporal"
	"orderservice/pkg/order/infrastructure/temporal/activity"
	"orderservice/pkg/order/infrastructure/temporal/worker"
)

type workflowWorkerConfig struct {
	Service  Service  `envconfig:"service"`
	Database Database `envconfig:"database" required:"true"`
	Temporal Temporal `envconfig:"temporal" required:"true"`

	ProductServiceAddr string `envconfig:"product_service_addr" default:"productservice:8081"`
	PaymentServiceAddr string `envconfig:"payment_service_addr" default:"paymentservice:8081"`
}

func workflowWorker(logger logging.Logger) *cli.Command {
	return &cli.Command{
		Name:   "workflow-worker",
		Before: migrateImpl(logger),
		Action: func(c *cli.Context) error {
			logger.Info("1. Starting Workflow Worker Action...")

			cnf, err := parseEnvs[workflowWorkerConfig]()
			if err != nil {
				return err
			}
			logger.Info("2. Config loaded", "temporal_host", cnf.Temporal.Host, "product_addr", cnf.ProductServiceAddr)

			closer := libio.NewMultiCloser()
			defer func() { _ = closer.Close() }()

			databaseConnector, err := newDatabaseConnector(cnf.Database)
			if err != nil {
				return err
			}
			closer.AddCloser(databaseConnector)
			databaseConnectionPool := mysql.NewConnectionPool(databaseConnector.TransactionalClient())
			logger.Info("3. Database connected")

			var temporalClient client.Client
			for i := 0; i < 30; i++ {
				logger.Info("4. Connecting to Temporal...", "host", cnf.Temporal.Host, "attempt", i+1)

				temporalClient, err = temporal.NewClient(logger, cnf.Temporal.Host)
				if err != nil {
					logger.Warning(err, "Failed to create client, retrying...")
					time.Sleep(2 * time.Second)
					continue
				}

				_, err = temporalClient.WorkflowService().DescribeNamespace(context.Background(), &workflowservice.DescribeNamespaceRequest{Namespace: "default"})
				if err == nil {
					logger.Info("5. Temporal connected AND namespace 'default' is ready")
					break
				}

				logger.Warning(err, "Temporal connected, but namespace 'default' not ready yet. Retrying...")
				temporalClient.Close()
				time.Sleep(2 * time.Second)
			}

			if err != nil {
				logger.Error(err, "Could not connect to Temporal after multiple attempts")
				return err
			}

			closer.AddCloser(libio.CloserFunc(func() error {
				temporalClient.Close()
				return nil
			}))

			logger.Info("6. Connecting to Product Service...", "addr", cnf.ProductServiceAddr)
			productConn, err := grpc.NewClient(cnf.ProductServiceAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
			if err != nil {
				return err
			}
			closer.AddCloser(productConn)
			productClient := productinternal.NewProductInternalServiceClient(productConn)

			logger.Info("7. Connecting to Payment Service...", "addr", cnf.PaymentServiceAddr)
			paymentConn, err := grpc.NewClient(cnf.PaymentServiceAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
			if err != nil {
				return err
			}
			closer.AddCloser(paymentConn)
			paymentClient := paymentinternal.NewPaymentInternalServiceClient(paymentConn)
			logger.Info("8. gRPC clients created")

			libUoW := mysql.NewUnitOfWork(databaseConnectionPool, inframysql.NewRepositoryProvider)
			libLUow := mysql.NewLockableUnitOfWork(libUoW, mysql.NewLocker(databaseConnectionPool))
			uow := inframysql.NewUnitOfWork(libUoW)
			luow := inframysql.NewLockableUnitOfWork(libLUow)

			eventDispatcher := outbox.NewEventDispatcher(appID, integrationevent.TransportName, integrationevent.NewEventSerializer(), libUoW)
			orderService := appservice.NewOrderService(uow, luow, eventDispatcher, temporalClient)

			externalActivities := activity.NewOrderActivities(productClient, paymentClient)
			localActivities := activity.NewOrderServiceActivities(orderService)

			logger.Info("9. Starting Worker Loop...")

			errGroup := errgroup.Group{}
			errGroup.Go(func() error {
				logger.Info(">>> WORKER STARTED polling task queue <<<")
				w := worker.NewWorker(temporalClient, externalActivities, localActivities)
				return w.Run(worker.InterruptChannel())
			})

			errGroup.Go(func() error {
				router := mux.NewRouter()
				registerHealthcheck(router)
				registerMetrics(router)
				server := http.Server{
					Addr:              cnf.Service.HTTPAddress,
					Handler:           router,
					ReadHeaderTimeout: 5 * time.Second,
				}
				graceCallback(c.Context, logger, cnf.Service.GracePeriod, server.Shutdown)
				return server.ListenAndServe()
			})

			return errGroup.Wait()
		},
	}
}
