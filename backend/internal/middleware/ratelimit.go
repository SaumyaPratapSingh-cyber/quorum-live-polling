package middleware

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

var rateLimitScript = redis.NewScript(`
local current = redis.call("INCR", KEYS[1])
if current == 1 then
    redis.call("PEXPIRE", KEYS[1], ARGV[1])
end
return current
`)

// RateLimit enforces a Redis-backed fixed-window request quota per client IP.
func RateLimit(rdb *redis.Client, prefix string, limit int64, window time.Duration) gin.HandlerFunc {
	windowMs := strconv.FormatInt(window.Milliseconds(), 10)
	retryAfterSec := strconv.Itoa(int(window.Seconds()))

	return func(c *gin.Context) {
		if rdb == nil {
			c.Next()
			return
		}

		key := fmt.Sprintf("rl:%s:%s", prefix, c.ClientIP())
		count, err := rateLimitScript.Run(c.Request.Context(), rdb, []string{key}, windowMs).Int64()
		if err != nil {
			// Fail open on transient Redis issues rather than dropping legitimate traffic.
			c.Next()
			return
		}

		if count > limit {
			c.Header("Retry-After", retryAfterSec)
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": "too many requests, please wait a moment",
			})
			return
		}

		c.Next()
	}
}
