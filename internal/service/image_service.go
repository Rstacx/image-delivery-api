package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"path/filepath"
	"time"
	"log"

	"github.com/Rstacx/image-delivery-api/internal/config"
	"github.com/Rstacx/image-delivery-api/internal/models"
	"github.com/Rstacx/image-delivery-api/internal/queue"
	"github.com/Rstacx/image-delivery-api/internal/repository"
	"github.com/Rstacx/image-delivery-api/internal/storage"
	"github.com/google/uuid"
)

type ImageService struct {
	repo  *repository.ImageRepository
	r2    *storage.R2Client
	queue *queue.RedisQueue
	cfg   config.Config
}

func NewImageService(repo *repository.ImageRepository, r2 *storage.R2Client, q *queue.RedisQueue, cfg config.Config) *ImageService {
	return &ImageService{repo: repo, r2: r2, queue: q, cfg: cfg}
}

func (s *ImageService) Upload(ctx context.Context, ownerID, fileName, contentType string, size int64, body io.Reader) (models.Image, error) {
	id := uuid.NewString()
	ext := filepath.Ext(fileName)
	key := fmt.Sprintf("images/%s%s", id, ext)

	if err := s.r2.PutObject(ctx, key, body, size, contentType); err != nil {
		return models.Image{}, err
	}

	image := models.Image{
		ID:               id,
		OwnerID:          ownerID,
		FileName:         fileName,
		R2Key:            key,
		SizeBytes:        size,
		ContentType:      contentType,
		ProcessingStatus: "queued",
	}
	if err := s.repo.Create(ctx, image); err != nil {
		return models.Image{}, err
	}
	if s.queue != nil {
		for _, jobType := range []queue.JobType{
      queue.JobGenerateThumbnail,
      queue.JobConvertWebP,
      queue.JobConvertAVIF,
      queue.JobOptimizeImage,
    } {
      log.Printf("Enqueueing image job: image_id=%s type=%s", id, jobType)

			if err := s.queue.Enqueue(ctx, queue.ImageJob{
				ImageID: id,
				OwnerID: ownerID,
				R2Key:   key,
				JobType: jobType,
				Attempt: 1,
			}); err != nil {
				fail := err.Error()
				_ = s.repo.UpdateProcessingStatus(ctx, id, "failed", &fail)
				return models.Image{}, err
			}
		}
	}

	stored, err := s.repo.GetByID(ctx, id)
	if err != nil {
		image.CreatedAt = time.Now().UTC()
		return image, nil
	}
	return stored, nil
}

func (s *ImageService) Get(ctx context.Context, id string) (models.Image, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *ImageService) StartProcessing(ctx context.Context, id string) error {
	return s.repo.UpdateProcessingStatus(ctx, id, "processing", nil)
}

func (s *ImageService) CompleteProcessing(ctx context.Context, id string, thumbnailKey, webpKey, avifKey, optimizedKey *string) error {
	return s.repo.UpdateDerivatives(ctx, id, thumbnailKey, webpKey, avifKey, optimizedKey)
}

func (s *ImageService) FailProcessing(ctx context.Context, id string, err error) error {
	msg := err.Error()
	return s.repo.UpdateProcessingStatus(ctx, id, "failed", &msg)
}

func (s *ImageService) GenerateSignedURL(resourceKey string) string {
	expires := time.Now().Unix() + s.cfg.SignedURLExpiresIn
	payload := fmt.Sprintf("%s:%d", resourceKey, expires)
	h := hmac.New(sha256.New, []byte(s.cfg.SignedURLSecret))
	h.Write([]byte(payload))
	sig := hex.EncodeToString(h.Sum(nil))
	return fmt.Sprintf("%s/images/%s?exp=%d&sig=%s", s.cfg.EdgeBaseURL, resourceKey, expires, sig)
}