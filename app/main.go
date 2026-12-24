// Command demo is a tiny web shop that sends metrics, logs and traces to an
// OpenTelemetry Collector. One binary plays every part: shop, stock, payments
// and load.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

const addr = ":8080"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "demo:", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) != 2 {
		return errors.New("usage: demo shop|stock|payments|load|health")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch role := os.Args[1]; role {
	case "shop":
		s := &shop{
			stockURL:    env("STOCK_URL", "http://stock:8080"),
			paymentsURL: env("PAYMENTS_URL", "http://payments:8080"),
			client:      tracedClient(),
		}
		return serve(ctx, role, s.routes())
	case "stock":
		return serve(ctx, role, stockRoutes())
	case "payments":
		return serve(ctx, role, paymentsRoutes())
	case "load":
		return load(ctx, env("SHOP_URL", "http://shop:8080"))
	case "health":
		return health(ctx)
	default:
		return fmt.Errorf("unknown role %q", role)
	}
}

func serve(ctx context.Context, service string, handler http.Handler) error {
	shutdown, err := setupTelemetry(ctx, service)
	if err != nil {
		return err
	}
	server := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	failed := make(chan error, 1)
	go func() { failed <- server.ListenAndServe() }()
	slog.Info("listening", "addr", addr)

	select {
	case err = <-failed:
	case <-ctx.Done():
	}
	// The signal has already ended ctx, and the last telemetry still has to go out.
	last, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return errors.Join(err, server.Shutdown(last), shutdown(last))
}

// health is the health check of the containers, which have no shell or curl.
func health(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1"+addr+"/healthz", nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return errors.New(res.Status)
	}
	return nil
}

func healthz(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
