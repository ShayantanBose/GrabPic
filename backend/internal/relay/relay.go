package relay

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/ShayantanBose/GrabPic/internal/models"
	"github.com/hibiken/asynq"
	"gorm.io/gorm"
)

type Relay struct {
	DB     *gorm.DB
	Client *asynq.Client
	Logger *slog.Logger
}

func (r *Relay) Run(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			r.Logger.Info("relay shutting down")
			return
		case <-ticker.C:
			r.dispatchBatch(ctx)
		}
	}
}

func (r *Relay) dispatchBatch(ctx context.Context) {
	var jobs []models.OutboxJob
	err := r.DB.WithContext(ctx).
		Where("status = ?", "pending").
		Order("created_at asc").
		Limit(50).
		Find(&jobs).Error
	if err != nil {
		r.Logger.Error("relay: failed to query outbox", "error", err)
		return
	}

	for _, job := range jobs {
		taskPayload, err := json.Marshal(map[string]interface{}{
			"idempotency_key": job.IdempotencyKey,
			"job_data":        job.Payload,
		})
		if err != nil {
			r.Logger.Error("relay: failed to marshal task payload", "job_id", job.ID, "error", err)
			continue
		}

		task := asynq.NewTask(job.JobType, taskPayload)

		_, err = r.Client.Enqueue(task,
			asynq.MaxRetry(5),
			asynq.Timeout(30*time.Second),
			asynq.TaskID(job.IdempotencyKey),
		)
		if err != nil {
			if errors.Is(err, asynq.ErrTaskIDConflict) {
				r.Logger.Warn("relay: task already enqueued, marking dispatched", "job_id", job.ID, "error", err)
				now := time.Now()
				if err := r.DB.WithContext(ctx).Model(&job).Updates(map[string]interface{}{
					"status":        "dispatched",
					"dispatched_at": now,
				}).Error; err != nil {
					r.Logger.Error("relay: failed to mark job dispatched", "job_id", job.ID, "error", err)
				}
			} else {
				r.Logger.Warn("relay enqueue failed, will retry next tick", "job_id", job.ID, "error", err)
			}
			continue
		}

		now := time.Now()
		if err := r.DB.WithContext(ctx).Model(&job).Updates(map[string]interface{}{"status": "dispatched", "dispatched_at": now}).Error; err != nil {
			r.Logger.Error("relay: failed to mark job dispatched", "job_id", job.ID, "error", err)
		}
	}
}
