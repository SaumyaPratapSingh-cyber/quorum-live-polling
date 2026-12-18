package middleware

import (
	"net/http"
	"strings"

	"livepoll-backend/internal/auth"

	"github.com/gin-gonic/gin"
)

const (
	ContextUserIDKey    = "userID"
	ContextUserEmailKey = "userEmail"
	ContextUserNameKey  = "userName"
	AuthCookieName      = "access_token"
)

func extractBearerOrCookie(c *gin.Context) string {
	header := strings.TrimSpace(c.GetHeader("Authorization"))
	if strings.HasPrefix(strings.ToLower(header), "bearer ") {
		if token := strings.TrimSpace(header[7:]); token != "" {
			return token
		}
	}
	if cookie, err := c.Cookie(AuthCookieName); err == nil && cookie != "" {
		return cookie
	}
	return ""
}

// RequireAuth blocks unauthenticated requests and injects creator claims into context.
func RequireAuth(jwtSecret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenStr := extractBearerOrCookie(c)
		if tokenStr == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
			return
		}

		claims, err := auth.VerifyAccessToken(tokenStr, jwtSecret)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired session"})
			return
		}

		c.Set(ContextUserIDKey, claims.UserID)
		c.Set(ContextUserEmailKey, claims.Email)
		c.Set(ContextUserNameKey, claims.Name)
		c.Next()
	}
}

// OptionalAuth populates creator context when a valid token is supplied, without rejecting guests.
func OptionalAuth(jwtSecret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenStr := extractBearerOrCookie(c)
		if tokenStr != "" {
			if claims, err := auth.VerifyAccessToken(tokenStr, jwtSecret); err == nil {
				c.Set(ContextUserIDKey, claims.UserID)
				c.Set(ContextUserEmailKey, claims.Email)
				c.Set(ContextUserNameKey, claims.Name)
			}
		}
		c.Next()
	}
}
