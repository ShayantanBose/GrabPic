package models

import (
	"time"

	"github.com/google/uuid"
)

type Entity struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	OwnerID   uuid.UUID `gorm:"type:uuid;not null;index"`
	Name      string    `gorm:"type:"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

type PhotoStatus string

const (
	PhotoStatusPending    PhotoStatus = "pending"
	PhotoStatusProcessing PhotoStatus = "processing"
	PhotoStatusDone       PhotoStatus = "done"
	PhotoStatusFailed     PhotoStatus = "failed"
)

type Photo struct {
	ID                  uuid.UUID   `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	EventID             uuid.UUID   `gorm:"type:uuid;not null;index"`
	UploaderID          uuid.UUID   `gorm:"type:uuid;not null"`
	R2Key               string      `gorm:"uniqueIndex;not null"`
	Status              PhotoStatus `gorm:"type:varchar(20);not null;default:pending;index"`
	FailReason          string
	DeclaredSizeBytes   int64
	DeclaredContentType string
	SizeBytes           int64
	ContentType         string
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

type EventMembership struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	EventID   uuid.UUID `gorm:"type:uuid;not null;index"`
	UserID    uuid.UUID `gorm:"type:uuid;not null;index"`
	Role      string    `gorm:"type:varchar(20);not null"`
	CreatedAt time.Time
}
