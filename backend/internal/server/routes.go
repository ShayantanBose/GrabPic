package server

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/ShayantanBose/GrabPic/internal/handlers"
	"github.com/ShayantanBose/GrabPic/internal/middleware"
	"github.com/ShayantanBose/GrabPic/internal/models"
	"github.com/ShayantanBose/GrabPic/internal/store"
	"github.com/aarondl/authboss/v3"
	"github.com/alexedwards/scs/v2"
	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"gorm.io/gorm"
)

func NewRouter(ab *authboss.Authboss, sessionManager *scs.SessionManager, h *handlers.Handler, photoHandler *handlers.PhotoHandler, db *gorm.DB, logger *slog.Logger) http.Handler {
	r := chi.NewRouter()

	r.Use(chimiddleware.RequestID)
	r.Use(chimiddleware.ClientIPFromHeader("X-Real-IP"))
	r.Use(recoverer(logger))
	r.Use(chimiddleware.Compress(5))

	r.Use(sessionManager.LoadAndSave)
	r.Use(middleware.WithSessionContext)
	r.Use(ab.LoadClientStateMiddleware)
	r.Use(injectUserID(ab))

	r.Get("/health", h.Health)
	r.Get("/ready", h.Ready)

	r.Post("/register", h.Register)
	r.Get("/verify", h.Verify)

	r.Get("/auth/oauth2/google", h.GoogleOAuthStart)
	r.Get("/auth/oauth2/callback/google", h.GoogleOAuthCallback)

	r.Mount("/auth", http.StripPrefix("/auth", ab.Config.Core.Router))

	if photoHandler != nil {
		r.Route("/events/{eventID}/photos", func(r chi.Router) {
			r.Use(middleware.RequireEventMembership(db))
			r.Post("/upload", photoHandler.RequestUpload)
		})
		r.Post("/photos/{photoID}/confirm", photoHandler.ConfirmUpload)
	}

	return r
}

func injectUserID(ab *authboss.Authboss) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if u, err := ab.CurrentUser(r); err == nil {
				if user, ok := u.(*models.User); ok {
					r = r.WithContext(store.WithUserID(r.Context(), user.ID))
				}
			}
			next.ServeHTTP(w, r)
		})
	}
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
