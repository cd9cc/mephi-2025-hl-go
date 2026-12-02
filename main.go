package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/gorilla/mux"

	"go-microservice/handlers"
	"go-microservice/metrics"
	"go-microservice/models"
	"go-microservice/services"
	"go-microservice/utils"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	rps, err := positiveIntEnv("RATE_LIMIT", "1000")
	if err != nil {
		logger.Error("configure rate limiter", "error", err)
		os.Exit(1)
	}
	burst, err := positiveIntEnv("RATE_BURST", "100")
	if err != nil {
		logger.Error("configure rate limiter", "error", err)
		os.Exit(1)
	}
	logger.Info("rate limiter configured", "rps", rps, "burst", burst)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	storage, err := storageFromEnv(ctx)
	if err != nil {
		logger.Error("initialize S3 storage", "error", err)
		os.Exit(1)
	}
	service := services.NewUserService()

	var writeOperation func(context.Context, models.UserOperation) error
	if storage != nil {
		writeOperation = storage.WriteUserOperation
	}
	auditLogger := utils.NewAuditLogger(writeOperation)
	handler := handlers.NewUserHandler(service, auditLogger)
	integration := handlers.NewIntegrationHandler(services.NewIntegrationService(service, storage), auditLogger)
	m := metrics.New()
	router := mux.NewRouter()
	router.HandleFunc("/api/users", handler.List).Methods(http.MethodGet)
	router.HandleFunc("/api/users", handler.Create).Methods(http.MethodPost)
	router.HandleFunc("/api/users/{id:[0-9]+}", handler.Get).Methods(http.MethodGet)
	router.HandleFunc("/api/users/{id:[0-9]+}", handler.Update).Methods(http.MethodPut)
	router.HandleFunc("/api/users/{id:[0-9]+}", handler.Delete).Methods(http.MethodDelete)
	router.HandleFunc("/api/users/{id:[0-9]+}/avatar", integration.UploadAvatar).Methods(http.MethodPost)
	router.Handle("/metrics", m.Handler()).Methods(http.MethodGet)
	rateLimit := utils.RateLimit(rps, burst, func(w http.ResponseWriter, _ *http.Request) {
		writeRateLimitError(w)
	})
	httpHandler := m.Middleware(rateLimit(router))

	server := &http.Server{Addr: env("HTTP_ADDR", ":8080"), Handler: httpHandler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	go func() {
		logger.Info("server started", "addr", server.Addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server stopped", "error", err)
			stop()
		}
	}()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("server shutdown", "error", err)
		return
	}
	auditLogger.Wait()
}

func storageFromEnv(ctx context.Context) (*services.S3Storage, error) {
	endpoint := os.Getenv("S3_ENDPOINT")
	if endpoint == "" {
		return nil, nil
	}
	secure, err := strconv.ParseBool(env("S3_SECURE", "false"))
	if err != nil {
		return nil, err
	}
	return services.NewS3Storage(ctx, endpoint, env("S3_ACCESS_KEY", "minioadmin"), env("S3_SECRET_KEY", "minioadmin"), env("S3_BUCKET", "users"), secure)
}

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func positiveIntEnv(name, fallback string) (int, error) {
	value, err := strconv.Atoi(env(name, fallback))
	if err != nil || value < 1 {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	return value, nil
}

func writeRateLimitError(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusTooManyRequests)
	_, _ = w.Write([]byte(`{"error":"rate limit exceeded"}` + "\n"))
}
