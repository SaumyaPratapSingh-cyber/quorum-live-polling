package handlers

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"livepoll-backend/internal/auth"
	"livepoll-backend/internal/middleware"
	"livepoll-backend/internal/models"
	"livepoll-backend/internal/store"

	"github.com/gin-gonic/gin"
)

const voterCookieName = "poll_voter_id"

func isValidShortCode(code string) bool {
	if len(code) < 4 || len(code) > 16 {
		return false
	}
	for _, r := range code {
		if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')) {
			return false
		}
	}
	return true
}

func extractValidVoterToken(c *gin.Context, voterSecret string) (token string, voterID string, ok bool) {
	if headerToken := strings.TrimSpace(c.GetHeader("X-Voter-Token")); headerToken != "" {
		if id, valid := auth.VerifyVoterToken(headerToken, voterSecret); valid {
			return headerToken, id, true
		}
	}
	if cookieToken, err := c.Cookie(voterCookieName); err == nil && cookieToken != "" {
		if id, valid := auth.VerifyVoterToken(cookieToken, voterSecret); valid {
			return cookieToken, id, true
		}
	}
	return "", "", false
}

func setVoterCookie(c *gin.Context, token string, secure bool) {
	if secure {
		c.SetSameSite(http.SameSiteNoneMode)
	} else {
		c.SetSameSite(http.SameSiteLaxMode)
	}
	c.SetCookie(voterCookieName, token, 30*24*3600, "/", "", secure, true)
}

func loadHydratedPoll(
	ctx context.Context,
	mongo *store.MongoStore,
	redis *store.RedisStore,
	code string,
	voterHash string,
) (*models.Poll, *store.RedisPollSnapshot, error) {
	poll, err := mongo.GetPollByCode(ctx, code)
	if err != nil {
		return nil, nil, err
	}

	pollIDHex := poll.ID.Hex()
	snap, err := redis.GetPollSnapshot(ctx, pollIDHex, voterHash)
	if errors.Is(err, store.ErrPollNotHydrated) {
		voters, loadErr := mongo.GetPollVoterHashes(ctx, poll.ID)
		if loadErr != nil {
			return nil, nil, loadErr
		}
		if hydErr := redis.HydratePoll(ctx, poll, voters); hydErr != nil {
			return nil, nil, hydErr
		}
		snap, err = redis.GetPollSnapshot(ctx, pollIDHex, voterHash)
	}
	if err != nil {
		return nil, nil, err
	}
	return poll, snap, nil
}

func buildPollView(
	poll *models.Poll,
	snap *store.RedisPollSnapshot,
	viewerCount int64,
	currentUserID string,
	voterToken string,
) models.PollView {
	isOwner := currentUserID != "" && poll.CreatorID.Hex() == currentUserID
	resultsHidden := snap.IsBlind && !snap.ResultsRevealed

	optViews := make([]models.PollOptionView, len(poll.Options))
	for i, opt := range poll.Options {
		view := models.PollOptionView{
			ID:   opt.ID,
			Text: opt.Text,
		}
		if !resultsHidden || isOwner {
			cnt := snap.Counts[opt.ID]
			view.Votes = &cnt
		}
		optViews[i] = view
	}

	return models.PollView{
		ID:              poll.ID.Hex(),
		ShortCode:       poll.ShortCode,
		Question:        poll.Question,
		Options:         optViews,
		IsLocked:        snap.IsLocked,
		IsBlind:         snap.IsBlind,
		ResultsRevealed: snap.ResultsRevealed,
		ResultsHidden:   resultsHidden,
		TotalVotes:      snap.TotalVotes,
		ViewerCount:     viewerCount,
		IsOwner:         isOwner,
		HasVoted:        snap.VotedOptionID != "",
		VotedOptionID:   snap.VotedOptionID,
		VoterToken:      voterToken,
		CreatedAt:       poll.CreatedAt,
	}
}

func currentUserID(c *gin.Context) string {
	return c.GetString(middleware.ContextUserIDKey)
}
