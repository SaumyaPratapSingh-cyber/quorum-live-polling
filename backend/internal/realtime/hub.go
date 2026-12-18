package realtime

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"livepoll-backend/internal/models"
	"livepoll-backend/internal/store"
)

// Subscriber represents one active SSE stream listening to a poll.
type Subscriber struct {
	PollCode string
	IsOwner  bool
	Ch       chan models.PollRealtimeEvent
	closed   bool
}

// Hub subscribes to Redis Pub/Sub and fans out live events to SSE clients.
type Hub struct {
	mu          sync.RWMutex
	subscribers map[string]map[*Subscriber]struct{}
	redis       *store.RedisStore
}

// NewHub constructs a real-time fan-out hub backed by Redis Pub/Sub.
func NewHub(redis *store.RedisStore) *Hub {
	return &Hub{
		subscribers: make(map[string]map[*Subscriber]struct{}),
		redis:       redis,
	}
}

// Run listens on the Redis Pub/Sub channel and dispatches incoming events until ctx is cancelled.
func (h *Hub) Run(ctx context.Context) {
	backoff := 500 * time.Millisecond
	for {
		if ctx.Err() != nil {
			return
		}

		pubsub := h.redis.Client().Subscribe(ctx, store.RealtimePubSubChannel)
		_, err := pubsub.Receive(ctx)
		if err != nil {
			_ = pubsub.Close()
			log.Printf("[realtime] redis subscribe error: %v (retrying in %s)", err, backoff)
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			if backoff < 5*time.Second {
				backoff *= 2
			}
			continue
		}

		backoff = 500 * time.Millisecond
		ch := pubsub.Channel()

	loop:
		for {
			select {
			case <-ctx.Done():
				_ = pubsub.Close()
				return
			case msg, ok := <-ch:
				if !ok {
					_ = pubsub.Close()
					break loop
				}
				var evt models.PollRealtimeEvent
				if err := json.Unmarshal([]byte(msg.Payload), &evt); err != nil {
					log.Printf("[realtime] invalid event payload: %v", err)
					continue
				}
				h.dispatch(evt)
			}
		}
	}
}

// Register adds an SSE subscriber and returns the updated active viewer count for the poll.
func (h *Hub) Register(pollCode string, isOwner bool) (*Subscriber, int64) {
	sub := &Subscriber{
		PollCode: pollCode,
		IsOwner:  isOwner,
		Ch:       make(chan models.PollRealtimeEvent, 32),
	}

	h.mu.Lock()
	if h.subscribers[pollCode] == nil {
		h.subscribers[pollCode] = make(map[*Subscriber]struct{})
	}
	h.subscribers[pollCode][sub] = struct{}{}
	count := int64(len(h.subscribers[pollCode]))
	h.mu.Unlock()

	return sub, count
}

// Unregister removes an SSE subscriber and returns the updated active viewer count.
func (h *Hub) Unregister(sub *Subscriber) int64 {
	h.mu.Lock()
	defer h.mu.Unlock()

	subs := h.subscribers[sub.PollCode]
	if subs != nil {
		delete(subs, sub)
		if len(subs) == 0 {
			delete(h.subscribers, sub.PollCode)
		}
	}
	if !sub.closed {
		sub.closed = true
		close(sub.Ch)
	}
	return int64(len(h.subscribers[sub.PollCode]))
}

// ViewerCount returns how many active live streams are open for a poll.
func (h *Hub) ViewerCount(pollCode string) int64 {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return int64(len(h.subscribers[pollCode]))
}

// BroadcastViewerCount sends an updated live viewer count directly to subscribers of a poll.
func (h *Hub) BroadcastViewerCount(pollCode string, viewerCount int64) {
	h.dispatch(models.PollRealtimeEvent{
		Type:        "viewer_update",
		PollCode:    pollCode,
		ViewerCount: viewerCount,
		Timestamp:   time.Now().UTC().UnixMilli(),
	})
}

func (h *Hub) dispatch(evt models.PollRealtimeEvent) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	subs := h.subscribers[evt.PollCode]
	if len(subs) == 0 {
		return
	}

	viewerCount := int64(len(subs))
	if evt.ViewerCount == 0 {
		evt.ViewerCount = viewerCount
	}

	hideFromAudience := evt.IsBlind && !evt.ResultsRevealed
	var maskedEvt models.PollRealtimeEvent
	if hideFromAudience {
		maskedEvt = evt
		maskedEvt.OptionCounts = nil
		maskedEvt.ResultsHidden = true
	}

	for sub := range subs {
		if sub.closed {
			continue
		}
		payload := evt
		if hideFromAudience && !sub.IsOwner {
			payload = maskedEvt
		}
		// Non-blocking send so one slow client never stalls other live viewers.
		select {
		case sub.Ch <- payload:
		default:
		}
	}
}
