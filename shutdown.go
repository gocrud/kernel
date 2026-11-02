package kernel

// Shutdowner is the injectable handle a singleton uses to request a graceful
// shutdown of the running App, e.g. from an HTTP /shutdown handler. Build
// registers it as a Singleton for every App, so it can be declared as a
// constructor parameter like any other dependency.
type Shutdowner interface {
	// Shutdown asks App.Run / RunUntilSignal to stop the app. It does not block:
	// the run loop wakes up and performs the normal Stop sequence (bounded by
	// the shutdown timeout). Safe to call repeatedly and concurrently.
	Shutdown()
}

// appControl implements Shutdowner on top of App.
type appControl struct{ app *App }

func (c *appControl) Shutdown() {
	if c != nil && c.app != nil {
		c.app.requestShutdown()
	}
}

// Shutdown requests a graceful shutdown from outside a service: a running
// App.Run / RunUntilSignal wakes up and stops; a later call to Run returns
// right after starting. Idempotent and safe for concurrent use.
func (app *App) Shutdown() { app.requestShutdown() }

func (app *App) requestShutdown() {
	if app.shutdown == nil {
		return
	}
	app.shutdownOnce.Do(func() { close(app.shutdown) })
}

var _ Shutdowner = (*appControl)(nil)
