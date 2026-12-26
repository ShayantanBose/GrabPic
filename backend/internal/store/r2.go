package store

import (
	"context"
	"fmt"

	"github.com/ShayantanBose/GrabPic/internal/config"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

func NewR2Client(cfg *config.Config) (*s3.Client, error) {
	if !cfg.R2Enabled() {
		return nil, fmt.Errorf("r2 is not configured")
	}

	awsCfg := aws.Config{
		Region: "auto",
		Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
			return aws.Credentials{
				AccessKeyID:     cfg.R2AccessKeyID,
				SecretAccessKey: cfg.R2SecretAccessKey,
				Source:          "r2",
			}, nil
		}),
	}

	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(cfg.R2EndpointURL())
		o.UsePathStyle = true
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
	})

	return client, nil
}
