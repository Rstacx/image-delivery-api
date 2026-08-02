package queue

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	DefaultQueueName     = "image:jobs:processing"
	DefaultDeadLetterKey = "image:jobs:dead"
)

type JobType string

const (
	JobGenerateThumbnail JobType = "generate_thumbnail"
	JobConvertWebP       JobType = "convert_webp"
	JobConvertAVIF       JobType = "convert_avif"
	JobOptimizeImage     JobType = "optimize_image"
)

type ImageJob struct {
	ImageID   string  `json:"image_id"`
	OwnerID   string  `json:"owner_id"`
	R2Key     string  `json:"r2_key"`
	JobType   JobType `json:"job_type"`
	Attempt   int     `json:"attempt"`
	CreatedAt int64   `json:"created_at"`
}

type RedisQueue struct {
	client        *redis.Client
	queueName     string
	deadLetterKey string
}

func NewRedisQueue(redisURL, queueName string) (*RedisQueue, error) {
	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, err
	}

	if queueName == "" {
		queueName = DefaultQueueName
	}

	return &RedisQueue{
		client:        redis.NewClient(opt),
		queueName:     queueName,
		deadLetterKey: DefaultDeadLetterKey,
	}, nil
}

func (q *RedisQueue) Close() error {
	return q.client.Close()
}

func (q *RedisQueue) Ping(ctx context.Context) error {
	return q.client.Ping(ctx).Err()
}

func (q *RedisQueue) Enqueue(ctx context.Context, job ImageJob) error {
	if job.CreatedAt == 0 {
		job.CreatedAt = time.Now().Unix()
	}

	raw, err := json.Marshal(job)
	if err != nil {
		return err
	}

	return q.client.RPush(ctx, q.queueName, raw).Err()
}

func (q *RedisQueue) Dequeue(ctx context.Context, timeout time.Duration) (ImageJob, error) {

	res, err := q.client.BLPop(
		ctx,
		timeout,
		q.queueName,
	).Result()

	if err != nil {
		return ImageJob{}, err
	}

	if len(res) != 2 {
		return ImageJob{}, errors.New("unexpected dequeue payload")
	}

	var job ImageJob

	if err := json.Unmarshal([]byte(res[1]), &job); err != nil {
		return ImageJob{}, err
	}

	return job, nil
}

func (q *RedisQueue) RequeueWithBackoff(
	ctx context.Context,
	job ImageJob,
	backoff time.Duration,
) error {

	if backoff > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()

		case <-time.After(backoff):
		}
	}

	return q.Enqueue(ctx, job)
}

func (q *RedisQueue) MoveToDeadLetter(
	ctx context.Context,
	job ImageJob,
) error {

	raw, err := json.Marshal(job)

	if err != nil {
		return err
	}

	return q.client.RPush(
		ctx,
		q.deadLetterKey,
		raw,
	).Err()
}


func (q *RedisQueue) AcquireImageLock(
	ctx context.Context,
	imageID string,
	jobType JobType,
	ttl time.Duration,
) (bool, error) {

	key := "image:lock:" + imageID + ":" + string(jobType)

	return q.client.SetNX(
		ctx,
		key,
		"1",
		ttl,
	).Result()
}


func (q *RedisQueue) ReleaseImageLock(
	ctx context.Context,
	imageID string,
	jobType JobType,
) error {

	key := "image:lock:" + imageID + ":" + string(jobType)

	return q.client.Del(
		ctx,
		key,
	).Err()
}