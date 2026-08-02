package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"log"
	"path/filepath"
	"strings"
	"time"

	"github.com/disintegration/imaging"
	"github.com/gen2brain/avif"
	"github.com/gen2brain/webp"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"
	_ "golang.org/x/image/webp"

	"github.com/Rstacx/image-delivery-api/internal/config"
	"github.com/Rstacx/image-delivery-api/internal/db"
	"github.com/Rstacx/image-delivery-api/internal/queue"
	"github.com/Rstacx/image-delivery-api/internal/repository"
	"github.com/Rstacx/image-delivery-api/internal/service"
	"github.com/Rstacx/image-delivery-api/internal/storage"
)

const (
	maxAttempts          = 3
	thumbnailMaxSize     = 320
	optimizedMaxWidth    = 1600
	optimizedJPEGQuality = 82
)

func main() {
	log.Println("Image worker starting")

	_ = godotenv.Load()

	cfg := config.MustLoad()
	ctx := context.Background()

	log.Println("Connecting to database")

	pool, err := db.NewPostgres(ctx, cfg.PostgresURL)
	if err != nil {
		log.Fatalf("failed to connect postgres: %v", err)
	}
	defer pool.Close()

	if err := db.EnsureSchema(ctx, pool); err != nil {
		log.Fatalf("failed to initialize schema: %v", err)
	}

	log.Println("Connecting to Redis queue")

	jobQueue, err := queue.NewRedisQueue(cfg.RedisURL, cfg.ImageJobQueue)
	if err != nil {
		log.Fatalf("failed to initialize redis queue: %v", err)
	}
	defer jobQueue.Close()

	log.Println("Connecting to R2")

	r2Client, err := storage.NewR2Client(ctx, cfg)
	if err != nil {
		log.Fatalf("failed to initialize r2 client: %v", err)
	}

	repo := repository.NewImageRepository(pool)
	metaSvc := service.NewMetadataService(repo)

	log.Println("Worker ready")

	for {
		job, err := jobQueue.Dequeue(ctx, 5*time.Second)

		if err != nil {
			if errors.Is(err, redis.Nil) {
				continue
			}

			log.Printf("dequeue failed: %v", err)
			continue
		}

		log.Printf(
			"Job received image_id=%s type=%s key=%s attempt=%d",
			job.ImageID,
			job.JobType,
			job.R2Key,
			job.Attempt,
		)

		if err := processJob(ctx, jobQueue, metaSvc, r2Client, job); err != nil {
			log.Printf(
				"job failed image_id=%s type=%s attempt=%d err=%v",
				job.ImageID,
				job.JobType,
				job.Attempt,
				err,
			)
		}
	}
}

func processJob(
	ctx context.Context,
	q *queue.RedisQueue,
	meta *service.MetadataService,
	r2 *storage.R2Client,
	job queue.ImageJob,
) error {

	log.Printf(
		"Processing job image_id=%s type=%s",
		job.ImageID,
		job.JobType,
	)

	locked, err := q.AcquireImageLock(
		ctx,
		job.ImageID,
		job.JobType,
		2*time.Minute,
	)

	if err != nil {
		return err
	}

	if !locked {
		job.Attempt++

		log.Printf(
			"Image locked, retrying later image_id=%s type=%s attempt=%d",
			job.ImageID,
			job.JobType,
			job.Attempt,
		)

		if job.Attempt >= maxAttempts {
			return q.MoveToDeadLetter(ctx, job)
		}

		return q.RequeueWithBackoff(
			ctx,
			job,
			time.Duration(job.Attempt)*5*time.Second,
		)
	}

	defer q.ReleaseImageLock(
		ctx,
		job.ImageID,
		job.JobType,
	)

	if err := meta.MarkStatus(
		ctx,
		job.ImageID,
		"processing",
		nil,
	); err != nil {
		return err
	}

	outKey := derivativeKey(
		job.R2Key,
		job.JobType,
	)

	log.Printf(
		"Creating derivative source=%s output=%s",
		job.R2Key,
		outKey,
	)

	if err := createDerivative(
		ctx,
		r2,
		job.R2Key,
		outKey,
		job.JobType,
	); err != nil {

		if job.Attempt < maxAttempts {
			job.Attempt++

			if err := q.RequeueWithBackoff(
			  ctx,
	      job,
	      time.Duration(job.Attempt)*time.Second,
      ); err != nil {
        log.Printf(
		      "failed requeue image_id=%s error=%v",
		      job.ImageID,
		      err,
	      )
      }
      
		}

		return err
	}

	var thumbnailKey *string
	var webpKey *string
	var avifKey *string
	var optimizedKey *string

	switch job.JobType {

	case queue.JobGenerateThumbnail:
		thumbnailKey = &outKey

	case queue.JobConvertWebP:
		webpKey = &outKey

	case queue.JobConvertAVIF:
		avifKey = &outKey

	case queue.JobOptimizeImage:
		optimizedKey = &outKey
	}

	log.Printf(
		"Derivative completed %s",
		outKey,
	)

	err = meta.SetDerivatives(
  	ctx,
  	job.ImageID,
  	thumbnailKey,
	  webpKey,
	  avifKey,
	  optimizedKey,
  )

  if err != nil {
	  log.Printf(
		  "failed updating derivatives image_id=%s type=%s error=%v",
		  job.ImageID,
		  job.JobType,
		  err,
	  )
	  return err
  }

  log.Printf(
	  "database updated image_id=%s type=%s",
	  job.ImageID,
	  job.JobType,
  )

  return nil
}

func createDerivative(
	ctx context.Context,
	r2 *storage.R2Client,
	sourceKey string,
	outKey string,
	kind queue.JobType,
) error {

	log.Printf("Downloading original %s", sourceKey)

	source, _, err := r2.GetObjectBytes(ctx, sourceKey)

	if err != nil {
		return err
	}

	img, _, err := image.Decode(bytes.NewReader(source))

	if err != nil {
		return err
	}

	outputImage := transformedImage(img, kind)

	payload, contentType, err := encodeDerivative(
		outputImage,
		kind,
	)

	if err != nil {
		return err
	}

	log.Printf(
		"Uploading %s content_type=%s size=%d",
		outKey,
		contentType,
		len(payload),
	)

	err = r2.PutObject(
		ctx,
		outKey,
		bytes.NewReader(payload),
		int64(len(payload)),
		contentType,
	)

	if err == nil {
		log.Printf("Created derivative %s", outKey)
	}

	return err
}

func transformedImage(img image.Image, kind queue.JobType) image.Image {

	switch kind {

	case queue.JobGenerateThumbnail:
		return imaging.Fit(
			img,
			thumbnailMaxSize,
			thumbnailMaxSize,
			imaging.Lanczos,
		)

	case queue.JobOptimizeImage:
		bounds := img.Bounds()

		if bounds.Dx() <= optimizedMaxWidth {
			return img
		}

		return imaging.Resize(
			img,
			optimizedMaxWidth,
			0,
			imaging.Lanczos,
		)

	default:
		return img
	}
}

func encodeDerivative(
	img image.Image,
	kind queue.JobType,
) ([]byte, string, error) {

	var buf bytes.Buffer

	switch kind {

	case queue.JobConvertWebP:

		err := webp.Encode(
			&buf,
			img,
			webp.Options{
				Quality: 75,
				Method: 5,
			},
		)

		return buf.Bytes(), "image/webp", err


	case queue.JobConvertAVIF:

		err := avif.Encode(
			&buf,
			img,
			avif.Options{
				Quality: 45,
				Speed: 8,
			},
		)

		return buf.Bytes(), "image/avif", err


	case queue.JobGenerateThumbnail,
		queue.JobOptimizeImage:

		err := jpeg.Encode(
			&buf,
			img,
			&jpeg.Options{
				Quality: optimizedJPEGQuality,
			},
		)

		return buf.Bytes(), "image/jpeg", err


	default:
		return nil, "", errors.New("unknown derivative type")
	}
}

func derivativeKey(
	originalKey string,
	kind queue.JobType,
) string {

	ext := filepath.Ext(originalKey)

	base := strings.TrimSuffix(
		originalKey,
		ext,
	)

	switch kind {

	case queue.JobGenerateThumbnail:
		return base + "_thumbnail.jpg"

	case queue.JobConvertWebP:
		return base + ".webp"

	case queue.JobConvertAVIF:
		return base + ".avif"

	case queue.JobOptimizeImage:
		return base + "_optimized.jpg"

	default:
		return originalKey + "_derived"
	}
}