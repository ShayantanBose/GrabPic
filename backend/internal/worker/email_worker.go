package worker

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/ShayantanBose/GrabPic/internal/mailer"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
)

const (
	JobSendWelcomeEmail   = "send_welcome_email"
	JobSendConfirmEmail   = "send_confirm_email"
	JobSendNewDeviceAlert = "send_new_device_alert"
	processedKeyTTL       = 24 * time.Hour
)

type EmailWorker struct {
	Cache  *redis.Client
	Mailer mailer.Mailer
	Logger *slog.Logger
}

type emailTaskPayload struct {
	IdempotencyKey string          `json:"idempotency_key"`
	JobData        json.RawMessage `json:"job_data"`
}

func (w *EmailWorker) claim(ctx context.Context, key string) (bool, error) {
	res, err := w.Cache.SetArgs(ctx, "processed:email"+key, "sending", redis.SetArgs{
		Mode: "NX",
		TTL:  processedKeyTTL,
	}).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return false, nil
		}
		return false, err
	}
	if res != "OK" {
		w.Logger.Warn("email worker: task skipped, idempotency claim already exists", "idempotency_key", key)
		return false, nil
	}
	return true, nil
}

func (w *EmailWorker) release(ctx context.Context, key string) {
	if err := w.Cache.Del(ctx, "processed:email"+key).Err(); err != nil {
		w.Logger.Debug("email worker: failed to release claim", "key", key, "error", err)
	}
}

func (w *EmailWorker) markSent(ctx context.Context, key string) {
	if err := w.Cache.Set(ctx, "processed:email"+key, "sent", processedKeyTTL).Err(); err != nil {
		w.Logger.Debug("email worker: failed to mark email sent", "key", key, "error", err)
	}
}

func (w *EmailWorker) HandleWelcomeEmail(ctx context.Context, t *asynq.Task) error {
	var payload emailTaskPayload
	if err := json.Unmarshal(t.Payload(), &payload); err != nil {
		w.Logger.Error("email worker: failed to unmarshal task payload", "task_type", t.Type(), "error", err)
		return err
	}

	ok, err := w.claim(ctx, payload.IdempotencyKey)
	if err != nil {
		w.Logger.Error("email worker: failed to claim task", "task_type", t.Type(), "idempotency_key", payload.IdempotencyKey, "error", err)
		return err
	}
	if !ok {
		return nil
	}

	var jobData struct {
		UserID   uuid.UUID `json:"user_id"`
		Username string    `json:"username"`
		Email    string    `json:"email"`
	}
	if err := json.Unmarshal(payload.JobData, &jobData); err != nil {
		w.Logger.Error("email worker: failed to unmarshal job data", "task_type", t.Type(), "idempotency_key", payload.IdempotencyKey, "error", err)
		return err
	}

	if err := w.Mailer.SendWelcome(ctx, jobData.Email, jobData.Username); err != nil {
		w.Logger.Error("email worker: failed to send email", "task_type", t.Type(), "email", jobData.Email, "error", err)
		w.release(ctx, payload.IdempotencyKey)
		return err
	}

	w.markSent(ctx, payload.IdempotencyKey)
	w.Logger.Debug("email sent", "task_type", t.Type(), "email", jobData.Email)
	return nil
}

func (w *EmailWorker) HandleConfirmEmail(ctx context.Context, t *asynq.Task) error {
	var payload emailTaskPayload
	if err := json.Unmarshal(t.Payload(), &payload); err != nil {
		w.Logger.Error("email worker: failed to unmarshal task payload", "task_type", t.Type(), "error", err)
		return err
	}

	ok, err := w.claim(ctx, payload.IdempotencyKey)
	if err != nil {
		w.Logger.Error("email worker: failed to claim task", "task_type", t.Type(), "idempotency_key", payload.IdempotencyKey, "error", err)
		return err
	}
	if !ok {
		return nil
	}

	var jobData struct {
		Email      string `json:"email"`
		Username   string `json:"username"`
		ConfirmURL string `json:"confirm_url"`
	}
	if err := json.Unmarshal(payload.JobData, &jobData); err != nil {
		w.Logger.Error("email worker: failed to unmarshal job data", "task_type", t.Type(), "idempotency_key", payload.IdempotencyKey, "error", err)
		return err
	}

	if err := w.Mailer.SendConfirmEmail(ctx, jobData.Email, jobData.Username, jobData.ConfirmURL); err != nil {
		w.Logger.Error("email worker: failed to send email", "task_type", t.Type(), "email", jobData.Email, "error", err)
		w.release(ctx, payload.IdempotencyKey)
		return err
	}

	w.markSent(ctx, payload.IdempotencyKey)
	w.Logger.Debug("email sent", "task_type", t.Type(), "email", jobData.Email)
	return nil
}

func (w *EmailWorker) HandleNewDeviceAlert(ctx context.Context, t *asynq.Task) error {
	var payload emailTaskPayload
	if err := json.Unmarshal(t.Payload(), &payload); err != nil {
		w.Logger.Error("email worker: failed to unmarshal task payload", "task_type", t.Type(), "error", err)
		return err
	}

	ok, err := w.claim(ctx, payload.IdempotencyKey)
	if err != nil {
		w.Logger.Error("email worker: failed to claim task", "task_type", t.Type(), "idempotency_key", payload.IdempotencyKey, "error", err)
		return err
	}
	if !ok {
		return nil
	}

	var jobData struct {
		UserID uuid.UUID `json:"user_id"`
		Email  string    `json:"email"`
		IP     string    `json:"ip"`
	}
	if err := json.Unmarshal(payload.JobData, &jobData); err != nil {
		w.Logger.Error("email worker: failed to unmarshal job data", "task_type", t.Type(), "idempotency_key", payload.IdempotencyKey, "error", err)
		return err
	}

	if err := w.Mailer.SendNewDeviceAlert(ctx, jobData.Email, jobData.IP); err != nil {
		w.Logger.Error("email worker: failed to send email", "task_type", t.Type(), "email", jobData.Email, "error", err)
		w.release(ctx, payload.IdempotencyKey)
		return err
	}

	w.markSent(ctx, payload.IdempotencyKey)
	w.Logger.Debug("email sent", "task_type", t.Type(), "email", jobData.Email)
	return nil
}

func NewMux(w *EmailWorker) *asynq.ServeMux {
	mux := asynq.NewServeMux()
	mux.HandleFunc(JobSendWelcomeEmail, w.HandleWelcomeEmail)
	mux.HandleFunc(JobSendConfirmEmail, w.HandleConfirmEmail)
	mux.HandleFunc(JobSendNewDeviceAlert, w.HandleNewDeviceAlert)
	return mux
}

func (w *EmailWorker) ErrorHandler() asynq.ErrorHandler {
	return asynq.ErrorHandlerFunc(func(_ context.Context, t *asynq.Task, err error) {
		w.Logger.Error("email worker: task failed", "task_type", t.Type(), "error", err)
	})
}
