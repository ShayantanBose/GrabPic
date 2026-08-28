package config

import (
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	ServerPort         string
	LogLevel           string
	LogFile            string
	DBName             string
	DBPort             string
	DBHost             string
	DBUser             string
	DBPassword         string
	DBSSL              string
	DBConnectionString string
	RedisHost          string
	RedisPort          string
	FromEmail          string
	AuthBaseURL        string
	SessionCookie      string
	SessionSecure      bool
	ResendAPIKey       string
}

func getEnvDefault(key, fallback string) string {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	return v
}

func Load() (*Config, error) {
	_ = godotenv.Load(".env")
	cfg := &Config{
		ServerPort:         getEnvDefault("PORT", "8080"),
		LogLevel:           getEnvDefault("LOG_LEVEL", "info"),
		LogFile:            getEnvDefault("LOG_FILE", "app.log"),
		DBName:             os.Getenv("DB_NAME"),
		DBPort:             os.Getenv("DB_PORT"),
		DBHost:             os.Getenv("DB_HOST"),
		DBUser:             os.Getenv("DB_USER"),
		DBPassword:         os.Getenv("DB_PASSWORD"),
		DBSSL:              os.Getenv("DB_SSL"),
		DBConnectionString: os.Getenv("DB_CONN_STRING"),
		RedisHost:          os.Getenv("REDIS_HOST"),
		RedisPort:          os.Getenv("REDIS_PORT"),
		FromEmail:          os.Getenv("AUTH_MAIL_FROM"),
		AuthBaseURL:        getEnvDefault("AUTH_ROOT_URL", "http://localhost:3000"),
		SessionCookie:      getEnvDefault("AUTH_SESSION_NAME", "grabpic_session"),
		SessionSecure:      strings.EqualFold(getEnvDefault("AUTH_SESSION_SECURE", "false"), "true"),
		ResendAPIKey:       getEnvDefault("RESEND_API_KEY", os.Getenv("SMTP_PASSWORD")),
	}
	return cfg, nil
}
