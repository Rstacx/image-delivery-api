package http

import (
	"errors"
	"fmt"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/Rstacx/image-delivery-api/internal/config"
	"github.com/Rstacx/image-delivery-api/internal/service"
)

type Router struct {
	imageService    *service.ImageService
	metadataService *service.MetadataService
	authService     *service.AuthService
	cfg             config.Config
	metrics         *Metrics
}

func NewRouter(imageService *service.ImageService, metadataService *service.MetadataService, authService *service.AuthService, cfg config.Config) *gin.Engine {
	r := gin.Default()
	metrics := NewMetrics()
	api := Router{
		imageService:    imageService,
		metadataService: metadataService,
		authService:     authService,
		cfg:             cfg,
		metrics:         metrics,
	}
	r.Use(correlationIDMiddleware(), metrics.Middleware())

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	r.GET("/metrics", api.metricsHandler)

	v1 := r.Group("/v1")
	v1.POST("/auth/token", api.issueToken)
	v1.Use(api.authMiddleware())
	v1.POST("/images", api.uploadImage)
	v1.GET("/images/:id", api.getImage)
	v1.GET("/images/:id/url", api.getSignedURL)
	v1.GET("/images/:id/renditions", api.getRenditions)

	return r
}

type tokenRequest struct {
	APIKey string `json:"api_key" binding:"required"`
	UserID string `json:"user_id" binding:"required"`
}

func (r Router) issueToken(c *gin.Context) {
	var req tokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	token, err := r.authService.CreateToken(req.APIKey, req.UserID)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"token": token})
}

func (r Router) authMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		hdr := c.GetHeader("Authorization")
		token := strings.TrimPrefix(hdr, "Bearer ")
		if token == hdr || token == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing bearer token"})
			return
		}

		claims, err := r.authService.Parse(token)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
			return
		}
		c.Set("user_id", claims.UserID)
		c.Next()
	}
}

func (r Router) uploadImage(c *gin.Context) {
	file, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file is required"})
		return
	}

	src, err := file.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to open file"})
		return
	}
	defer src.Close()

	userID := c.GetString("user_id")
	contentType := file.Header.Get("Content-Type")
	if contentType == "" {
		contentType = mime.TypeByExtension(filepath.Ext(file.Filename))
		if contentType == "" {
			contentType = "application/octet-stream"
		}
	}
	image, err := r.imageService.Upload(c.Request.Context(), userID, file.Filename, contentType, file.Size, src)
  if err != nil {
      c.JSON(http.StatusInternalServerError, gin.H{
          "error": err.Error(),
      })
      return
  }

	c.JSON(http.StatusCreated, image)
}

func (r Router) getImage(c *gin.Context) {
	image, err := r.metadataService.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "image not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch image"})
		return
	}
	if image.OwnerID != c.GetString("user_id") {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}
	c.JSON(http.StatusOK, image)
}

func (r Router) getSignedURL(c *gin.Context) {
	image, err := r.metadataService.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "image not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch image"})
		return
	}
	if image.OwnerID != c.GetString("user_id") {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}
	resourceKey, err := service.VariantKey(image, c.Query("variant"))
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		return
	}
	signed := r.imageService.GenerateSignedURL(resourceKey)
	c.JSON(http.StatusOK, gin.H{"url": signed})
}

func (r Router) getRenditions(c *gin.Context) {
	image, err := r.metadataService.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "image not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch image"})
		return
	}
	if image.OwnerID != c.GetString("user_id") {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":     image.ProcessingStatus,
		"renditions": r.metadataService.Renditions(image, r.imageService.GenerateSignedURL),
	})
}

func (r Router) metricsHandler(c *gin.Context) {
	c.Data(http.StatusOK, "text/plain; version=0.0.4", []byte(r.metrics.Render()))
}

func correlationIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := c.GetHeader("X-Request-ID")
		if requestID == "" {
			requestID = uuid.NewString()
		}
		c.Writer.Header().Set("X-Request-ID", requestID)
		c.Set("request_id", requestID)
		c.Next()
	}
}

type Metrics struct {
	mu            sync.Mutex
	requestsTotal map[string]int64
	latencyMsSum  map[string]float64
}

func NewMetrics() *Metrics {
	return &Metrics{
		requestsTotal: map[string]int64{},
		latencyMsSum:  map[string]float64{},
	}
}

func (m *Metrics) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		key := fmt.Sprintf("%s_%s", c.Request.Method, c.FullPath())
		if key == "" {
			key = c.Request.Method + "_unknown"
		}
		m.mu.Lock()
		m.requestsTotal[key]++
		m.latencyMsSum[key] += time.Since(start).Seconds() * 1000
		m.mu.Unlock()
	}
}

func (m *Metrics) Render() string {
	var b strings.Builder
	m.mu.Lock()
	defer m.mu.Unlock()
	b.WriteString("# HELP api_requests_total Total API requests by route.\n")
	b.WriteString("# TYPE api_requests_total counter\n")
	for route, value := range m.requestsTotal {
		b.WriteString(fmt.Sprintf("api_requests_total{route=\"%s\"} %d\n", route, value))
	}
	b.WriteString("# HELP api_request_latency_ms_sum Aggregated request latency in ms by route.\n")
	b.WriteString("# TYPE api_request_latency_ms_sum counter\n")
	for route, value := range m.latencyMsSum {
		b.WriteString(fmt.Sprintf("api_request_latency_ms_sum{route=\"%s\"} %.3f\n", route, value))
	}
	return b.String()
}