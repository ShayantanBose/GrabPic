package server

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/ShayantanBose/GrabPic/internal/handlers"
	"github.com/ShayantanBose/GrabPic/internal/store"
	"github.com/aarondl/authboss/v3"
	"github.com/alexedwards/scs/v2"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func NewRouter(ab *authboss.Authboss, sessionManager *scs.SessionManager, h *handlers.Handler, logger *slog.Logger) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.ClientIPFromHeader("X-Real-IP"))
	r.Use(recoverer(logger))
	r.Use(middleware.Compress(5))

	r.Use(sessionManager.LoadAndSave)
	r.Use(store.WithSessionContext)
	r.Use(ab.LoadClientStateMiddleware)

	r.Get("/health", h.Health)
	r.Get("/ready", h.Ready)

	r.Post("/register", h.Register)
	r.Get("/verify", h.Verify)

	r.Get("/auth/oauth2/google", h.GoogleOAuthStart)
	r.Get("/auth/oauth2/callback/google", h.GoogleOAuthCallback)

	r.Mount("/auth", http.StripPrefix("/auth", ab.Config.Core.Router))

	return r
}

func recoverer(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rv := recover(); rv != nil {
					logger.Error("panic recovered", "path", r.URL.Path, "error", fmt.Sprintf("%v", rv), "stack", string(debug.Stack()))
					http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
