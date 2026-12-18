package handlers

import (
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"unicode/utf8"

	"livepoll-backend/internal/auth"
	"livepoll-backend/internal/config"
	"livepoll-backend/internal/middleware"
	"livepoll-backend/internal/models"
	"livepoll-backend/internal/store"

	"github.com/gin-gonic/gin"
)

type AuthHandler struct {
	mongo *store.MongoStore
	cfg   *config.Config
}

func NewAuthHandler(mongo *store.MongoStore, cfg *config.Config) *AuthHandler {
	return &AuthHandler{mongo: mongo, cfg: cfg}
}

func (h *AuthHandler) Register(c *gin.Context) {
	var req models.RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON request body"})
		return
	}

	name := strings.TrimSpace(req.Name)
	email := strings.ToLower(strings.TrimSpace(req.Email))
	password := req.Password

	if utf8.RuneCountInString(name) < 2 || utf8.RuneCountInString(name) > 60 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name must be between 2 and 60 characters"})
		return
	}
	if !isValidEmail(email) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "please provide a valid email address"})
		return
	}
	if len(password) < 8 || len(password) > 72 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "password must be between 8 and 72 characters"})
		return
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not secure password"})
		return
	}

	user := &models.User{
		Name:         name,
		Email:        email,
		PasswordHash: hash,
	}
	if err := h.mongo.CreateUser(c.Request.Context(), user); err != nil {
		if errors.Is(err, store.ErrDuplicateEmail) {
			c.JSON(http.StatusConflict, gin.H{"error": "an account with that email already exists"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create account"})
		return
	}

	token, err := auth.CreateAccessToken(user.ID.Hex(), user.Email, user.Name, h.cfg.JWTSecret)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate session token"})
		return
	}

	setAuthCookie(c, token, h.cfg.CookieSecure, 7*24*3600)
	c.JSON(http.StatusCreated, models.AuthResponse{
		User:  *user,
		Token: token,
	})
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req models.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON request body"})
		return
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	if !isValidEmail(email) || req.Password == "" || len(req.Password) > 72 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid email or password"})
		return
	}

	user, err := h.mongo.FindUserByEmail(c.Request.Context(), email)
	if err != nil || !auth.VerifyPassword(req.Password, user.PasswordHash) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid email or password"})
		return
	}

	token, err := auth.CreateAccessToken(user.ID.Hex(), user.Email, user.Name, h.cfg.JWTSecret)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate session token"})
		return
	}

	setAuthCookie(c, token, h.cfg.CookieSecure, 7*24*3600)
	c.JSON(http.StatusOK, models.AuthResponse{
		User:  *user,
		Token: token,
	})
}

func (h *AuthHandler) Logout(c *gin.Context) {
	setAuthCookie(c, "", h.cfg.CookieSecure, -1)
	c.JSON(http.StatusOK, gin.H{"message": "logged out"})
}

func (h *AuthHandler) Me(c *gin.Context) {
	userID := c.GetString(middleware.ContextUserIDKey)
	user, err := h.mongo.FindUserByID(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "user session not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": user})
}

func isValidEmail(email string) bool {
	if len(email) < 5 || len(email) > 120 {
		return false
	}
	addr, err := mail.ParseAddress(email)
	if err != nil {
		return false
	}
	return addr.Address == email && strings.Contains(email, ".")
}

func setAuthCookie(c *gin.Context, token string, secure bool, maxAge int) {
	if secure {
		c.SetSameSite(http.SameSiteNoneMode)
	} else {
		c.SetSameSite(http.SameSiteLaxMode)
	}
	c.SetCookie(middleware.AuthCookieName, token, maxAge, "/", "", secure, true)
}
