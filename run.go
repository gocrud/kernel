package kernel

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// defaultShutdownTimeout is how long Run/RunUntilSignal wait for App.Stop
// to complete after the run context is canceled. A second interrupt signal
// while stopping bypasses this grace period and terminates the process (the
// default signal behavior after signal.NotifyContext deregisters).
const defaultShutdownTimeout = 15 * time.Second

// Run starts every Starter singleton, blocks until ctx is canceled or a
// singleton calls Shutdowner.Shutdown, then stops the app within
// defaultShutdownTimeout. It is the orchestration layer over Start and Stop:
// Start failures are returned after rolling the started services back and
// releasing everything Build allocated, and Stop failures are returned as an
// errors.Join aggregate. The app cannot be reused after Run returns.
func (app *App) Run(ctx context.Context) error {
	if err := app.Start(context.Background()); err != nil {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), defaultShutdownTimeout)
		defer cancel()
		return errors.Join(err, app.Stop(shutdownCtx))
	}

	select {
	case <-ctx.Done():
	case <-app.shutdown:
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), defaultShutdownTimeout)
	defer cancel()
	return app.Stop(shutdownCtx)
}

// RunUntilSignal is Run driven by OS signals: it waits for the given signals
// (default os.Interrupt and syscall.SIGTERM) or a Shutdowner.Shutdown request
// and then shuts the app down gracefully. A second signal during shutdown
// forces immediate termination.
func (app *App) RunUntilSignal(signals ...os.Signal) error {
	if len(signals) == 0 {
		signals = []os.Signal{os.Interrupt, syscall.SIGTERM}
	}
	ctx, stop := signal.NotifyContext(context.Background(), signals...)
	defer stop()
	return app.Run(ctx)
}
