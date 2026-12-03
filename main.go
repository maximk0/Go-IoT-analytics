package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	"simple-service/analytics"
	"simple-service/cache"
	"simple-service/config"
	"simple-service/handlers"
	"simple-service/metrics"
)

func main() {
	cfg := config.Load()

	store := cache.New(
		cfg.RedisAddr,
		cfg.RedisPassword,
		time.Duration(cfg.CacheTTL)*time.Second,
	)
	defer store.Close()

	engine := analytics.NewEngine(
		cfg.Workers,
		cfg.QueueSize,
	)

	handler := handlers.New(
		store,
		engine,
	)

	mux := http.NewServeMux()

	mux.HandleFunc(
		"POST /ingest",
		metrics.Instrument(
			"/ingest",
			handler.Ingest,
		),
	)

	mux.HandleFunc(
		"GET /analyze",
		metrics.Instrument(
			"/analyze",
			handler.Analyze,
		),
	)

	mux.HandleFunc(
		"GET /health",
		handler.Health,
	)

	mux.HandleFunc(
		"GET /ready",
		handler.Ready,
	)

	mux.Handle(
		"GET /metrics",
		promhttp.Handler(),
	)

	mux.HandleFunc(
		"GET /debug/pprof/",
		pprof.Index,
	)

	mux.HandleFunc(
		"GET /debug/pprof/cmdline",
		pprof.Cmdline,
	)

	mux.HandleFunc(
		"GET /debug/pprof/profile",
		pprof.Profile,
	)

	mux.HandleFunc(
		"GET /debug/pprof/symbol",
		pprof.Symbol,
	)

	mux.HandleFunc(
		"POST /debug/pprof/symbol",
		pprof.Symbol,
	)

	mux.HandleFunc(
		"GET /debug/pprof/trace",
		pprof.Trace,
	)

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	log.Printf(
		"Go IoT Analytics Service starting",
	)

	log.Printf(
		"HTTP port: %s",
		cfg.Port,
	)

	log.Printf(
		"Redis address: %s",
		cfg.RedisAddr,
	)

	log.Printf(
		"Workers: %d, queue size: %d",
		cfg.Workers,
		cfg.QueueSize,
	)

	log.Printf(
		"Window size: %d, threshold: %.1f",
		analytics.WindowSize,
		analytics.Threshold,
	)

	log.Printf(
		"Cache TTL: %d seconds",
		cfg.CacheTTL,
	)

	go func() {
		err := server.ListenAndServe()

		if err != nil &&
			!errors.Is(err, http.ErrServerClosed) {

			log.Printf(
				"HTTP server error: %v",
				err,
			)

			stop()
		}
	}()

	<-ctx.Done()

	log.Println("Shutting down service")

	shutdownCtx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown error: %v", err)
	}

	log.Println("Service stopped")
}
