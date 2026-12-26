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
	"github.com/ShayantanBose/GrabPic/internal/observability"
	"github.com/ShayantanBose/GrabPic/internal/relay"
	"github.com/ShayantanBose/GrabPic/internal/server"
	"github.com/ShayantanBose/GrabPic/internal/store"
	"github.com/ShayantanBose/GrabPic/internal/tasks"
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

	// 4. Migrations are managed via golang-migrate (make migrate-up).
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
	redisOpt := asynq.RedisClientOpt{Addr: redisAddr}
	asynqClient := asynq.NewClient(redisOpt)
	defer asynqClient.Close()

	var photoHandler *handlers.PhotoHandler
	if cfg.R2Enabled() {
		r2Client, err := store.NewR2Client(cfg)
		if err != nil {
			logger.Error("failed to init r2 client", "error", err)
			os.Exit(1)
		}
		photoHandler = handlers.NewPhotoHandler(db, r2Client, cfg.R2BucketName, asynqClient, logger)
	} else {
		logger.Info("r2 disabled (set R2_ACCOUNT_ID, R2_ACCESS_KEY_ID, R2_SECRET_ACCESS_KEY and R2_BUCKET_NAME to enable photo uploads)")
	}

	emailWorker := &worker.EmailWorker{Cache: redisClient, Mailer: resendMailer, Logger: logger}
	mux := worker.NewMux(emailWorker)
	mux.HandleFunc(tasks.TypePhotoSweep, tasks.HandlePhotoSweepTask(db, logger))
	asynqServer := asynq.NewServer(
		redisOpt,
		asynq.Config{
			Concurrency:  10,
			Logger:       worker.NewAsynqLogger(logger),
			ErrorHandler: emailWorker.ErrorHandler(),
		},
	)

	scheduler := asynq.NewScheduler(redisOpt, &asynq.SchedulerOpts{Logger: worker.NewAsynqLogger(logger)})
	sweepTask, err := tasks.NewPhotoSweepTask()
	if err != nil {
		logger.Error("build sweep task", "error", err)
		os.Exit(1)
	}
	if _, err := scheduler.Register("@every 30m", sweepTask); err != nil {
		logger.Error("register sweep task", "error", err)
		os.Exit(1)
	}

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
	router := server.NewRouter(ab, sessionManager, h, photoHandler, db, logger)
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

	if err := scheduler.Start(); err != nil {
		logger.Error("failed to start scheduler", "error", err)
		os.Exit(1)
	}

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
	scheduler.Shutdown()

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
