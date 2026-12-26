package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	ServerPort              string
	LogLevel                string
	LogFile                 string
	DBName                  string
	DBPort                  string
	DBHost                  string
	DBUser                  string
	DBPassword              string
	DBSSL                   string
	DBConnectionString      string
	RedisHost               string
	RedisPort               string
	FromEmail               string
	AuthBaseURL             string
	SessionCookie           string
	SessionSecure           bool
	ResendAPIKey            string
	GoogleOAuthClientID     string
	GoogleOAuthClientSecret string
	OAuthSuccessURL         string
	OAuthFailureURL         string
	R2AccountID             string
	R2AccessKeyID           string
	R2SecretAccessKey       string
	R2BucketName            string
	R2Endpoint              string
}

// GoogleOAuthEnabled reports whether both Google OAuth credentials are set.
func (c *Config) GoogleOAuthEnabled() bool {
	return c.GoogleOAuthClientID != "" && c.GoogleOAuthClientSecret != ""
}

// R2Enabled reports whether all required Cloudflare R2 settings are set.
func (c *Config) R2Enabled() bool {
	return c.R2AccountID != "" && c.R2AccessKeyID != "" && c.R2SecretAccessKey != "" && c.R2BucketName != ""
}

func (c *Config) R2EndpointURL() string {
	if c.R2Endpoint != "" {
		return c.R2Endpoint
	}
	return fmt.Sprintf("https://%s.r2.cloudflarestorage.com", c.R2AccountID)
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
		ServerPort:              getEnvDefault("PORT", "8080"),
		LogLevel:                getEnvDefault("LOG_LEVEL", "info"),
		LogFile:                 getEnvDefault("LOG_FILE", "app.log"),
		DBName:                  os.Getenv("DB_NAME"),
		DBPort:                  os.Getenv("DB_PORT"),
		DBHost:                  os.Getenv("DB_HOST"),
		DBUser:                  os.Getenv("DB_USER"),
		DBPassword:              os.Getenv("DB_PASSWORD"),
		DBSSL:                   os.Getenv("DB_SSL"),
		DBConnectionString:      os.Getenv("DB_CONN_STRING"),
		RedisHost:               os.Getenv("REDIS_HOST"),
		RedisPort:               os.Getenv("REDIS_PORT"),
		FromEmail:               os.Getenv("AUTH_MAIL_FROM"),
		AuthBaseURL:             getEnvDefault("AUTH_ROOT_URL", "http://localhost:3000"),
		SessionCookie:           getEnvDefault("AUTH_SESSION_NAME", "grabpic_session"),
		SessionSecure:           strings.EqualFold(getEnvDefault("AUTH_SESSION_SECURE", "false"), "true"),
		ResendAPIKey:            os.Getenv("RESEND_API_KEY"),
		GoogleOAuthClientID:     os.Getenv("GOOGLE_OAUTH_CLIENT_ID"),
		GoogleOAuthClientSecret: os.Getenv("GOOGLE_OAUTH_CLIENT_SECRET"),
		OAuthSuccessURL:         getEnvDefault("GOOGLE_OAUTH_SUCCESS_URL", getEnvDefault("AUTH_ROOT_URL", "http://localhost:3000")),
		OAuthFailureURL:         getEnvDefault("GOOGLE_OAUTH_FAILURE_URL", getEnvDefault("AUTH_ROOT_URL", "http://localhost:3000")),
		R2AccountID:             os.Getenv("R2_ACCOUNT_ID"),
		R2AccessKeyID:           os.Getenv("R2_ACCESS_KEY_ID"),
		R2SecretAccessKey:       os.Getenv("R2_SECRET_ACCESS_KEY"),
		R2BucketName:            os.Getenv("R2_BUCKET_NAME"),
		R2Endpoint:              os.Getenv("R2_ENDPOINT"),
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func (c *Config) validate() error {
	var missing []string

	if c.DBConnectionString == "" {
		for _, v := range []struct {
			name, val string
		}{
			{"DB_HOST", c.DBHost},
			{"DB_PORT", c.DBPort},
			{"DB_USER", c.DBUser},
			{"DB_PASSWORD", c.DBPassword},
			{"DB_NAME", c.DBName},
		} {
			if v.val == "" {
				missing = append(missing, v.name)
			}
		}
	}

	for _, v := range []struct {
		name, val string
	}{
		{"REDIS_HOST", c.RedisHost},
		{"REDIS_PORT", c.RedisPort},
		{"RESEND_API_KEY", c.ResendAPIKey},
		{"AUTH_MAIL_FROM", c.FromEmail},
	} {
		if v.val == "" {
			missing = append(missing, v.name)
		}
	}

	// Google OAuth credentials must be provided as a pair; providing only one
	// is a configuration error. Absent both, OAuth routes are simply disabled.
	if (c.GoogleOAuthClientID == "") != (c.GoogleOAuthClientSecret == "") {
		missing = append(missing, "GOOGLE_OAUTH_CLIENT_ID and GOOGLE_OAUTH_CLIENT_SECRET must be set together")
	}

	r2Set := 0
	for _, v := range []string{c.R2AccountID, c.R2AccessKeyID, c.R2SecretAccessKey, c.R2BucketName} {
		if v != "" {
			r2Set++
		}
	}
	if r2Set > 0 && r2Set < 4 {
		missing = append(missing, "R2_ACCOUNT_ID, R2_ACCESS_KEY_ID, R2_SECRET_ACCESS_KEY and R2_BUCKET_NAME must be set together")
	}

	if len(missing) > 0 {
		return fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}
	return nil
}
