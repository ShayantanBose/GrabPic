package store

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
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

func (s *CachedUserStorer) RecordLoginAndNotifyIfNewDevice(ctx context.Context, userID int64, email, fingerprint, ip string) error {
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
