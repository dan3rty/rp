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

	appservice "userservice/pkg/user/application/service"
	"userservice/pkg/user/infrastructure/integrationevent"
	inframysql "userservice/pkg/user/infrastructure/mysql"
	"userservice/pkg/user/infrastructure/temporal"
	"userservice/pkg/user/infrastructure/temporal/worker"
)

type workflowWorkerConfig struct {
	Service  Service  `envconfig:"service"`
	Database Database `envconfig:"database" required:"true"`
	Temporal Temporal `envconfig:"temporal" required:"true"`
}

func workflowWorker(logger logging.Logger) *cli.Command {
	return &cli.Command{
		Name:   "workflow-worker",
		Before: migrateImpl(logger),
		Action: func(c *cli.Context) error {
			cnf, err := parseEnvs[workflowWorkerConfig]()
			if err != nil {
				return err
			}

			closer := libio.NewMultiCloser()
			defer func() {
				_ = closer.Close()
			}()

			databaseConnector, err := newDatabaseConnector(cnf.Database)
			if err != nil {
				return err
			}
			closer.AddCloser(databaseConnector)
			databaseConnectionPool := mysql.NewConnectionPool(databaseConnector.TransactionalClient())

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
				return err
			}
			closer.AddCloser(libio.CloserFunc(func() error {
				temporalClient.Close()
				return nil
			}))

			libUoW := mysql.NewUnitOfWork(databaseConnectionPool, inframysql.NewRepositoryProvider)
			libLUow := mysql.NewLockableUnitOfWork(libUoW, mysql.NewLocker(databaseConnectionPool))
			uow := inframysql.NewUnitOfWork(libUoW)
			luow := inframysql.NewLockableUnitOfWork(libLUow)

			eventDispatcher := outbox.NewEventDispatcher(appID, integrationevent.TransportName, integrationevent.NewEventSerializer(), libUoW)
			userService := appservice.NewUserService(uow, luow, eventDispatcher)

			errGroup := errgroup.Group{}
			errGroup.Go(func() error {
				w := worker.NewWorker(temporalClient, userService)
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
