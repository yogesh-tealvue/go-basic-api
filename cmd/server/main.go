// Command server is the HTTP API.
//
//	go run ./cmd/server
//
// Books stay in memory. Ctrl+C stops the process after in-flight requests finish.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/yogesh-tealvue/go-basic-api/internal/handlers"
	"github.com/yogesh-tealvue/go-basic-api/internal/middleware"
	"github.com/yogesh-tealvue/go-basic-api/internal/store"
)

func main() {
	// UTC matches the timestamps stored on each book.
	log.SetFlags(log.Ldate | log.Ltime | log.LUTC)

	addr := listenAddr()
	srv := &http.Server{
		Addr:    addr,
		Handler: middleware.Logging(handlers.NewMux(store.New())),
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
			log.Fatalf("listen: %v", err)
		}
		return
	case <-ctx.Done():
		stop()
		log.Printf("shutting down")
	}

	// Shutdown stops new connections and waits for requests already in
	// progress. Close would drop those requests.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("shutdown: %v", err)
	}
	log.Printf("stopped")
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
