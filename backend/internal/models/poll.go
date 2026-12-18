package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// PollOption represents a single answer choice inside a poll.
type PollOption struct {
	ID    string `bson:"id" json:"id"`
	Text  string `bson:"text" json:"text"`
	Votes int64  `bson:"votes" json:"votes"`
}

// Poll is the MongoDB persistent representation of a poll.
type Poll struct {
	ID              primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	ShortCode       string             `bson:"shortCode" json:"shortCode"`
	CreatorID       primitive.ObjectID `bson:"creatorId" json:"creatorId"`
	Question        string             `bson:"question" json:"question"`
	Options         []PollOption       `bson:"options" json:"options"`
	IsLocked        bool               `bson:"isLocked" json:"isLocked"`
	IsBlind         bool               `bson:"isBlind" json:"isBlind"`
	ResultsRevealed bool               `bson:"resultsRevealed" json:"resultsRevealed"`
	TotalVotes      int64              `bson:"totalVotes" json:"totalVotes"`
	CreatedAt       time.Time          `bson:"createdAt" json:"createdAt"`
	UpdatedAt       time.Time          `bson:"updatedAt" json:"updatedAt"`
}

// VoteRecord stores a durable vote entry in MongoDB for persistence & auditability.
type VoteRecord struct {
	ID        primitive.ObjectID `bson:"_id,omitempty"`
	PollID    primitive.ObjectID `bson:"pollId"`
	OptionID  string             `bson:"optionId"`
	VoterHash string             `bson:"voterHash"`
	CreatedAt time.Time          `bson:"createdAt"`
}

// CreatePollRequest is the payload for creating a new poll.
type CreatePollRequest struct {
	Question string   `json:"question"`
	Options  []string `json:"options"`
	IsBlind  bool     `json:"isBlind"`
}

// UpdateControlsRequest toggles live poll controls by the creator.
type UpdateControlsRequest struct {
	IsLocked        *bool `json:"isLocked,omitempty"`
	IsBlind         *bool `json:"isBlind,omitempty"`
	ResultsRevealed *bool `json:"resultsRevealed,omitempty"`
}

// VoteRequest is the payload for submitting a single vote.
type VoteRequest struct {
	OptionID string `json:"optionId"`
}

// PollOptionView omits per-option counts when Blind Mode hides results from non-owners.
type PollOptionView struct {
	ID    string `json:"id"`
	Text  string `json:"text"`
	Votes *int64 `json:"votes,omitempty"`
}

// PollView is the sanitized API response returned to creators and voters.
type PollView struct {
	ID              string           `json:"id"`
	ShortCode       string           `json:"shortCode"`
	Question        string           `json:"question"`
	Options         []PollOptionView `json:"options"`
	IsLocked        bool             `json:"isLocked"`
	IsBlind         bool             `json:"isBlind"`
	ResultsRevealed bool             `json:"resultsRevealed"`
	ResultsHidden   bool             `json:"resultsHidden"`
	TotalVotes      int64            `json:"totalVotes"`
	ViewerCount     int64            `json:"viewerCount"`
	IsOwner         bool             `json:"isOwner"`
	HasVoted        bool             `json:"hasVoted"`
	VotedOptionID   string           `json:"votedOptionId,omitempty"`
	VoterToken      string           `json:"voterToken,omitempty"`
	CreatedAt       time.Time        `json:"createdAt"`
}

// PollRealtimeEvent is published via Redis Pub/Sub and streamed over SSE.
type PollRealtimeEvent struct {
	Type            string           `json:"type"`
	PollCode        string           `json:"pollCode"`
	TotalVotes      int64            `json:"totalVotes"`
	ViewerCount     int64            `json:"viewerCount"`
	IsLocked        bool             `json:"isLocked"`
	IsBlind         bool             `json:"isBlind"`
	ResultsRevealed bool             `json:"resultsRevealed"`
	ResultsHidden   bool             `json:"resultsHidden,omitempty"`
	OptionCounts    map[string]int64 `json:"optionCounts,omitempty"`
	Timestamp       int64            `json:"timestamp"`
}
