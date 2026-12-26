package tasks

import (
	"context"
	"log/slog"
	"time"

	"github.com/ShayantanBose/GrabPic/internal/models"
	"github.com/hibiken/asynq"
	"gorm.io/gorm"
)

const TypePhotoSweep = "photo:sweep_stale"

const stalePendingCutoff = 1 * time.Hour

func NewPhotoSweepTask() (*asynq.Task, error) {
	return asynq.NewTask(TypePhotoSweep, nil), nil
}

func HandlePhotoSweepTask(db *gorm.DB, log *slog.Logger) func(context.Context, *asynq.Task) error {
	return func(ctx context.Context, t *asynq.Task) error {
		cutoff := time.Now().Add(-stalePendingCutoff)
		result := db.WithContext(ctx).
			Where("status = ? AND created_at < ?", models.PhotoStatusPending, cutoff).
			Delete(&models.Photo{})
		if result.Error != nil {
			log.Error("sweep stale pending photos", "err", result.Error)
			return result.Error
		}
		if result.RowsAffected > 0 {
			log.Info("swept stale pending photos", "count", result.RowsAffected)
		}
		return nil
	}
}

// I'll add the payloaD later
