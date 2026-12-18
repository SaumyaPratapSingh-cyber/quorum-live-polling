package store

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// VotePersistJob represents a validated Redis vote to be durably persisted in MongoDB.
type VotePersistJob struct {
	PollID    primitive.ObjectID
	OptionID  string
	VoterHash string
}

// VotePersister asynchronously flushes accepted votes into MongoDB with graceful shutdown draining.
type VotePersister struct {
	mongo *MongoStore
	jobs  chan VotePersistJob
	wg    sync.WaitGroup
}

// NewVotePersister starts background worker goroutines that write accepted votes to MongoDB.
func NewVotePersister(mongo *MongoStore, workers int, queueSize int) *VotePersister {
	if workers < 1 {
		workers = 2
	}
	if queueSize < 64 {
		queueSize = 512
	}

	vp := &VotePersister{
		mongo: mongo,
		jobs:  make(chan VotePersistJob, queueSize),
	}

	for i := 0; i < workers; i++ {
		vp.wg.Add(1)
		go vp.worker()
	}
	return vp
}

func (vp *VotePersister) worker() {
	defer vp.wg.Done()
	for job := range vp.jobs {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := vp.mongo.PersistVote(ctx, job.PollID, job.OptionID, job.VoterHash)
		cancel()
		if err != nil && !errors.Is(err, ErrDuplicateVote) {
			log.Printf("[persister] failed to persist vote for poll %s: %v", job.PollID.Hex(), err)
		}
	}
}

// Enqueue queues a vote for async persistence, falling back to synchronous write if the buffer is full.
func (vp *VotePersister) Enqueue(job VotePersistJob) {
	select {
	case vp.jobs <- job:
	default:
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := vp.mongo.PersistVote(ctx, job.PollID, job.OptionID, job.VoterHash); err != nil && !errors.Is(err, ErrDuplicateVote) {
			log.Printf("[persister] fallback write failed for poll %s: %v", job.PollID.Hex(), err)
		}
	}
}

// Close closes the job channel and waits for all queued votes to flush to MongoDB.
func (vp *VotePersister) Close() {
	close(vp.jobs)
	vp.wg.Wait()
}
