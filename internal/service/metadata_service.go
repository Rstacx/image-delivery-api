package service

import (
	"context"
	"fmt"

	"github.com/Rstacx/image-delivery-api/internal/models"
	"github.com/Rstacx/image-delivery-api/internal/repository"
)

type MetadataService struct {
	repo *repository.ImageRepository
}

func NewMetadataService(repo *repository.ImageRepository) *MetadataService {
	return &MetadataService{repo: repo}
}

func (s *MetadataService) Get(ctx context.Context, id string) (models.Image, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *MetadataService) MarkStatus(ctx context.Context, id, status string, lastErr *string) error {
	return s.repo.UpdateProcessingStatus(ctx, id, status, lastErr)
}

func (s *MetadataService) SetDerivatives(ctx context.Context, id string, thumbnailKey, webpKey, avifKey, optimizedKey *string) error {
	return s.repo.UpdateDerivatives(ctx, id, thumbnailKey, webpKey, avifKey, optimizedKey)
}

func (s *MetadataService) Renditions(image models.Image, signFn func(resourceKey string) string) map[string]string {
	renditions := map[string]string{
		"original": signFn(image.R2Key),
	}
	if image.ThumbnailKey != nil && *image.ThumbnailKey != "" {
		renditions["thumbnail"] = signFn(*image.ThumbnailKey)
	}
	if image.WebPKey != nil && *image.WebPKey != "" {
		renditions["webp"] = signFn(*image.WebPKey)
	}
	if image.AVIFKey != nil && *image.AVIFKey != "" {
		renditions["avif"] = signFn(*image.AVIFKey)
	}
	if image.OptimizedKey != nil && *image.OptimizedKey != "" {
		renditions["optimized"] = signFn(*image.OptimizedKey)
	}
	return renditions
}

func VariantKey(image models.Image, variant string) (string, error) {
	switch variant {
	case "", "original":
		return image.R2Key, nil
	case "thumbnail":
		if image.ThumbnailKey == nil || *image.ThumbnailKey == "" {
			return "", fmt.Errorf("thumbnail not ready")
		}
		return *image.ThumbnailKey, nil
	case "webp":
		if image.WebPKey == nil || *image.WebPKey == "" {
			return "", fmt.Errorf("webp not ready")
		}
		return *image.WebPKey, nil
	case "avif":
		if image.AVIFKey == nil || *image.AVIFKey == "" {
			return "", fmt.Errorf("avif not ready")
		}
		return *image.AVIFKey, nil
	case "optimized":
		if image.OptimizedKey == nil || *image.OptimizedKey == "" {
			return "", fmt.Errorf("optimized not ready")
		}
		return *image.OptimizedKey, nil
	default:
		return "", fmt.Errorf("unknown variant")
	}
}