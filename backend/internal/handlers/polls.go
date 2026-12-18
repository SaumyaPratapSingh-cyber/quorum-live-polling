package handlers

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"livepoll-backend/internal/models"
	"livepoll-backend/internal/realtime"
	"livepoll-backend/internal/store"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

const shortCodeAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"

type PollHandler struct {
	mongo *store.MongoStore
	redis *store.RedisStore
	hub   *realtime.Hub
}

func NewPollHandler(mongo *store.MongoStore, redis *store.RedisStore, hub *realtime.Hub) *PollHandler {
	return &PollHandler{mongo: mongo, redis: redis, hub: hub}
}

func (h *PollHandler) CreatePoll(c *gin.Context) {
	var req models.CreatePollRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON request body"})
		return
	}

	question := strings.TrimSpace(req.Question)
	qLen := utf8.RuneCountInString(question)
	if qLen < 5 || qLen > 240 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "question must be between 5 and 240 characters"})
		return
	}

	if len(req.Options) < 2 || len(req.Options) > 8 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "a poll must have between 2 and 8 options"})
		return
	}

	seen := make(map[string]struct{}, len(req.Options))
	options := make([]models.PollOption, 0, len(req.Options))
	for i, raw := range req.Options {
		text := strings.TrimSpace(raw)
		oLen := utf8.RuneCountInString(text)
		if oLen < 1 || oLen > 100 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "each option must be between 1 and 100 characters"})
			return
		}
		lower := strings.ToLower(text)
		if _, exists := seen[lower]; exists {
			c.JSON(http.StatusBadRequest, gin.H{"error": "poll options must be unique"})
			return
		}
		seen[lower] = struct{}{}
		options = append(options, models.PollOption{
			ID:    fmt.Sprintf("opt_%d", i+1),
			Text:  text,
			Votes: 0,
		})
	}

	creatorOID, err := primitive.ObjectIDFromHex(currentUserID(c))
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid user session"})
		return
	}

	var poll *models.Poll
	for attempt := 0; attempt < 5; attempt++ {
		code, err := generateShortCode(7)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate poll code"})
			return
		}
		candidate := &models.Poll{
			ShortCode:       code,
			CreatorID:       creatorOID,
			Question:        question,
			Options:         options,
			IsLocked:        false,
			IsBlind:         req.IsBlind,
			ResultsRevealed: !req.IsBlind,
			TotalVotes:      0,
		}
		err = h.mongo.CreatePoll(c.Request.Context(), candidate)
		if err == nil {
			poll = candidate
			break
		}
		if !mongo.IsDuplicateKeyError(err) {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save poll"})
			return
		}
	}
	if poll == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not allocate unique poll link"})
		return
	}

	// Warm Redis cache immediately so first votes execute atomically without a cold miss.
	_ = h.redis.HydratePoll(c.Request.Context(), poll, nil)

	snap := &store.RedisPollSnapshot{
		Counts:          make(map[string]int64, len(poll.Options)),
		TotalVotes:      0,
		IsLocked:        poll.IsLocked,
		IsBlind:         poll.IsBlind,
		ResultsRevealed: poll.ResultsRevealed,
	}
	view := buildPollView(poll, snap, 0, creatorOID.Hex(), "")
	c.JSON(http.StatusCreated, gin.H{"poll": view})
}

func (h *PollHandler) ListMyPolls(c *gin.Context) {
	userID := currentUserID(c)
	polls, err := h.mongo.GetPollsByCreator(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load your polls"})
		return
	}

	views := make([]models.PollView, 0, len(polls))
	for i := range polls {
		p := &polls[i]
		snap, err := h.redis.GetPollSnapshot(c.Request.Context(), p.ID.Hex(), "")
		if err != nil {
			counts := make(map[string]int64, len(p.Options))
			for _, opt := range p.Options {
				counts[opt.ID] = opt.Votes
			}
			snap = &store.RedisPollSnapshot{
				Counts:          counts,
				TotalVotes:      p.TotalVotes,
				IsLocked:        p.IsLocked,
				IsBlind:         p.IsBlind,
				ResultsRevealed: p.ResultsRevealed,
			}
		}
		views = append(views, buildPollView(p, snap, h.hub.ViewerCount(p.ShortCode), userID, ""))
	}

	c.JSON(http.StatusOK, gin.H{"polls": views})
}

func (h *PollHandler) UpdateControls(c *gin.Context) {
	code := strings.ToLower(strings.TrimSpace(c.Param("code")))
	if !isValidShortCode(code) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid poll code"})
		return
	}

	var req models.UpdateControlsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON request body"})
		return
	}
	if req.IsLocked == nil && req.IsBlind == nil && req.ResultsRevealed == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "no control changes provided"})
		return
	}

	userID := currentUserID(c)
	updated, err := h.mongo.UpdatePollControls(c.Request.Context(), code, userID, req)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "poll not found"})
		case errors.Is(err, store.ErrForbidden):
			c.JSON(http.StatusForbidden, gin.H{"error": "only the poll creator can update controls"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update poll controls"})
		}
		return
	}

	if err := h.redis.UpdateMeta(c.Request.Context(), updated); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to sync live poll state"})
		return
	}

	_, snap, err := loadHydratedPoll(c.Request.Context(), h.mongo, h.redis, code, "")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to read poll snapshot"})
		return
	}

	evt := models.PollRealtimeEvent{
		Type:            "state_update",
		PollCode:        updated.ShortCode,
		TotalVotes:      snap.TotalVotes,
		ViewerCount:     h.hub.ViewerCount(updated.ShortCode),
		IsLocked:        snap.IsLocked,
		IsBlind:         snap.IsBlind,
		ResultsRevealed: snap.ResultsRevealed,
		ResultsHidden:   snap.IsBlind && !snap.ResultsRevealed,
		OptionCounts:    snap.Counts,
		Timestamp:       time.Now().UTC().UnixMilli(),
	}
	_ = h.redis.PublishEvent(c.Request.Context(), evt)

	view := buildPollView(updated, snap, evt.ViewerCount, userID, "")
	c.JSON(http.StatusOK, gin.H{"poll": view})
}

func (h *PollHandler) DeletePoll(c *gin.Context) {
	code := strings.ToLower(strings.TrimSpace(c.Param("code")))
	if !isValidShortCode(code) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid poll code"})
		return
	}

	userID := currentUserID(c)
	deleted, err := h.mongo.DeletePoll(c.Request.Context(), code, userID)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "poll not found"})
		case errors.Is(err, store.ErrForbidden):
			c.JSON(http.StatusForbidden, gin.H{"error": "only the poll creator can delete this poll"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete poll"})
		}
		return
	}

	_ = h.redis.DeletePollCache(c.Request.Context(), deleted.ID.Hex())
	_ = h.redis.PublishEvent(c.Request.Context(), models.PollRealtimeEvent{
		Type:      "poll_deleted",
		PollCode:  deleted.ShortCode,
		Timestamp: time.Now().UTC().UnixMilli(),
	})

	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

func generateShortCode(length int) (string, error) {
	max := big.NewInt(int64(len(shortCodeAlphabet)))
	b := make([]byte, length)
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b[i] = shortCodeAlphabet[n.Int64()]
	}
	return string(b), nil
}
