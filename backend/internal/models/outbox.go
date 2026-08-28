package models

import (
	"time"

	"gorm.io/datatypes"
)

type OutboxJob struct {
	ID             int64          `gorm:"primaryKey"`
	IdempotencyKey string         `gorm:"uniqueIndex;not null"`
	JobType        string         `gorm:"not null"`
	Payload        datatypes.JSON `gorm:"type:jsonb"`
	Status         string         `gorm:"default:pending"`
	CreatedAt      time.Time
	DispatchedAt   *time.Time
}
