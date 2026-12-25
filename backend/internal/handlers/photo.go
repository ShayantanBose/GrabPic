package handlers

import (
	"log/slog"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/hibiken/asynq"
	"gorm.io/gorm"
)

const maxUploadSize = 20 * 1024 *1024

type PhotoHandler struct {
	db *gorm.DB
	r2Client *s3.Client
	bucketName string
	asynqClient *asynq.Client
	log *slog.Logger
}

func NewPhotoHandler(db *gorm.DB, r2Client *s3.Client, bucketName string, asynqClient *asynq.Client, log *slog.Logger) *PhotoHandler{
	return &PhotoHandler{
		db: db,
		r2Client: r2Client,
		bucketName: bucketName,
		asynqClient: asynqClient,
		log: log,
	}
}




