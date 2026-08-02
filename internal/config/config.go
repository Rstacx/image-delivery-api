package config

import (
	"log"
	"os"
	"strconv"
)

type Config struct {
	ListenAddr         string
	PostgresURL        string
	RedisURL           string
	ImageJobQueue      string
	JWTSecret          string
	BootstrapAPIKey    string
	R2Endpoint         string
	R2AccessKeyID      string
	R2SecretAccessKey  string
	R2Bucket           string
	SignedURLSecret    string
	SignedURLExpiresIn int64
	EdgeBaseURL        string
}

func MustLoad() Config {
	cfg := Config{
		ListenAddr:         getEnv("API_LISTEN_ADDR", ":8080"),
		PostgresURL:        mustGet("POSTGRES_URL"),
		RedisURL:           getEnv("REDIS_URL", "redis://localhost:6379/0"),
		ImageJobQueue:      getEnv("IMAGE_JOB_QUEUE", "image:jobs:processing"),
		JWTSecret:          mustGet("JWT_SECRET"),
		BootstrapAPIKey:    mustGet("BOOTSTRAP_API_KEY"),
		R2Endpoint:         mustGet("R2_ENDPOINT"),
		R2AccessKeyID:      mustGet("R2_ACCESS_KEY_ID"),
		R2SecretAccessKey:  mustGet("R2_SECRET_ACCESS_KEY"),
		R2Bucket:           mustGet("R2_BUCKET"),
		SignedURLSecret:    mustGet("SIGNED_URL_SECRET"),
		SignedURLExpiresIn: 300,
		EdgeBaseURL:        getEnv("EDGE_BASE_URL", "http://localhost:4000"),
	}

	if v := os.Getenv("SIGNED_URL_EXPIRES_IN"); v != "" {
		parsed, err := strconv.ParseInt(v, 10, 64)
		if err == nil && parsed > 0 {
			cfg.SignedURLExpiresIn = parsed
		}
	}

	return cfg
}

func mustGet(key string) string {
	v := os.Getenv(key)
	if v == "" {
		log.Fatalf("missing required environment variable: %s", key)
	}
	return v
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}