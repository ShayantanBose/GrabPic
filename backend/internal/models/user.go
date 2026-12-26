package models

import (
	"time"

	"github.com/google/uuid"
)

type User struct {
	ID                 uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	Username           string    `gorm:"uniqueIndex;not null"`
	Email              string    `gorm:"uniqueIndex;not null"`
	Password           string    `gorm:"not null"`
	Verified           bool      `gorm:"default: false"`
	ConfirmSelector    string    `gorm:"index"`
	ConfirmVerifier    string
	ConfirmTokenExpiry *time.Time

	OAuthProvider    string     `gorm:"column:oauth_provider;uniqueIndex:idx_users_oauth_provider_uid"`
	OAuthUID         string     `gorm:"column:oauth_uid;uniqueIndex:idx_users_oauth_provider_uid"`
	OAuthAccessToken string     `gorm:"column:oauth_access_token"`
	OAuthExpiry      *time.Time `gorm:"column:oauth_expiry"`

	CreatedAt time.Time
}

func (u User) GetPID() string {
	return u.Email
}

func (u *User) PutPID(pid string) {
	u.Email = pid
}

func (u User) GetPassword() string {
	return u.Password
}

func (u *User) PutPassword(password string) {
	u.Password = password
}

func (u User) GetConfirmed() bool {
	return u.Verified
}

func (u *User) PutConfirmed(verified bool) {
	u.Verified = verified
}

func (u User) GetConfirmSelector() string {
	return u.ConfirmSelector
}

func (u *User) PutConfirmSelector(confirmSelector string) {
	u.ConfirmSelector = confirmSelector
}

func (u User) GetConfirmVerifier() string {
	return u.ConfirmVerifier
}

func (u *User) PutConfirmVerifier(confirmVerifier string) {
	u.ConfirmVerifier = confirmVerifier
}
