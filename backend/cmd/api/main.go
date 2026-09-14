package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ShayantanBose/GrabPic/internal/config"
	"github.com/ShayantanBose/GrabPic/internal/handlers"
	"github.com/ShayantanBose/GrabPic/internal/mailer"
	"github.com/ShayantanBose/GrabPic/internal/models"
	"github.com/ShayantanBose/GrabPic/internal/observability"
	"github.com/ShayantanBose/GrabPic/internal/relay"
	"github.com/ShayantanBose/GrabPic/internal/server"
	"github.com/ShayantanBose/GrabPic/internal/store"
	"github.com/ShayantanBose/GrabPic/internal/worker"
	"github.com/aarondl/authboss/v3"
	"github.com/aarondl/authboss/v3/defaults"
	"github.com/hibiken/asynq"

	_ "github.com/aarondl/authboss/v3/auth"
	_ "github.com/aarondl/authboss/v3/logout"
)

func main() {
	// 1. Config
	cfg, err := config.Load()
	if err != nil {
		os.Stderr.WriteString("failed to load config: " + err.Error() + "\n")
		os.Exit(1)
	}

	// 2. Logger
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

	// 3. DB
	db, err := store.NewDB(cfg)
	if err != nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}

	// 4. Migrations (auto-migrate for simplicity; swap for golang-migrate/goose in production)
	if err := db.AutoMigrate(&models.User{}, &models.OutboxJob{}, &models.KnownDevice{}, &models.LoginEvent{}); err != nil {
		logger.Error("auto-migrate failed", "error", err)
		os.Exit(1)
	}

	// 5. Redis — two clients: go-redis for app-level caching/idempotency,
	// a redigo pool inside NewSessionManager for SCS specifically.
	redisClient, err := store.NewRedisClient(cfg.RedisHost, cfg.RedisPort)
	if err != nil {
		logger.Error("failed to connect to redis", "error", err)
		os.Exit(1)
	}

	redisAddr := cfg.RedisHost + ":" + cfg.RedisPort
	sessionManager := store.NewSessionManager(redisAddr, cfg.SessionCookie, cfg.SessionSecure)

	// 6. Mailer
	resendMailer := mailer.NewResendMailer(cfg.ResendAPIKey, cfg.FromEmail)

	// 7. Authboss
	userStorer := &store.CachedUserStorer{
		DB:         db,
		Cache:      redisClient,
		TTL:        15 * time.Minute,
		AppBaseURL: cfg.AuthBaseURL,
		Logger:     logger,
	}
	sessionStorer := &store.SCSSessionStorer{Manager: sessionManager, Logger: logger}

	ab := authboss.New()
	ab.Config.Core.ViewRenderer = defaults.JSONRenderer{}
	defaults.SetCore(&ab.Config, true, false) // readJSON=true, PID=email
	ab.Config.Storage.Server = userStorer
	ab.Config.Storage.SessionState = sessionStorer
	ab.Config.Paths.Mount = "/auth"
	ab.Config.Paths.RootURL = cfg.AuthBaseURL
	ab.Config.Modules.LogoutMethod = "POST"
	if err := ab.Init(); err != nil {
		logger.Error("authboss init failed", "error", err)
		os.Exit(1)
	}

	server.RegisterAuthEvents(ab, userStorer, logger)

	// 8. AsynQ worker + outbox relay
	asynqClient := asynq.NewClient(asynq.RedisClientOpt{Addr: redisAddr})
	defer asynqClient.Close()

	emailWorker := &worker.EmailWorker{Cache: redisClient, Mailer: resendMailer, Logger: logger}
	mux := worker.NewMux(emailWorker)
	asynqServer := asynq.NewServer(
		asynq.RedisClientOpt{Addr: redisAddr},
		asynq.Config{
			Concurrency:  10,
			Logger:       worker.NewAsynqLogger(logger),
			ErrorHandler: emailWorker.ErrorHandler(),
		},
	)

	relayCtx, cancelRelay := context.WithCancel(context.Background())
	outboxRelay := &relay.Relay{DB: db, Client: asynqClient, Logger: logger}

	// 9. HTTP server
	var googleOAuth *handlers.GoogleOAuthConfig
	if cfg.GoogleOAuthEnabled() {
		googleOAuth = &handlers.GoogleOAuthConfig{
			ClientID:     cfg.GoogleOAuthClientID,
			ClientSecret: cfg.GoogleOAuthClientSecret,
			// Must be registered verbatim in the Google Cloud Console.
			RedirectURL: cfg.AuthBaseURL + "/auth/oauth2/callback/google",
			SuccessURL:  cfg.OAuthSuccessURL,
			FailureURL:  cfg.OAuthFailureURL,
		}
	} else {
		logger.Info("google oauth disabled (set GOOGLE_OAUTH_CLIENT_ID and GOOGLE_OAUTH_CLIENT_SECRET to enable)")
	}
	h := handlers.New(logger, db, redisClient, userStorer, sessionManager, googleOAuth)
	router := server.NewRouter(ab, sessionManager, h, logger)
	httpServer := &http.Server{
		Addr:         ":" + cfg.ServerPort,
		Handler:      router,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// 10. Graceful shutdown (30s budget across HTTP, relay, and worker)
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		logger.Info("http server listening", "port", cfg.ServerPort)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("http server error", "error", err)
			quit <- syscall.SIGTERM
		}
	}()

	go outboxRelay.Run(relayCtx)

	workerErrCh := make(chan error, 1)
	go func() {
		workerErrCh <- asynqServer.Run(mux)
	}()

	<-quit
	logger.Info("shutdown signal received")

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelShutdown()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("http server shutdown error", "error", err)
	}

	cancelRelay() // stop the outbox polling loop

	asynqServer.Shutdown() // waits for in-flight tasks up to its own internal timeout

	select {
	case err := <-workerErrCh:
		if err != nil {
			logger.Error("asynq server exited with error", "error", err)
		}
	case <-shutdownCtx.Done():
		logger.Warn("shutdown budget exceeded waiting on worker")
	}

	logger.Info("shutdown complete")
}
