package main

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"morfoschools/backend/internal/app"
	"morfoschools/backend/internal/platform/devseed"
	"morfoschools/backend/internal/platform/migrate"
	"morfoschools/backend/migrations"
)

func main() {
	loggerLevel := slog.LevelInfo
	if strings.EqualFold(envOr("LOG_LEVEL", "info"), "debug") {
		loggerLevel = slog.LevelDebug
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: loggerLevel}))

	cfg := app.Config{
		Port:               envOr("PORT", "8080"),
		AppEnv:             envOr("APP_ENV", "development"),
		DBUrl:              envOr("DATABASE_URL", ""),
		Valkey:             envOr("VALKEY_URL", ""),
		NatsUrl:            envOr("NATS_URL", ""),
		R2Endpoint:         envOr("R2_ENDPOINT", ""),
		R2AccessKey:        envOr("R2_ACCESS_KEY_ID", ""),
		R2SecretKey:        envOr("R2_SECRET_ACCESS_KEY", ""),
		R2Bucket:           envOr("R2_BUCKET", ""),
		R2PublicURL:        envOr("R2_PUBLIC_URL", ""),
		CORSAllowedOrigins: envOr("CORS_ALLOWED_ORIGINS", ""),
		TrustedProxyCIDRs:  envOr("TRUSTED_PROXY_CIDRS", ""),
	}

	// Connect to database
	var db *sql.DB
	if cfg.DBUrl != "" {
		var err error
		db, err = sql.Open("pgx", cfg.DBUrl)
		if err != nil {
			logger.Error("failed to open database", "error", err)
			os.Exit(1)
		}
		defer db.Close()

		db.SetMaxOpenConns(25)
		db.SetMaxIdleConns(5)
		db.SetConnMaxLifetime(5 * time.Minute)

		// Verify connection
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := db.PingContext(ctx); err != nil {
			cancel()
			logger.Error("failed to ping database", "error", err)
			os.Exit(1)
		}

		// Run migrations
		if err := migrate.Run(ctx, db, logger, migrations.FS); err != nil {
			cancel()
			logger.Error("failed to run migrations", "error", err)
			os.Exit(1)
		}
		logger.Info("database connected, migrations complete")

		// Dev seed
		if envOr("SEED_DEV_DATA", "false") == "true" {
			if err := devseed.Run(ctx, db, logger); err != nil {
				cancel()
				logger.Error("failed to seed dev data", "error", err)
				os.Exit(1)
			}
		}
		cancel()
	}

	application, err := app.New(cfg, logger, db)
	if err != nil {
		logger.Error("failed to initialize app", "error", err)
		os.Exit(1)
	}
	defer application.Close()

	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      application.Handler(),
		ReadTimeout:  envDurationSeconds("HTTP_READ_TIMEOUT_SECONDS", 15*time.Second),
		WriteTimeout: envDurationSeconds("HTTP_WRITE_TIMEOUT_SECONDS", 10*time.Minute),
		IdleTimeout:  envDurationSeconds("HTTP_IDLE_TIMEOUT_SECONDS", 60*time.Second),
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Info("server starting", "port", cfg.Port, "env", cfg.AppEnv)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down gracefully")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown error", "error", err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envDurationSeconds(key string, fallback time.Duration) time.Duration {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	seconds, err := strconv.Atoi(value)
	if err != nil || seconds <= 0 {
		return fallback
	}
	return time.Duration(seconds) * time.Second
}
