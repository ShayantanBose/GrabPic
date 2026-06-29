package handlers

import (
	"log/slog"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type Handler struct {
	logger *slog.Logger
	db     *gorm.DB
	redis  *redis.Client
}

func New(logger *slog.Logger, db *gorm.DB, redisClient *redis.Client) *Handler {
	return &Handler{
		logger: logger,
		db:     db,
		redis:  redisClient,
	}
}
