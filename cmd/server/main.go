package main

import (
	"context"
	"log"

	"github.com/joho/godotenv"
	"github.com/Rstacx/image-delivery-api/internal/config"
	"github.com/Rstacx/image-delivery-api/internal/db"
	httpserver "github.com/Rstacx/image-delivery-api/internal/http"
	"github.com/Rstacx/image-delivery-api/internal/queue"
	"github.com/Rstacx/image-delivery-api/internal/repository"
	"github.com/Rstacx/image-delivery-api/internal/service"
	"github.com/Rstacx/image-delivery-api/internal/storage"
)

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Println("No .env file found")
	}

	cfg := config.MustLoad()
	ctx := context.Background()

	pool, err := db.NewPostgres(ctx, cfg.PostgresURL)
	if err != nil {
		log.Fatalf("failed to connect postgres: %v", err)
	}
	defer pool.Close()
	if err := db.EnsureSchema(ctx, pool); err != nil {
		log.Fatalf("failed to initialize schema: %v", err)
	}

	r2Client, err := storage.NewR2Client(ctx, cfg)
	if err != nil {
		log.Fatalf("failed to initialize r2 client: %v", err)
	}
	jobQueue, err := queue.NewRedisQueue(cfg.RedisURL, cfg.ImageJobQueue)
	if err != nil {
		log.Fatalf("failed to initialize redis queue: %v", err)
	}
	defer jobQueue.Close()
	if err := jobQueue.Ping(ctx); err != nil {
		log.Fatalf("redis queue ping failed: %v", err)
	}

	repo := repository.NewImageRepository(pool)
	imgService := service.NewImageService(repo, r2Client, jobQueue, cfg)
	metadataService := service.NewMetadataService(repo)
	authService := service.NewAuthService(cfg)

	router := httpserver.NewRouter(imgService, metadataService, authService, cfg)
	if err := router.Run(cfg.ListenAddr); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}