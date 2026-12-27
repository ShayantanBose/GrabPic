package handlers

import (
	"context"
	"log/slog"

	"github.com/ShayantanBose/GrabPic/internal/models"
	"github.com/alexedwards/scs/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type UserStorer interface {
	CreateUser(ctx context.Context, u *models.User) error
	VerifyUser(ctx context.Context, selector, verifier string) error
	CreateOAuthUser(ctx context.Context, u *models.User) (bool, error)
	RecordLoginAndNotifyIfNewDevice(ctx context.Context, userID uuid.UUID, email, fingerprint, ip string) error
}

type Handler struct {
	logger     *slog.Logger
	db         *gorm.DB
	redis      *redis.Client
	userStorer UserStorer
	session    *scs.SessionManager
	google     *GoogleOAuthConfig // nil when Google OAuth is not configured
}

func New(logger *slog.Logger, db *gorm.DB, redisClient *redis.Client, userStorer UserStorer, session *scs.SessionManager, google *GoogleOAuthConfig) *Handler {
	return &Handler{
		logger:     logger,
		db:         db,
		redis:      redisClient,
		userStorer: userStorer,
		session:    session,
		google:     google,
	}
}
