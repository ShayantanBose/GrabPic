package server

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/ShayantanBose/GrabPic/internal/config"
	"github.com/ShayantanBose/GrabPic/internal/handlers"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

type Server struct {
	httpServer *http.Server
	router     chi.Router
	handlers   *handlers.Handler
	config     *config.Config
	logger     *slog.Logger
}

func New(cfg *config.Config, h *handlers.Handler, logger *slog.Logger) *Server {
	r := chi.NewRouter()
	s := &Server{
		router:   r,
		config:   cfg,
		handlers: h,
		logger:   logger,
	}
	s.mountRoutes(r)
	s.httpServer = &http.Server{
		Addr:         fmt.Sprintf(":%s", cfg.ServerPort),
		Handler:      r,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
	return s
}

func (s *Server) mountMiddleware(r chi.Router) {
	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Compress(5))
}

func (s *Server) Start() error {
	s.logger.Info("server starting", "addr", s.httpServer.Addr)
	if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("server error: %w", err)
	}
	return nil
}

func (s *Server) Shutdown(ctx context.Context) error {
	s.logger.Info("server shutting down")
	return s.httpServer.Shutdown(ctx)
}
