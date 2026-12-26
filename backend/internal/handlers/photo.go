package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"gorm.io/gorm"

	"github.com/ShayantanBose/GrabPic/internal/models"
	"github.com/ShayantanBose/GrabPic/internal/store"
	"github.com/ShayantanBose/GrabPic/internal/tasks"
	"github.com/ShayantanBose/GrabPic/internal/util"
)

const maxUploadSize = 20 * 1024 * 1024

type PhotoHandler struct {
	db          *gorm.DB
	r2Client    *s3.Client
	bucketName  string
	asynqClient *asynq.Client
	log         *slog.Logger
}

func NewPhotoHandler(db *gorm.DB, r2Client *s3.Client, bucketName string, asynqClient *asynq.Client, log *slog.Logger) *PhotoHandler {
	return &PhotoHandler{
		db:          db,
		r2Client:    r2Client,
		bucketName:  bucketName,
		asynqClient: asynqClient,
		log:         log,
	}
}

func isAllowedContentType(ct string) bool {
	switch ct {
	case "image/jpeg", "image/png", "image/heic":
		return true
	default:
		return false
	}
}

func pendingKey(p models.Photo) string {
	return "pending/" + path.Base(p.R2Key)
}

func extForContentType(ct string) string {
	switch ct {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/heic":
		return ".heic"
	default:
		return ""
	}
}

type uploadReq struct {
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
}

func (h *PhotoHandler) RequestUpload(w http.ResponseWriter, r *http.Request) {
	eventID := chi.URLParam(r, "eventID")
	userID, ok := store.UserIDFromContext(r.Context())
	if !ok {
		http.Error(w, "user_id not found in session", http.StatusBadRequest)
		return
	}

	var req uploadReq

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	if !isAllowedContentType(req.ContentType) {
		http.Error(w, "invalid content type", http.StatusBadRequest)
		return
	}

	if req.SizeBytes <= 0 || req.SizeBytes > maxUploadSize {
		http.Error(w, "content size out of range", http.StatusBadRequest)
		return
	}

	eventUUID, err := uuid.Parse(eventID)
	if err != nil {
		http.Error(w, "invalid event id", http.StatusBadRequest)
		return
	}

	photoID := uuid.New()
	finalKey := fmt.Sprintf("events/%s/%s%s", eventID, photoID, extForContentType(req.ContentType))

	photo := models.Photo{
		ID:                  photoID,
		EventID:             eventUUID,
		UploaderID:          userID,
		R2Key:               finalKey,
		Status:              models.PhotoStatusPending,
		DeclaredSizeBytes:   req.SizeBytes,
		DeclaredContentType: req.ContentType,
	}
	if err := h.db.WithContext(r.Context()).Create(&photo).Error; err != nil {
		h.log.Error("create photo row", "err", err)
		http.Error(w, "failed to start upload", http.StatusInternalServerError)
		return
	}

	preSignedClient := s3.NewPresignClient(h.r2Client)
	presignedReq, err := preSignedClient.PresignPutObject(r.Context(), &s3.PutObjectInput{
		Bucket:        aws.String(h.bucketName),
		Key:           aws.String(pendingKey(photo)),
		ContentType:   aws.String(req.ContentType),
		ContentLength: aws.Int64(req.SizeBytes),
	}, s3.WithPresignExpires(10*time.Minute))
	if err != nil {
		h.log.Error("presign put object", "err", err)
		if delErr := h.db.WithContext(r.Context()).Delete(&photo).Error; delErr != nil {
			h.log.Warn("delete photo row after presign failure", "photo_id", photo.ID, "err", delErr)
		}
		http.Error(w, "failed to generate presign url", http.StatusInternalServerError)
		return
	}

	util.WriteJSON(w, http.StatusOK, map[string]any{
		"photo_id":     photo.ID,
		"upload_url":   presignedReq.URL,
		"content_type": req.ContentType,
		"expires_in":   600,
	}, h.log)
}

func (h *PhotoHandler) ConfirmUpload(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, ok := store.UserIDFromContext(ctx)
	if !ok {
		http.Error(w, "user_id not found in session", http.StatusUnauthorized)
		return
	}
	photoID := chi.URLParam(r, "photoID")

	var photo models.Photo
	if err := h.db.WithContext(ctx).First(&photo, "id = ?", photoID).Error; err != nil {
		http.Error(w, "photo not found", http.StatusNotFound)
		return
	}
	if photo.UploaderID != userID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if photo.Status != models.PhotoStatusPending {
		http.Error(w, "photo already confirmed or processed", http.StatusConflict)
		return
	}

	pk := pendingKey(photo)
	head, err := h.r2Client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(h.bucketName),
		Key:    aws.String(pk),
	})
	if err != nil {
		http.Error(w, "object not found, upload may still be in flight", http.StatusBadRequest)
		return
	}

	size := aws.ToInt64(head.ContentLength)
	ctype := aws.ToString(head.ContentType)

	if size != photo.DeclaredSizeBytes || ctype != photo.DeclaredContentType {
		h.log.Warn("photo metadata mismatch", "photo_id", photo.ID)
		h.db.WithContext(ctx).Model(&photo).Updates(map[string]any{
			"status": models.PhotoStatusFailed, "fail_reason": "metadata mismatch",
		})
		http.Error(w, "upload metadata mismatch", http.StatusBadRequest)
		return
	}

	res := h.db.WithContext(ctx).Model(&models.Photo{}).
		Where("id = ? AND status = ?", photo.ID, models.PhotoStatusPending).
		Updates(map[string]any{
			"status": models.PhotoStatusProcessing, "size_bytes": size, "content_type": ctype,
		})
	if res.Error != nil {
		h.log.Error("claim photo", "err", res.Error)
		http.Error(w, "failed to update photo status", http.StatusInternalServerError)
		return
	}
	if res.RowsAffected == 0 {
		http.Error(w, "photo already confirmed or processed", http.StatusConflict)
		return
	}

	if _, err := h.r2Client.CopyObject(ctx, &s3.CopyObjectInput{
		Bucket:     aws.String(h.bucketName),
		CopySource: aws.String(h.bucketName + "/" + pk),
		Key:        aws.String(photo.R2Key),
	}); err != nil {
		h.log.Error("copy to final key", "photo_id", photo.ID, "err", err)
		h.db.WithContext(ctx).Model(&photo).Updates(map[string]any{
			"status": models.PhotoStatusFailed, "fail_reason": "copy failed",
		})
		http.Error(w, "failed to finalize upload", http.StatusInternalServerError)
		return
	}

	task, err := tasks.NewFaceDetectionTask(photo.ID)
	if err != nil {
		h.log.Error("build face detection task", "err", err)
		h.db.WithContext(ctx).Model(&photo).Updates(map[string]any{
			"status": models.PhotoStatusFailed, "fail_reason": "enqueue failed",
		})
		http.Error(w, "failed to enqueue processing", http.StatusInternalServerError)
		return
	}
	if _, err := h.asynqClient.Enqueue(task); err != nil && !errors.Is(err, asynq.ErrTaskIDConflict) {
		h.log.Error("enqueue face detection", "err", err)
		h.db.WithContext(ctx).Model(&photo).Updates(map[string]any{
			"status": models.PhotoStatusFailed, "fail_reason": "enqueue failed",
		})
		http.Error(w, "failed to enqueue processing", http.StatusInternalServerError)
		return
	}

	if _, err := h.r2Client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(h.bucketName),
		Key:    aws.String(pk),
	}); err != nil {
		h.log.Warn("delete pending object", "key", pk, "err", err)
	}

	util.WriteJSON(w, http.StatusOK, map[string]any{"status": "processing"}, h.log)
}
