package models

import "time"

type Image struct {
	ID               string     `json:"id"`
	OwnerID          string     `json:"owner_id"`
	FileName         string     `json:"file_name"`
	R2Key            string     `json:"r2_key"`
	SizeBytes        int64      `json:"size_bytes"`
	ContentType      string     `json:"content_type"`
	ProcessingStatus string     `json:"processing_status"`
	ThumbnailKey     *string    `json:"thumbnail_key,omitempty"`
	WebPKey          *string    `json:"webp_key,omitempty"`
	AVIFKey          *string    `json:"avif_key,omitempty"`
	OptimizedKey     *string    `json:"optimized_key,omitempty"`
	LastError        *string    `json:"last_error,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        *time.Time `json:"updated_at,omitempty"`
}