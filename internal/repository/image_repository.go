package repository

import (
	"context"
	"database/sql"
	"time"

	"github.com/Rstacx/image-delivery-api/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ImageRepository struct {
	pool *pgxpool.Pool
}

func NewImageRepository(pool *pgxpool.Pool) *ImageRepository {
	return &ImageRepository{pool: pool}
}

func (r *ImageRepository) Create(ctx context.Context, image models.Image) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO images (id, owner_id, file_name, r2_key, size_bytes, content_type, processing_status)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, image.ID, image.OwnerID, image.FileName, image.R2Key, image.SizeBytes, image.ContentType, image.ProcessingStatus)
	return err
}

func (r *ImageRepository) GetByID(ctx context.Context, id string) (models.Image, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT id::text, owner_id::text, file_name, r2_key, size_bytes, content_type, processing_status,
		       thumbnail_key, webp_key, avif_key, optimized_key, last_error, created_at, updated_at
		FROM images WHERE id::text = $1
	`, id)
	var image models.Image
	var thumbnailKey sql.NullString
	var webpKey sql.NullString
	var avifKey sql.NullString
	var optimizedKey sql.NullString
	var lastError sql.NullString
	var updatedAt sql.NullTime
	var createdAt time.Time
	err := row.Scan(
		&image.ID,
		&image.OwnerID,
		&image.FileName,
		&image.R2Key,
		&image.SizeBytes,
		&image.ContentType,
		&image.ProcessingStatus,
		&thumbnailKey,
		&webpKey,
		&avifKey,
		&optimizedKey,
		&lastError,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return image, err
	}
	image.CreatedAt = createdAt
	if thumbnailKey.Valid {
		image.ThumbnailKey = &thumbnailKey.String
	}
	if webpKey.Valid {
		image.WebPKey = &webpKey.String
	}
	if avifKey.Valid {
		image.AVIFKey = &avifKey.String
	}
	if optimizedKey.Valid {
		image.OptimizedKey = &optimizedKey.String
	}
	if lastError.Valid {
		image.LastError = &lastError.String
	}
	if updatedAt.Valid {
		t := updatedAt.Time
		image.UpdatedAt = &t
	}
	return image, err
}

func (r *ImageRepository) UpdateProcessingStatus(ctx context.Context, id, status string, lastError *string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE images
		SET processing_status = $2,
		    last_error = $3,
		    updated_at = NOW()
		WHERE id::text = $1
	`, id, status, lastError)
	return err
}

func (r *ImageRepository) UpdateDerivatives(ctx context.Context, id string, thumbnailKey, webpKey, avifKey, optimizedKey *string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE images
		SET thumbnail_key = COALESCE($2, thumbnail_key),
		    webp_key = COALESCE($3, webp_key),
		    avif_key = COALESCE($4, avif_key),
		    optimized_key = COALESCE($5, optimized_key),
		    processing_status = CASE
		        WHEN COALESCE($2, thumbnail_key) IS NOT NULL
		            AND COALESCE($3, webp_key) IS NOT NULL
		            AND COALESCE($4, avif_key) IS NOT NULL
		            AND COALESCE($5, optimized_key) IS NOT NULL
		        THEN 'ready'
		        ELSE processing_status
		    END,
		    last_error = NULL,
		    updated_at = NOW()
		WHERE id::text = $1
	`, id, thumbnailKey, webpKey, avifKey, optimizedKey)
	return err
}