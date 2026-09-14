package handlers

import (
	"log/slog"

	"github.com/ShayantanBose/GrabPic/internal/store"
	"github.com/alexedwards/scs/v2"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type Handler struct {
	logger     *slog.Logger
	db         *gorm.DB
	redis      *redis.Client
	userStorer *store.CachedUserStorer
	session    *scs.SessionManager
	google     *GoogleOAuthConfig // nil when Google OAuth is not configured
}

func New(logger *slog.Logger, db *gorm.DB, redisClient *redis.Client, userStorer *store.CachedUserStorer, session *scs.SessionManager, google *GoogleOAuthConfig) *Handler {
	return &Handler{
		logger:     logger,
		db:         db,
		redis:      redisClient,
		userStorer: userStorer,
		session:    session,
		google:     google,
	}
}
