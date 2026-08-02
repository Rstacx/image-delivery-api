package db

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func NewPostgres(ctx context.Context, url string) (*pgxpool.Pool, error) {
	normalized := strings.TrimSpace(url)

	if normalized == "" {
		return nil, fmt.Errorf("POSTGRES_URL is empty")
	}

	log.Println("Connecting to:", normalized)

	cfg, err := pgxpool.ParseConfig(normalized)
	if err != nil {
		return nil, fmt.Errorf("invalid POSTGRES_URL: %w", err)
	}

	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	cfg.MaxConns = 20

	return pgxpool.NewWithConfig(ctx, cfg)
}

func EnsureSchema(ctx context.Context, pool *pgxpool.Pool) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS images (
			id TEXT PRIMARY KEY,
			owner_id TEXT NOT NULL,
			file_name TEXT NOT NULL,
			r2_key TEXT NOT NULL UNIQUE,
			size_bytes BIGINT NOT NULL,
			content_type TEXT NOT NULL,
			processing_status TEXT NOT NULL DEFAULT 'uploaded',
			thumbnail_key TEXT NULL,
			webp_key TEXT NULL,
			avif_key TEXT NULL,
			optimized_key TEXT NULL,
			last_error TEXT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NULL
		)`,
		`ALTER TABLE images ADD COLUMN IF NOT EXISTS processing_status TEXT NOT NULL DEFAULT 'uploaded'`,
		`ALTER TABLE images ADD COLUMN IF NOT EXISTS thumbnail_key TEXT NULL`,
		`ALTER TABLE images ADD COLUMN IF NOT EXISTS webp_key TEXT NULL`,
		`ALTER TABLE images ADD COLUMN IF NOT EXISTS avif_key TEXT NULL`,
		`ALTER TABLE images ADD COLUMN IF NOT EXISTS optimized_key TEXT NULL`,
		`ALTER TABLE images ADD COLUMN IF NOT EXISTS last_error TEXT NULL`,
		`ALTER TABLE images ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NULL`,
		`DO $$
		BEGIN
			IF EXISTS (
				SELECT 1 FROM information_schema.columns
				WHERE table_schema = 'public'
				  AND table_name = 'images'
				  AND column_name = 'id'
				  AND data_type = 'uuid'
			) THEN
				ALTER TABLE images ALTER COLUMN id TYPE TEXT USING id::text;
			END IF;

			IF EXISTS (
				SELECT 1 FROM information_schema.columns
				WHERE table_schema = 'public'
				  AND table_name = 'images'
				  AND column_name = 'owner_id'
				  AND data_type = 'uuid'
			) THEN
				ALTER TABLE images ALTER COLUMN owner_id TYPE TEXT USING owner_id::text;
			END IF;
		END $$`,
	}

	for _, stmt := range statements {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			return err
		}
	}

	return nil
}