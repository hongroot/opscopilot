package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hongroot/opscopilot/internal/app"
	"github.com/hongroot/opscopilot/internal/auth"
	"github.com/hongroot/opscopilot/internal/persistence"
	k8sconnector "github.com/hongroot/opscopilot/internal/connectors/kubernetes"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
)

func main() {
	logger := log.New(os.Stdout, "opscopilot ", log.LstdFlags|log.LUTC|log.Lmsgprefix)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	temporalAddress := env("TEMPORAL_ADDRESS", "127.0.0.1:7233")
	taskQueue := env("TEMPORAL_TASK_QUEUE", "opscopilot-tasks")
	databaseURL := env("DATABASE_URL", "postgres://opscopilot:opscopilot_dev@127.0.0.1:5432/opscopilot?sslmode=disable")

	tc, err := client.Dial(client.Options{HostPort: temporalAddress})
	if err != nil { logger.Fatalf("connect to Temporal at %s: %v", temporalAddress, err) }
	defer tc.Close()

	dbCtx, cancelDB := context.WithTimeout(ctx, 10*time.Second)
	defer cancelDB()
	repository, err := persistence.OpenPostgres(dbCtx, databaseURL)
	if err != nil { logger.Fatalf("connect to PostgreSQL: %v", err) }
	defer repository.Close()

	activities := &app.TaskActivities{Repository:repository}
	if len(os.Args) > 1 && os.Args[1] == "worker" {
		w := worker.New(tc, taskQueue, worker.Options{})
		w.RegisterWorkflow(app.TaskWorkflow)
		w.RegisterActivity(activities)
		logger.Printf("starting Temporal worker; task_queue=%s", taskQueue)
		if err := w.Run(worker.InterruptCh()); err != nil { logger.Fatalf("Temporal worker stopped: %v", err) }
		return
	}

	authMiddleware, err := auth.NewMiddleware(ctx, os.Getenv("AUTH_MODE"), os.Getenv("OIDC_ISSUER"), os.Getenv("OIDC_AUDIENCE"))
	if err != nil { logger.Fatalf("initialize authentication: %v", err) }
	kubernetesConnector := k8sconnector.NewConnector(os.Getenv("K8S_CREDENTIALS_DIR"))
	handler := authMiddleware(app.NewHTTPHandler(tc, taskQueue, logger, repository, kubernetesConnector))
	server := &http.Server{Addr:env("HTTP_ADDR",":8080"), Handler:handler, ReadHeaderTimeout:5*time.Second}
	go func() {
		logger.Printf("HTTP API listening on %s", server.Addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err,http.ErrServerClosed) { logger.Fatalf("HTTP server failed: %v",err) }
	}()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(),10*time.Second); defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil { logger.Printf("HTTP shutdown error: %v",err) }
}

func env(key, fallback string) string { if value:=os.Getenv(key); value!="" { return value }; return fallback }
