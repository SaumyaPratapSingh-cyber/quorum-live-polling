package handlers

import (
	"context"
	"net/http"
	"time"

	"livepoll-backend/internal/store"

	"github.com/gin-gonic/gin"
)

type HealthHandler struct {
	mongo *store.MongoStore
	redis *store.RedisStore
}

func NewHealthHandler(mongo *store.MongoStore, redis *store.RedisStore) *HealthHandler {
	return &HealthHandler{mongo: mongo, redis: redis}
}

// Check verifies both MongoDB and Redis connectivity.
func (h *HealthHandler) Check(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()

	mongoStatus := "ok"
	if err := h.mongo.Ping(ctx); err != nil {
		mongoStatus = "error"
	}

	redisStatus := "ok"
	if err := h.redis.Ping(ctx); err != nil {
		redisStatus = "error"
	}

	statusCode := http.StatusOK
	overall := "healthy"
	if mongoStatus != "ok" || redisStatus != "ok" {
		statusCode = http.StatusServiceUnavailable
		overall = "degraded"
	}

	c.JSON(statusCode, gin.H{
		"status":  overall,
		"mongodb": mongoStatus,
		"redis":   redisStatus,
	})
}
