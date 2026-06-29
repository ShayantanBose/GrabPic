package server

import "github.com/go-chi/chi/v5"

func (s *Server) mountRoutes(r chi.Router) {
	// Public Routes
	r.Group(func(r chi.Router) {
		r.Get("/health", s.handlers.Health)
		r.Get("/ready", s.handlers.Ready)
	})
}
