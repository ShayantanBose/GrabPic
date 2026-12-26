package store

import (
	"context"
	"net/http"
	"time"

	"github.com/alexedwards/scs/redisstore"
	"github.com/alexedwards/scs/v2"
	"github.com/gomodule/redigo/redis"
	"github.com/google/uuid"
)

type contextKey string

const userIDContextKey contextKey = "userID"

func NewSessionManager(redisAddr, cookieName string, secure bool) *scs.SessionManager {
	pool := &redis.Pool{
		MaxIdle:   10,
		MaxActive: 50,
		Wait:      true,
		Dial: func() (redis.Conn, error) {
			return redis.Dial("tcp", redisAddr)
		},
	}

	sm := scs.New()
	sm.Store = redisstore.New(pool)
	sm.Lifetime = 24 * time.Hour
	sm.Cookie.Name = cookieName
	sm.Cookie.HttpOnly = true
	sm.Cookie.Secure = secure
	sm.Cookie.SameSite = http.SameSiteLaxMode

	return sm
}

func WithUserID(ctx context.Context, userID uuid.UUID) context.Context {
	return context.WithValue(ctx, userIDContextKey, userID)
}

func UserIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(userIDContextKey).(uuid.UUID)
	return id, ok
}
