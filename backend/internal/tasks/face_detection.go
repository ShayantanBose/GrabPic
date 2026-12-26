package tasks

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

const TypeFaceDetection = "face:detect"

type FaceDetectionPayload struct {
	PhotoID uuid.UUID `json:"photo_id"`
}

func NewFaceDetectionTask(photoID uuid.UUID) (*asynq.Task, error) {
	payload, err := json.Marshal(FaceDetectionPayload{PhotoID: photoID})
	if err != nil {
		return nil, fmt.Errorf("marshal face detection payload: %w", err)
	}

	return asynq.NewTask(
		TypeFaceDetection,
		payload,
		asynq.TaskID("face-detect:"+photoID.String()),
		asynq.MaxRetry(5),
		asynq.Timeout(2*time.Minute),
		asynq.Queue("default"),
		asynq.Retention(24*time.Hour),
	), nil
}

func ParseFaceDetectionPayload(t *asynq.Task) (FaceDetectionPayload, error) {
	var p FaceDetectionPayload
	if err := json.Unmarshal(t.Payload(), &p); err != nil {
		return p, fmt.Errorf("unmarshal face detection payload: %w", err)
	}
	return p, nil
}
