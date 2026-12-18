package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"livepoll-backend/internal/auth"
	"livepoll-backend/internal/config"
	"livepoll-backend/internal/models"
	"livepoll-backend/internal/realtime"
	"livepoll-backend/internal/store"

	"github.com/gin-gonic/gin"
)

type VotingHandler struct {
	mongo     *store.MongoStore
	redis     *store.RedisStore
	persister *store.VotePersister
	hub       *realtime.Hub
	cfg       *config.Config
}

func NewVotingHandler(
	mongo *store.MongoStore,
	redis *store.RedisStore,
	persister *store.VotePersister,
	hub *realtime.Hub,
	cfg *config.Config,
) *VotingHandler {
	return &VotingHandler{
		mongo:     mongo,
		redis:     redis,
		persister: persister,
		hub:       hub,
		cfg:       cfg,
	}
}

func (h *VotingHandler) GetPoll(c *gin.Context) {
	code := strings.ToLower(strings.TrimSpace(c.Param("code")))
	if !isValidShortCode(code) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid poll code"})
		return
	}

	voterToken, voterID, ok := extractValidVoterToken(c, h.cfg.VoterSecret)
	if !ok {
		voterToken = auth.IssueVoterToken(h.cfg.VoterSecret)
		voterID, _ = auth.VerifyVoterToken(voterToken, h.cfg.VoterSecret)
		setVoterCookie(c, voterToken, h.cfg.CookieSecure)
	}
	voterHash := auth.HashVoterID(voterID)

	poll, snap, err := loadHydratedPoll(c.Request.Context(), h.mongo, h.redis, code, voterHash)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "poll not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load poll"})
		return
	}

	view := buildPollView(poll, snap, h.hub.ViewerCount(poll.ShortCode), currentUserID(c), voterToken)
	c.JSON(http.StatusOK, gin.H{"poll": view})
}

func (h *VotingHandler) CastVote(c *gin.Context) {
	code := strings.ToLower(strings.TrimSpace(c.Param("code")))
	if !isValidShortCode(code) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid poll code"})
		return
	}

	var req models.VoteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON request body"})
		return
	}
	optionID := strings.TrimSpace(req.OptionID)
	if optionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "optionId is required"})
		return
	}

	voterToken, voterID, ok := extractValidVoterToken(c, h.cfg.VoterSecret)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing or invalid voter session; please reload the poll"})
		return
	}
	voterHash := auth.HashVoterID(voterID)

	poll, err := h.mongo.GetPollByCode(c.Request.Context(), code)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "poll not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify poll"})
		return
	}

	pollIDHex := poll.ID.Hex()
	snap, err := h.redis.CastVote(c.Request.Context(), pollIDHex, voterHash, optionID)
	if errors.Is(err, store.ErrPollNotHydrated) {
		voters, loadErr := h.mongo.GetPollVoterHashes(c.Request.Context(), poll.ID)
		if loadErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load poll state"})
			return
		}
		if hydErr := h.redis.HydratePoll(c.Request.Context(), poll, voters); hydErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to initialize live poll cache"})
			return
		}
		snap, err = h.redis.CastVote(c.Request.Context(), pollIDHex, voterHash, optionID)
	}

	if err != nil {
		switch {
		case errors.Is(err, store.ErrPollLocked):
			c.JSON(http.StatusLocked, gin.H{"error": "voting is currently locked by the creator"})
		case errors.Is(err, store.ErrInvalidOption):
			c.JSON(http.StatusBadRequest, gin.H{"error": "selected option does not exist on this poll"})
		case errors.Is(err, store.ErrDuplicateVote):
			c.JSON(http.StatusConflict, gin.H{"error": "you have already voted on this poll"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not record vote"})
		}
		return
	}

	// Queue durable MongoDB write without delaying the live response.
	h.persister.Enqueue(store.VotePersistJob{
		PollID:    poll.ID,
		OptionID:  optionID,
		VoterHash: voterHash,
	})

	viewerCount := h.hub.ViewerCount(poll.ShortCode)
	view := buildPollView(poll, snap, viewerCount, currentUserID(c), voterToken)
	c.JSON(http.StatusOK, gin.H{"poll": view})
}

func (h *VotingHandler) StreamEvents(c *gin.Context) {
	code := strings.ToLower(strings.TrimSpace(c.Param("code")))
	if !isValidShortCode(code) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid poll code"})
		return
	}

	poll, snap, err := loadHydratedPoll(c.Request.Context(), h.mongo, h.redis, code, "")
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "poll not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to connect to poll stream"})
		return
	}

	isOwner := currentUserID(c) != "" && poll.CreatorID.Hex() == currentUserID(c)

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	sub, viewerCount := h.hub.Register(poll.ShortCode, isOwner)
	defer func() {
		remaining := h.hub.Unregister(sub)
		h.hub.BroadcastViewerCount(poll.ShortCode, remaining)
	}()

	h.hub.BroadcastViewerCount(poll.ShortCode, viewerCount)

	resultsHidden := snap.IsBlind && !snap.ResultsRevealed
	initialEvt := models.PollRealtimeEvent{
		Type:            "snapshot",
		PollCode:        poll.ShortCode,
		TotalVotes:      snap.TotalVotes,
		ViewerCount:     viewerCount,
		IsLocked:        snap.IsLocked,
		IsBlind:         snap.IsBlind,
		ResultsRevealed: snap.ResultsRevealed,
		ResultsHidden:   resultsHidden && !isOwner,
		Timestamp:       time.Now().UTC().UnixMilli(),
	}
	if !resultsHidden || isOwner {
		initialEvt.OptionCounts = snap.Counts
	}

	flusher, canFlush := c.Writer.(http.Flusher)
	if err := writeSSEEvent(c.Writer, initialEvt); err != nil {
		return
	}
	if canFlush {
		flusher.Flush()
	}

	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()

	ctx := c.Request.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case evt, ok := <-sub.Ch:
			if !ok {
				return
			}
			if err := writeSSEEvent(c.Writer, evt); err != nil {
				return
			}
			if canFlush {
				flusher.Flush()
			}
		case <-heartbeat.C:
			if _, err := fmt.Fprint(c.Writer, ": keepalive\n\n"); err != nil {
				return
			}
			if canFlush {
				flusher.Flush()
			}
		}
	}
}

func writeSSEEvent(w http.ResponseWriter, evt models.PollRealtimeEvent) error {
	data, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", evt.Type, data)
	return err
}
