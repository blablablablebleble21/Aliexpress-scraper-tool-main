package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/example/aliexpress-wishlist/api/internal/jobs"
	"github.com/example/aliexpress-wishlist/api/internal/orchestrator"
	"github.com/example/aliexpress-wishlist/api/internal/planner"
	"github.com/example/aliexpress-wishlist/api/internal/search"
	"github.com/example/aliexpress-wishlist/api/internal/server"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		response, err := (&http.Client{Timeout: 3 * time.Second}).Get("http://127.0.0.1:8081/healthz")
		if err != nil || response.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		_ = response.Body.Close()
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	plannerClient := planner.NewHTTPClient(env("PLANNER_URL", "http://planner:8001"), durationEnv("PLANNER_TIMEOUT_SECONDS", 40*time.Second))
	website := search.NewWebsiteProvider(env("ALIEXPRESS_BASE_URL", "https://www.aliexpress.com"), durationEnv("REQUEST_TIMEOUT_SECONDS", 20*time.Second))
	provider := chooseProvider(website)
	manager := jobs.NewManager(100, 30*time.Minute)
	workflow := orchestrator.New(manager, plannerClient, provider, 4)
	go manager.StartCleanup(ctx)

	httpServer := &http.Server{
		Addr: ":8081", Handler: server.New(ctx, manager, workflow, plannerClient, provider).Handler(),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 0, IdleTimeout: 60 * time.Second,
	}
	go func() {
		slog.Info("API listening", "address", httpServer.Addr, "provider", provider.Name())
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("API stopped", "error", err)
			stop()
		}
	}()
	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdown)
}

func chooseProvider(website search.Provider) search.Provider {
	mode := strings.ToLower(env("ALIEXPRESS_PROVIDER", "auto"))
	key, secret := os.Getenv("ALIEXPRESS_APP_KEY"), os.Getenv("ALIEXPRESS_APP_SECRET")
	if mode == "website" || key == "" || secret == "" {
		return website
	}
	affiliate := search.NewAffiliateProvider(
		env("ALIEXPRESS_AFFILIATE_ENDPOINT", "https://eco.taobao.com/router/rest"), key, secret,
		os.Getenv("ALIEXPRESS_TRACKING_ID"), env("TARGET_CURRENCY", "USD"), env("SHIP_TO_COUNTRY", "US"), 20*time.Second,
	)
	if mode == "affiliate" {
		return affiliate
	}
	return search.NewHybrid(affiliate, website)
}

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
func durationEnv(key string, fallback time.Duration) time.Duration {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value + "s")
	if err != nil {
		return fallback
	}
	return parsed
}
