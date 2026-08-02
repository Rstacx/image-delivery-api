package storage

import (
	"context"
	"fmt"
	"io"

	"github.com/Rstacx/image-delivery-api/internal/config"
	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type R2Client struct {
	bucket string
	client *s3.Client
}

func NewR2Client(ctx context.Context, cfg config.Config) (*R2Client, error) {
	awsCfg, err := awsconfig.LoadDefaultConfig(
		ctx,
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(
			cfg.R2AccessKeyID,
			cfg.R2SecretAccessKey,
			"",
		)),
		awsconfig.WithRegion("auto"),
	)
	if err != nil {
		return nil, err
	}

	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(cfg.R2Endpoint)
		o.UsePathStyle = true
	})

	return &R2Client{bucket: cfg.R2Bucket, client: client}, nil
}

func (c *R2Client) PutObject(ctx context.Context, key string, body io.Reader, size int64, contentType string) error {
	_, err := c.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        &c.bucket,
		Key:           &key,
		Body:          body,
		ContentType:   &contentType,
		ContentLength: aws.Int64(size),
	})
	return err
}

func (c *R2Client) CopyObject(ctx context.Context, fromKey, toKey string, contentType string) error {
	copySource := fmt.Sprintf("%s/%s", c.bucket, fromKey)
	_, err := c.client.CopyObject(ctx, &s3.CopyObjectInput{
		Bucket:            &c.bucket,
		CopySource:        &copySource,
		Key:               &toKey,
		ContentType:       &contentType,
		MetadataDirective: "REPLACE",
	})
	return err
}

func (c *R2Client) GetObjectBytes(ctx context.Context, key string) ([]byte, string, error) {
	out, err := c.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: &c.bucket,
		Key:    &key,
	})
	if err != nil {
		return nil, "", err
	}
	defer out.Body.Close()

	payload, err := io.ReadAll(out.Body)
	if err != nil {
		return nil, "", err
	}

	contentType := ""
	if out.ContentType != nil {
		contentType = *out.ContentType
	}
	return payload, contentType, nil
}