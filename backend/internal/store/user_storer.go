package store

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/ShayantanBose/GrabPic/internal/models"
	"github.com/aarondl/authboss/v3"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

var (
	ErrUserExists     = errors.New("user already exists")
	ErrEmailExists    = errors.New("email already registered")
	ErrUsernameExists = errors.New("username already taken")
	ErrInvalidToken   = errors.New("invalid or expired verification link")
)

const confirmTokenTTL = 24 * time.Hour

func userCacheKey(email string) string {
	return "user:email:" + email
}

type CachedUserStorer struct {
	DB         *gorm.DB
	Cache      *redis.Client
	TTL        time.Duration
	AppBaseURL string
	Logger     *slog.Logger
}

func (s *CachedUserStorer) Load(ctx context.Context, key string) (authboss.User, error) {
	if provider, uid, err := authboss.ParseOAuth2PID(key); err == nil {
		return s.loadOAuthUser(ctx, provider, uid)
	}

	cached, err := s.Cache.Get(ctx, userCacheKey(key)).Result()
	if err == nil {
		var u models.User
		if jsonErr := json.Unmarshal([]byte(cached), &u); jsonErr == nil {
			return &u, nil
		}
	} else {
		s.Logger.Debug("cache get failed, falling back to db", "key", userCacheKey(key), "error", err)
	}

	var u models.User
	dbErr := s.DB.WithContext(ctx).Where("email = ?", key).First(&u).Error
	if errors.Is(dbErr, gorm.ErrRecordNotFound) {
		return nil, authboss.ErrUserNotFound
	}
	if dbErr != nil {
		return nil, dbErr
	}
	if data, marshalErr := json.Marshal(u); marshalErr == nil {
		if err := s.Cache.Set(ctx, userCacheKey(key), data, s.TTL).Err(); err != nil {
			s.Logger.Debug("failed to set user cache", "key", userCacheKey(key), "error", err)
		}
	}
	return &u, nil
}

func (s *CachedUserStorer) New(ctx context.Context) authboss.User {
	return &models.User{}
}

func oauthUserCacheKey(provider, uid string) string {
	return "user:oauth:" + provider + ":" + uid
}

func (s *CachedUserStorer) loadOAuthUser(ctx context.Context, provider, uid string) (*models.User, error) {
	key := oauthUserCacheKey(provider, uid)
	cached, err := s.Cache.Get(ctx, key).Result()
	if err == nil {
		var u models.User
		if jsonErr := json.Unmarshal([]byte(cached), &u); jsonErr == nil {
			return &u, nil
		}
	} else {
		s.Logger.Debug("cache get failed, falling back to db", "key", key, "error", err)
	}

	var u models.User
	dbErr := s.DB.WithContext(ctx).
		Where("oauth_provider = ? AND oauth_uid = ?", provider, uid).
		First(&u).Error
	if errors.Is(dbErr, gorm.ErrRecordNotFound) {
		return nil, authboss.ErrUserNotFound
	}
	if dbErr != nil {
		return nil, dbErr
	}
	if data, marshalErr := json.Marshal(u); marshalErr == nil {
		if err := s.Cache.Set(ctx, key, data, s.TTL).Err(); err != nil {
			s.Logger.Debug("failed to set user cache", "key", key, "error", err)
		}
	}
	return &u, nil
}

func (s *CachedUserStorer) Create(ctx context.Context, user authboss.User) error {
	u := user.(*models.User)
	return s.CreateUser(ctx, u)
}

func (s *CachedUserStorer) Save(ctx context.Context, user authboss.User) error {
	u := user.(*models.User)

	err := s.DB.WithContext(ctx).
		Model(&models.User{}).
		Where("email = ?", u.Email).
		Updates(map[string]interface{}{
			"password": u.Password,
			"verified": u.Verified,
		}).Error
	if err != nil {
		return err
	}

	key := userCacheKey(u.Email)
	if err := s.Cache.Del(ctx, key).Err(); err != nil {
		s.Logger.Warn("failed to delete user cache", "key", key, "error", err)
	}

	go func() {
		time.Sleep(1 * time.Second)
		if err := s.Cache.Del(context.Background(), key).Err(); err != nil {
			s.Logger.Warn("failed to delete user cache", "key", key, "error", err)
		}
	}()
	return nil
}

func (s *CachedUserStorer) CreateUser(ctx context.Context, u *models.User) error {
	exists, err := s.Cache.Exists(ctx, userCacheKey(u.Email)).Result()
	if err != nil {
		s.Logger.Debug("cache exists check failed, falling back to db", "key", userCacheKey(u.Email), "error", err)
	} else if exists > 0 {
		return ErrEmailExists
	}

	var existing models.User
	dbErr := s.DB.WithContext(ctx).
		Where("email = ? OR username = ?", u.Email, u.Username).
		First(&existing).Error

	if dbErr == nil {
		if existing.Email == u.Email {
			if data, marshalErr := json.Marshal(existing); marshalErr == nil {
				s.Cache.Set(ctx, userCacheKey(u.Email), data, s.TTL)
			}
			return ErrEmailExists
		}
		return ErrUsernameExists
	}
	if !errors.Is(dbErr, gorm.ErrRecordNotFound) {
		return dbErr
	}
	selector, verifier, verifierHash, err := generateConfirmToken()
	if err != nil {
		return err
	}
	u.ConfirmSelector = selector
	u.ConfirmVerifier = verifierHash
	expiry := time.Now().Add(confirmTokenTTL)
	u.ConfirmTokenExpiry = &expiry

	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(u).Error; err != nil {
			return err
		}
		confirmURL := s.AppBaseURL + "/verify?selector=" + selector + "&verifier=" + verifier

		payload, err := json.Marshal(map[string]interface{}{
			"email":       u.Email,
			"username":    u.Username,
			"confirm_url": confirmURL,
		})
		if err != nil {
			return err
		}
		confirmJob := models.OutboxJob{
			IdempotencyKey: uuid.NewString(),
			JobType:        "send_confirm_email",
			Payload:        datatypes.JSON(payload),
			Status:         "pending",
		}
		return tx.Create(&confirmJob).Error
	})
	if err != nil {
		return err
	}
	if data, marshalErr := json.Marshal(u); marshalErr == nil {
		if err := s.Cache.Set(ctx, userCacheKey(u.Email), data, s.TTL).Err(); err != nil {
			s.Logger.Debug("failed to set user cache", "key", userCacheKey(u.Email), "error", err)
		}
	}
	return nil
}

func generateConfirmToken() (selector, verifier, verifierHash string, err error) {
	selectorBytes := make([]byte, 16)
	if _, err = rand.Read(selectorBytes); err != nil {
		return
	}

	verifierBytes := make([]byte, 18)
	if _, err = rand.Read(verifierBytes); err != nil {
		return
	}

	selector = base64.URLEncoding.EncodeToString(selectorBytes)
	verifier = base64.URLEncoding.EncodeToString(verifierBytes)

	hash, hashErr := bcrypt.GenerateFromPassword([]byte(verifier), bcrypt.DefaultCost)
	if hashErr != nil {
		err = hashErr
		return
	}
	verifierHash = string(hash)
	return
}

func (s *CachedUserStorer) VerifyUser(ctx context.Context, selector, verifier string) error {
	var u models.User
	err := s.DB.WithContext(ctx).Where("confirm_selector = ?", selector).First(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrInvalidToken
	}
	if err != nil {
		return err
	}
	if u.ConfirmTokenExpiry == nil || time.Now().After(*u.ConfirmTokenExpiry) {
		return ErrInvalidToken
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.ConfirmVerifier), []byte(verifier)); err != nil {
		return ErrInvalidToken
	}

	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.User{}).Where("id = ?", u.ID).Updates(map[string]interface{}{
			"verified":             true,
			"confirm_selector":     "",
			"confirm_verifier":     "",
			"confirm_token_expiry": nil,
		}).Error; err != nil {
			return err
		}

		payload, err := json.Marshal(map[string]interface{}{
			"user_id":  u.ID,
			"username": u.Username,
			"email":    u.Email,
		})
		if err != nil {
			return err
		}

		welcomeJob := models.OutboxJob{
			IdempotencyKey: uuid.NewString(),
			JobType:        "send_welcome_email",
			Payload:        datatypes.JSON(payload),
			Status:         "pending",
		}
		return tx.Create(&welcomeJob).Error
	})
	if err != nil {
		return err
	}

	key := userCacheKey(u.Email)
	if err := s.Cache.Del(ctx, key).Err(); err != nil {
		s.Logger.Warn("failed to delete user cache", "key", key, "error", err)
	}
	go func() {
		time.Sleep(1 * time.Second)
		if err := s.Cache.Del(context.Background(), key).Err(); err != nil {
			s.Logger.Warn("failed to delete user cache", "key", key, "error", err)
		}
	}()

	return nil
}

func (s *CachedUserStorer) RecordLoginAndNotifyIfNewDevice(ctx context.Context, userID uuid.UUID, email, fingerprint, ip string) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing models.KnownDevice
		err := tx.Where("user_id = ? AND fingerprint = ?", userID, fingerprint).First(&existing).Error

		isNewDevice := errors.Is(err, gorm.ErrRecordNotFound)
		if err != nil && !isNewDevice {
			return err
		}
		if isNewDevice {
			device := models.KnownDevice{UserID: userID, Fingerprint: fingerprint, FirstSeenIP: ip}
			if err := tx.Create(&device).Error; err != nil {
				return err
			}

			payload, err := json.Marshal(map[string]interface{}{
				"user_id": userID,
				"email":   email,
				"ip":      ip,
			})
			if err != nil {
				return err
			}

			alertJob := models.OutboxJob{
				IdempotencyKey: uuid.NewString(),
				JobType:        "send_new_device_alert",
				Payload:        datatypes.JSON(payload),
				Status:         "pending",
			}
			if err := tx.Create(&alertJob).Error; err != nil {
				return err
			}
		}

		loginEvent := models.LoginEvent{UserID: userID, Fingerprint: fingerprint, IP: ip}
		return tx.Create(&loginEvent).Error
	})
}

func (s *CachedUserStorer) CreateOAuthUser(ctx context.Context, u *models.User) (created bool, err error) {
	if u.OAuthProvider == "" || u.OAuthUID == "" {
		return false, errors.New("oauth provider and uid are required")
	}

	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		created, err = s.createOAuthUserAttempt(ctx, u, attempt)
		if err == nil || !isDuplicateKeyError(err) {
			if err != nil {
				return false, err
			}
			// Cache the outcome so the next Load (by email or oauth pid) is fast.
			if data, marshalErr := json.Marshal(*u); marshalErr == nil {
				keys := []string{userCacheKey(u.Email), oauthUserCacheKey(u.OAuthProvider, u.OAuthUID)}
				for _, key := range keys {
					if err := s.Cache.Set(ctx, key, data, s.TTL).Err(); err != nil {
						s.Logger.Debug("failed to set user cache", "key", key, "error", err)
					}
				}
			}
			return created, nil
		}
		lastErr = err
		s.Logger.Debug("oauth user create hit duplicate, retrying", "provider", u.OAuthProvider, "email", u.Email, "error", err)
	}
	return false, lastErr
}

func (s *CachedUserStorer) createOAuthUserAttempt(ctx context.Context, u *models.User, attempt int) (bool, error) {
	var created bool

	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing models.User

		err := tx.Where("oauth_provider = ? AND oauth_uid = ?", u.OAuthProvider, u.OAuthUID).
			First(&existing).Error
		if err == nil {
			if err := tx.Model(&existing).Updates(map[string]interface{}{
				"oauth_access_token": u.OAuthAccessToken,
				"oauth_expiry":       u.OAuthExpiry,
			}).Error; err != nil {
				return err
			}
			existing.OAuthAccessToken = u.OAuthAccessToken
			existing.OAuthExpiry = u.OAuthExpiry
			*u = existing
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		err = tx.Where("LOWER(email) = LOWER(?)", u.Email).First(&existing).Error
		if err == nil {
			return ErrEmailExists
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		username, err := oauthUsernameCandidate(u.Username, attempt)
		if err != nil {
			return err
		}

		newUser := *u
		newUser.Username = username
		newUser.Verified = true
		if newUser.Password == "" {
			hash, hashErr := randomPasswordHash()
			if hashErr != nil {
				return hashErr
			}
			newUser.Password = hash
		}

		if err := tx.Create(&newUser).Error; err != nil {
			return err
		}

		payload, err := json.Marshal(map[string]interface{}{
			"user_id":  newUser.ID,
			"username": newUser.Username,
			"email":    newUser.Email,
		})
		if err != nil {
			return err
		}

		welcomeJob := models.OutboxJob{
			IdempotencyKey: uuid.NewString(),
			JobType:        "send_welcome_email",
			Payload:        datatypes.JSON(payload),
			Status:         "pending",
		}
		if err := tx.Create(&welcomeJob).Error; err != nil {
			return err
		}

		*u = newUser
		created = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return created, nil
}

func randomPasswordHash() (string, error) {
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	hash, err := bcrypt.GenerateFromPassword(raw, bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

func OAuthUsernameBase(name, email string) string {
	base := strings.ToLower(strings.TrimSpace(name))
	if base == "" {
		if local, _, found := strings.Cut(email, "@"); found {
			base = strings.ToLower(strings.TrimSpace(local))
		}
	}
	if base == "" {
		base = "user"
	}

	var b strings.Builder
	lastSep := false
	for _, r := range base {
		isWord := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') ||
			r == '.' || r == '_' || r == '-'
		if !isWord {
			r = '-'
		}
		if r == '-' && lastSep {
			continue
		}
		lastSep = r == '-'
		b.WriteRune(r)
	}
	out := strings.Trim(b.String(), "-._")
	if len(out) > 20 {
		out = out[:20]
		out = strings.TrimRight(out, "-._")
	}
	if out == "" {
		return "user"
	}
	return out
}

func oauthUsernameCandidate(base string, attempt int) (string, error) {
	if attempt == 0 {
		return base, nil
	}
	buf := make([]byte, 3)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base + "-" + hex.EncodeToString(buf), nil
}

func isDuplicateKeyError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	return strings.Contains(strings.ToLower(err.Error()), "duplicate key")
}
