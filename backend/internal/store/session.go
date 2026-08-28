package store

import (
	"net/http"
	"time"

	"github.com/alexedwards/scs/redisstore"
	"github.com/alexedwards/scs/v2"
	"github.com/gomodule/redigo/redis"
)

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
