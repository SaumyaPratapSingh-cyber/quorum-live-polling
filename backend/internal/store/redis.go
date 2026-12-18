package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"livepoll-backend/internal/models"

	"github.com/redis/go-redis/v9"
)

const (
	RealtimePubSubChannel = "livepoll:events"
	pollCacheTTL          = 24 * time.Hour
)

var (
	ErrPollNotHydrated = errors.New("poll cache not hydrated")
	ErrPollLocked      = errors.New("poll is locked")
	ErrInvalidOption   = errors.New("invalid poll option")
)

// castVoteScript validates poll hydration, lock status, option existence, and voter uniqueness atomically,
// then publishes the live update to Redis Pub/Sub in the exact same single-threaded step to prevent out-of-order broadcasts.
var castVoteScript = redis.NewScript(`
if redis.call("HGET", KEYS[1], "hydrated") ~= "1" then
	return {"ERR", "NOT_HYDRATED"}
end
if redis.call("HGET", KEYS[1], "locked") == "1" then
	return {"ERR", "POLL_LOCKED"}
end
if redis.call("HEXISTS", KEYS[2], ARGV[2]) == 0 then
	return {"ERR", "INVALID_OPTION"}
end
if redis.call("HEXISTS", KEYS[3], ARGV[1]) == 1 then
	return {"ERR", "ALREADY_VOTED"}
end

redis.call("HSET", KEYS[3], ARGV[1], ARGV[2])
redis.call("HINCRBY", KEYS[2], ARGV[2], 1)

redis.call("EXPIRE", KEYS[1], tonumber(ARGV[3]))
redis.call("EXPIRE", KEYS[2], tonumber(ARGV[3]))
redis.call("EXPIRE", KEYS[3], tonumber(ARGV[3]))

local countsFlat = redis.call("HGETALL", KEYS[2])
local countsMap = {}
local total = 0
for i = 1, #countsFlat, 2 do
	local n = tonumber(countsFlat[i + 1])
	countsMap[countsFlat[i]] = n
	total = total + n
end

local metaFlat = redis.call("HGETALL", KEYS[1])
local meta = {}
for i = 1, #metaFlat, 2 do
	meta[metaFlat[i]] = metaFlat[i + 1]
end

local payload = cjson.encode({
	type = "vote_update",
	pollCode = meta["code"],
	totalVotes = total,
	viewerCount = 0,
	isLocked = (meta["locked"] == "1"),
	isBlind = (meta["blind"] == "1"),
	resultsRevealed = (meta["revealed"] == "1"),
	resultsHidden = (meta["blind"] == "1" and meta["revealed"] ~= "1"),
	optionCounts = countsMap,
	timestamp = tonumber(ARGV[5])
})
redis.call("PUBLISH", ARGV[4], payload)

return {"OK", countsFlat, meta["locked"], meta["blind"], meta["revealed"]}
`)

// RedisPollSnapshot holds live cached state read from Redis.
type RedisPollSnapshot struct {
	Counts          map[string]int64
	TotalVotes      int64
	IsLocked        bool
	IsBlind         bool
	ResultsRevealed bool
	VotedOptionID   string
}

// RedisStore manages atomic vote counting, voter guards, cache hydration, and Pub/Sub in Redis.
type RedisStore struct {
	client     *redis.Client
	hydrateMu  sync.Mutex
	pollLocks  map[string]*sync.Mutex
}

// NewRedisStore parses REDIS_URL, connects, and pings Redis.
func NewRedisStore(ctx context.Context, redisURL string) (*RedisStore, error) {
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("invalid REDIS_URL: %w", err)
	}
	client := redis.NewClient(opts)

	pingCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		return nil, err
	}

	return &RedisStore{
		client:    client,
		pollLocks: make(map[string]*sync.Mutex),
	}, nil
}

func (r *RedisStore) Client() *redis.Client {
	return r.client
}

func (r *RedisStore) Ping(ctx context.Context) error {
	return r.client.Ping(ctx).Err()
}

func (r *RedisStore) Close() error {
	return r.client.Close()
}

func (r *RedisStore) metaKey(pollID string) string   { return "poll:meta:" + pollID }
func (r *RedisStore) countsKey(pollID string) string { return "poll:counts:" + pollID }
func (r *RedisStore) votersKey(pollID string) string { return "poll:voters:" + pollID }

func (r *RedisStore) getHydrateLock(pollID string) *sync.Mutex {
	r.hydrateMu.Lock()
	defer r.hydrateMu.Unlock()
	mu, ok := r.pollLocks[pollID]
	if !ok {
		mu = &sync.Mutex{}
		r.pollLocks[pollID] = mu
	}
	return mu
}

// HydratePoll populates Redis hashes from MongoDB if not already hydrated.
func (r *RedisStore) HydratePoll(ctx context.Context, poll *models.Poll, voters map[string]string) error {
	pollID := poll.ID.Hex()
	mu := r.getHydrateLock(pollID)
	mu.Lock()
	defer mu.Unlock()

	hydrated, err := r.client.HGet(ctx, r.metaKey(pollID), "hydrated").Result()
	if err == nil && hydrated == "1" {
		return nil
	}

	pipe := r.client.TxPipeline()
	pipe.Del(ctx, r.metaKey(pollID), r.countsKey(pollID), r.votersKey(pollID))

	pipe.HSet(ctx, r.metaKey(pollID), map[string]any{
		"code":     poll.ShortCode,
		"locked":   boolStr(poll.IsLocked),
		"blind":    boolStr(poll.IsBlind),
		"revealed": boolStr(poll.ResultsRevealed),
		"hydrated": "1",
	})
	pipe.Expire(ctx, r.metaKey(pollID), pollCacheTTL)

	countFields := make(map[string]any, len(poll.Options))
	for _, opt := range poll.Options {
		countFields[opt.ID] = opt.Votes
	}
	if len(countFields) > 0 {
		pipe.HSet(ctx, r.countsKey(pollID), countFields)
		pipe.Expire(ctx, r.countsKey(pollID), pollCacheTTL)
	}

	if len(voters) > 0 {
		voterFields := make(map[string]any, len(voters))
		for k, v := range voters {
			voterFields[k] = v
		}
		pipe.HSet(ctx, r.votersKey(pollID), voterFields)
		pipe.Expire(ctx, r.votersKey(pollID), pollCacheTTL)
	}

	_, err = pipe.Exec(ctx)
	return err
}

// GetPollSnapshot reads live tallies, flags, and optional voter choice from Redis.
func (r *RedisStore) GetPollSnapshot(ctx context.Context, pollID, voterHash string) (*RedisPollSnapshot, error) {
	pipe := r.client.Pipeline()
	metaCmd := pipe.HGetAll(ctx, r.metaKey(pollID))
	countsCmd := pipe.HGetAll(ctx, r.countsKey(pollID))
	var voterCmd *redis.StringCmd
	if voterHash != "" {
		voterCmd = pipe.HGet(ctx, r.votersKey(pollID), voterHash)
	}
	_, err := pipe.Exec(ctx)
	if err != nil && !errors.Is(err, redis.Nil) {
		return nil, err
	}

	meta := metaCmd.Val()
	if meta["hydrated"] != "1" {
		return nil, ErrPollNotHydrated
	}

	rawCounts := countsCmd.Val()
	counts := make(map[string]int64, len(rawCounts))
	var total int64
	for optID, valStr := range rawCounts {
		n, _ := strconv.ParseInt(valStr, 10, 64)
		counts[optID] = n
		total += n
	}

	snap := &RedisPollSnapshot{
		Counts:          counts,
		TotalVotes:      total,
		IsLocked:        meta["locked"] == "1",
		IsBlind:         meta["blind"] == "1",
		ResultsRevealed: meta["revealed"] == "1",
	}
	if voterCmd != nil {
		if choice, err := voterCmd.Result(); err == nil {
			snap.VotedOptionID = choice
		}
	}
	return snap, nil
}

// CastVote executes an atomic vote in Redis, publishes the ordered Pub/Sub update, and returns a live snapshot.
func (r *RedisStore) CastVote(ctx context.Context, pollID, voterHash, optionID string) (*RedisPollSnapshot, error) {
	ttlSeconds := strconv.FormatInt(int64(pollCacheTTL.Seconds()), 10)
	nowMs := strconv.FormatInt(time.Now().UTC().UnixMilli(), 10)
	res, err := castVoteScript.Run(
		ctx,
		r.client,
		[]string{r.metaKey(pollID), r.countsKey(pollID), r.votersKey(pollID)},
		voterHash,
		optionID,
		ttlSeconds,
		RealtimePubSubChannel,
		nowMs,
	).Result()
	if err != nil {
		return nil, err
	}

	arr, ok := res.([]any)
	if !ok || len(arr) < 2 {
		return nil, errors.New("unexpected redis lua response")
	}

	status, _ := arr[0].(string)
	if status != "OK" {
		code, _ := arr[1].(string)
		switch code {
		case "NOT_HYDRATED":
			return nil, ErrPollNotHydrated
		case "POLL_LOCKED":
			return nil, ErrPollLocked
		case "INVALID_OPTION":
			return nil, ErrInvalidOption
		case "ALREADY_VOTED":
			return nil, ErrDuplicateVote
		default:
			return nil, fmt.Errorf("redis vote error: %s", code)
		}
	}

	if len(arr) < 5 {
		return nil, errors.New("incomplete snapshot payload from redis lua")
	}

	flatCounts, ok := arr[1].([]any)
	if !ok {
		return nil, errors.New("unexpected counts payload from redis lua")
	}

	counts := make(map[string]int64, len(flatCounts)/2)
	var total int64
	for i := 0; i+1 < len(flatCounts); i += 2 {
		optKey := fmt.Sprint(flatCounts[i])
		cnt, _ := strconv.ParseInt(fmt.Sprint(flatCounts[i+1]), 10, 64)
		counts[optKey] = cnt
		total += cnt
	}

	return &RedisPollSnapshot{
		Counts:          counts,
		TotalVotes:      total,
		IsLocked:        fmt.Sprint(arr[2]) == "1",
		IsBlind:         fmt.Sprint(arr[3]) == "1",
		ResultsRevealed: fmt.Sprint(arr[4]) == "1",
		VotedOptionID:   optionID,
	}, nil
}

// UpdateMeta updates live lock/blind/revealed flags in Redis if hydrated.
func (r *RedisStore) UpdateMeta(ctx context.Context, poll *models.Poll) error {
	pollID := poll.ID.Hex()
	exists, err := r.client.Exists(ctx, r.metaKey(pollID)).Result()
	if err != nil || exists == 0 {
		return err
	}
	pipe := r.client.TxPipeline()
	pipe.HSet(ctx, r.metaKey(pollID), map[string]any{
		"locked":   boolStr(poll.IsLocked),
		"blind":    boolStr(poll.IsBlind),
		"revealed": boolStr(poll.ResultsRevealed),
	})
	pipe.Expire(ctx, r.metaKey(pollID), pollCacheTTL)
	_, err = pipe.Exec(ctx)
	return err
}

// DeletePollCache clears all Redis keys associated with a deleted poll.
func (r *RedisStore) DeletePollCache(ctx context.Context, pollID string) error {
	return r.client.Del(ctx, r.metaKey(pollID), r.countsKey(pollID), r.votersKey(pollID)).Err()
}

// PublishEvent pushes a real-time poll event onto Redis Pub/Sub.
func (r *RedisStore) PublishEvent(ctx context.Context, event models.PollRealtimeEvent) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	return r.client.Publish(ctx, RealtimePubSubChannel, payload).Err()
}

func boolStr(v bool) string {
	if v {
		return "1"
	}
	return "0"
}
