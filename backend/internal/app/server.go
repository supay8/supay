package app

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// RunServer inicia el servidor HTTP y maneja el graceful shutdown ante
// SIGINT/SIGTERM. Es la única responsabilidad que queda en main.go.
func RunServer(srv *http.Server) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return RunServerContext(ctx, srv)
}

// RunServerContext serves HTTP until the shared application context is
// cancelled. Using the same signal context as River keeps shutdown ordering
// deterministic in RUN_MODE=both.
func RunServerContext(ctx context.Context, srv *http.Server) error {
	shutdownCtx, cancel := NewShutdownContext(ctx, 30*time.Second)
	defer cancel()
	return RunServerWithShutdownContext(ctx, srv, shutdownCtx)
}

func RunServerWithShutdownContext(ctx context.Context, srv *http.Server, shutdownCtx context.Context) error {
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
		log.Println("Señal de apagado recibida, cerrando servidor...")
		if err := srv.Shutdown(shutdownCtx); err != nil {
			_ = srv.Close()
			log.Printf("Apagado forzado por timeout: %v", err)
			return err
		}
		log.Println("Servidor detenido")
		return nil
	}
}
