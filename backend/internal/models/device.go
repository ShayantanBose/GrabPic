package models

import (
	"time"

	"github.com/google/uuid"
)

type KnownDevice struct {
	ID          int64     `gorm:"primaryKey"`
	UserID      uuid.UUID `gorm:"type:uuid;index;not null"`
	Fingerprint string    `gorm:"index;not null"`
	FirstSeenIP string
	CreatedAt   time.Time
}

type LoginEvent struct {
	ID          int64     `gorm:"primaryKey"`
	UserID      uuid.UUID `gorm:"type:uuid;index;not null"`
	Fingerprint string
	IP          string
	CreatedAt   time.Time
}
