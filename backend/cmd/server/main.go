package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/brandsrx/supay/internal/app"
	appconfig "github.com/brandsrx/supay/internal/config"
	"github.com/joho/godotenv"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("Supay finalizó con error: %v", err)
	}
}

func run() (err error) {
	_ = godotenv.Load()
	app.SetupLogging()
	log.Println("Iniciando Supay API...")

	cfg := appconfig.Load()

	ctx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	shutdownCtx, cancelShutdown := app.NewShutdownContext(ctx, cfg.ShutdownTimeout())
	defer cancelShutdown()
	application, err := app.NewApp(cfg)
	if err != nil {
		return fmt.Errorf("inicializar aplicación: %w", err)
	}
	defer func() { err = errors.Join(err, application.Close()) }()

	// Web-only installs also maintain prerequisites. On-demand preparation
	// still works if the scheduler is disabled or the process was asleep.
	if cfg.RunMode.RunsAPI() || cfg.RunMode.RunsWorker() {
		stopMaintenance := app.StartMaintenanceScheduler(ctx, application.MaintenanceService(), cfg.Maintenance)
		defer stopMaintenance()
	}
	if cfg.RunMode.RunsWorker() {
		stopContingency := app.StartContingencyRecovery(ctx, application.ContingencyRecovery())
		defer stopContingency()
		stopReaper := app.StartStaleEmissionReaper(ctx, application.InvoiceRepo())
		defer stopReaper()

		queue := application.EmissionQueue()
		stopQueue, err := app.StartEmissionQueueWithShutdown(ctx, queue, cfg.Queue.Enabled, cfg.Queue.SoftStopTimeout, shutdownCtx)
		if err != nil {
			return fmt.Errorf("iniciar cola de emisión: %w", err)
		}
		stopQueueLogged := func() {
			if err := stopQueue(); err != nil {
				log.Printf("cola de emisión: apagado incompleto: %v", err)
			}
		}
		// HTTP and River drain concurrently within the same shutdown budget.
		go func() {
			<-ctx.Done()
			stopQueueLogged()
		}()
		defer stopQueueLogged()
	}

	if !cfg.RunMode.RunsWeb() {
		log.Printf("Proceso worker iniciado (RUN_MODE=%s)", cfg.RunMode)
		<-ctx.Done()
		return nil
	}

	log.Printf("Servidor escuchando en el puerto :%s (RUN_MODE=%s)", cfg.Port, cfg.RunMode)
	if err := app.RunServerWithShutdownContext(ctx, application.Server(), shutdownCtx); err != nil {
		return fmt.Errorf("iniciar servidor: %w", err)
	}
	return nil
}
