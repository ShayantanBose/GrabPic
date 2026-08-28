package models

import "time"

type KnownDevice struct {
	ID          int64  `gorm:"primaryKey"`
	UserID      int64  `gorm:"index;not null"`
	Fingerprint string `gorm:"index;not null"`
	FirstSeenIP string
	CreatedAt   time.Time
}

type LoginEvent struct {
	ID          int64 `gorm:"primaryKey"`
	UserID      int64 `gorm:"index;not null"`
	Fingerprint string
	IP          string
	CreatedAt   time.Time
}
