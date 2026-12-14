// Command server is the HTTP API.
//
//	DATABASE_URL=postgres://postgres:postgres@localhost:5432/go_basic_api?sslmode=disable go run ./cmd/server
//
// On startup it pings Postgres, applies pending migrations, then listens.
// Ctrl+C stops the process after in-flight requests finish, then closes
// the connection pool.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/yogesh-tealvue/go-basic-api/internal/dbmigrate"
	"github.com/yogesh-tealvue/go-basic-api/internal/handlers"
	"github.com/yogesh-tealvue/go-basic-api/internal/middleware"
	"github.com/yogesh-tealvue/go-basic-api/internal/store"
)

func main() {
	// UTC matches the timestamps stored on each book.
	log.SetFlags(log.Ldate | log.Ltime | log.LUTC)
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		return fmt.Errorf("DATABASE_URL is required, for example postgres://postgres:postgres@localhost:5432/go_basic_api?sslmode=disable")
	}

	// Fail before Listen if Postgres is down or the URL is wrong.
	// Otherwise the process would look healthy and every /books call would 500.
	connectCtx, connectCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer connectCancel()
	pool, err := store.OpenPool(connectCtx, databaseURL)
	if err != nil {
		return err
	}
	// Close the pool only after HTTP shutdown returns, so a request that
	// is still writing its JSON can finish its query first.
	defer pool.Close()

	if err := dbmigrate.Up(databaseURL); err != nil {
		return fmt.Errorf("migrations: %w", err)
	}
	log.Printf("database ready")

	addr := listenAddr()
	srv := &http.Server{
		Addr:    addr,
		Handler: middleware.Logging(handlers.NewMux(store.NewPostgres(pool))),
		// Bounds for a client that connects and then stalls. ReadHeaderTimeout
		// closes a connection that never finishes sending its headers.
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// ListenAndServe blocks, so it runs on another goroutine. main waits
	// for either a startup failure or an interrupt.
	errCh := make(chan error, 1)
	go func() {
		log.Printf("listening on http://localhost%s", addr)
		errCh <- srv.ListenAndServe()
	}()

	// The first Ctrl+C (SIGINT) or a process manager's SIGTERM cancels ctx.
	// stop restores the default signal behavior, so a second Ctrl+C exits
	// immediately if shutdown is stuck.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("listen: %w", err)
		}
		return nil
	case <-ctx.Done():
		stop()
		log.Printf("shutting down")
	}

	// Shutdown stops new connections and waits for requests already in
	// progress. Close would drop those requests.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	log.Printf("stopped")
	return nil
}

// listenAddr reads PORT. Unset means 8080, the port the Postman collection uses.
// The value is a port number ("8080"). A leading colon (":8080") is accepted
// so a copied address still works. The colon we add means "every interface",
// which is what lets localhost reach the server.
func listenAddr() string {
	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}
	port = strings.TrimPrefix(port, ":")
	return ":" + port
}
