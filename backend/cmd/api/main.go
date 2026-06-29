package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ShayantanBose/GrabPic/internal/config"
	"github.com/ShayantanBose/GrabPic/internal/handlers"
	"github.com/ShayantanBose/GrabPic/internal/observability"
	"github.com/ShayantanBose/GrabPic/internal/server"
	"github.com/ShayantanBose/GrabPic/internal/store"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		os.Stderr.WriteString("failed to load config: " + err.Error() + "\n")
		os.Exit(1)
	}

	logger, logCleanup, err := observability.NewLogger(cfg)
	if err != nil {
		os.Stderr.WriteString("failed to init logger: " + err.Error() + "\n")
		os.Exit(1)
	}
	defer func() {
		if err := logCleanup(); err != nil {
			os.Stderr.WriteString("logger cleanup failed: " + err.Error() + "\n")
		}
	}()

	db, err := store.NewDB(cfg)
	if err != nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}

	redisClient, err := store.NewRedisClient(cfg.RedisHost, cfg.RedisPort)
	if err != nil {
		logger.Error("failed to connect to redis", "error", err)
		os.Exit(1)
	}

	h := handlers.New(logger, db, redisClient)
	srv := server.New(cfg, h, logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		if err := srv.Start(); err != nil {
			logger.Error("server error", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	stop()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown error", "error", err)
		os.Exit(1)
	}
}
