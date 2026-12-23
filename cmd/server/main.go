// Command server runs the payments webhook service.
//
// Config via environment (12-factor, same idea as Yii2 params from env):
//
//	PORT            listen port        (default 8080)
//	WEBHOOK_SECRET  HMAC secret        (default "dev-secret-change-me")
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

	"github.com/kxrthiikk/go-payments-webhooks/internal/httpapi"
	"github.com/kxrthiikk/go-payments-webhooks/internal/retry"
	"github.com/kxrthiikk/go-payments-webhooks/internal/store"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	port := envOr("PORT", "8080")
	secret := envOr("WEBHOOK_SECRET", "dev-secret-change-me")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Simulated downstream delivery: fails the first attempt for every
	// job so you can watch backoff retries in the logs. Replace with a
	// real HTTP POST to the merchant callback URL (roadmap step).
	seen := map[string]bool{}
	deliver := func(_ context.Context, job retry.Job) error {
		if !seen[job.PaymentID] {
			seen[job.PaymentID] = true
			return fmt.Errorf("simulated downstream 503")
		}
		return nil
	}
	queue := retry.New(deliver, 5, time.Second, log)
	go queue.Run(ctx)

	srv := &httpapi.Server{
		Store:         store.NewMemoryStore(),
		Queue:         queue,
		WebhookSecret: secret,
		Log:           log,
	}

	httpServer := &http.Server{
		Addr:         ":" + port,
		Handler:      srv.Routes(),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
	}()

	log.Info("server starting", "port", port)
	if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("server failed", "error", err)
		os.Exit(1)
	}
	log.Info("server stopped")
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
