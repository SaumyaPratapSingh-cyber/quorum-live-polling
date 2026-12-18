package store

import (
	"context"
	"errors"
	"time"

	"livepoll-backend/internal/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/readpref"
)

var (
	ErrDuplicateEmail = errors.New("email already registered")
	ErrNotFound       = errors.New("resource not found")
	ErrForbidden      = errors.New("not authorized for this resource")
	ErrDuplicateVote  = errors.New("already voted")
)

// MongoStore manages durable persistence in MongoDB.
type MongoStore struct {
	client *mongo.Client
	db     *mongo.Database
	users  *mongo.Collection
	polls  *mongo.Collection
	votes  *mongo.Collection
}

// NewMongoStore connects to MongoDB, pings it, and ensures required indexes exist.
func NewMongoStore(ctx context.Context, uri, dbName string) (*MongoStore, error) {
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri).SetConnectTimeout(10*time.Second))
	if err != nil {
		return nil, err
	}

	pingCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx, readpref.Primary()); err != nil {
		return nil, err
	}

	db := client.Database(dbName)
	ms := &MongoStore{
		client: client,
		db:     db,
		users:  db.Collection("users"),
		polls:  db.Collection("polls"),
		votes:  db.Collection("votes"),
	}

	if err := ms.ensureIndexes(ctx); err != nil {
		return nil, err
	}
	return ms, nil
}

func (m *MongoStore) ensureIndexes(ctx context.Context) error {
	idxCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	if _, err := m.users.Indexes().CreateOne(idxCtx, mongo.IndexModel{
		Keys:    bson.D{{Key: "email", Value: 1}},
		Options: options.Index().SetUnique(true),
	}); err != nil {
		return err
	}

	if _, err := m.polls.Indexes().CreateMany(idxCtx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "shortCode", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
		{
			Keys: bson.D{{Key: "creatorId", Value: 1}, {Key: "createdAt", Value: -1}},
		},
	}); err != nil {
		return err
	}

	if _, err := m.votes.Indexes().CreateOne(idxCtx, mongo.IndexModel{
		Keys:    bson.D{{Key: "pollId", Value: 1}, {Key: "voterHash", Value: 1}},
		Options: options.Index().SetUnique(true),
	}); err != nil {
		return err
	}

	return nil
}

func (m *MongoStore) Ping(ctx context.Context) error {
	return m.client.Ping(ctx, readpref.Primary())
}

func (m *MongoStore) Close(ctx context.Context) error {
	return m.client.Disconnect(ctx)
}

func (m *MongoStore) CreateUser(ctx context.Context, user *models.User) error {
	user.ID = primitive.NewObjectID()
	user.CreatedAt = time.Now().UTC()
	_, err := m.users.InsertOne(ctx, user)
	if mongo.IsDuplicateKeyError(err) {
		return ErrDuplicateEmail
	}
	return err
}

func (m *MongoStore) FindUserByEmail(ctx context.Context, email string) (*models.User, error) {
	var user models.User
	err := m.users.FindOne(ctx, bson.M{"email": email}).Decode(&user)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (m *MongoStore) FindUserByID(ctx context.Context, userID string) (*models.User, error) {
	oid, err := primitive.ObjectIDFromHex(userID)
	if err != nil {
		return nil, ErrNotFound
	}
	var user models.User
	err = m.users.FindOne(ctx, bson.M{"_id": oid}).Decode(&user)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (m *MongoStore) CreatePoll(ctx context.Context, poll *models.Poll) error {
	now := time.Now().UTC()
	poll.ID = primitive.NewObjectID()
	poll.CreatedAt = now
	poll.UpdatedAt = now
	_, err := m.polls.InsertOne(ctx, poll)
	return err
}

func (m *MongoStore) GetPollByCode(ctx context.Context, code string) (*models.Poll, error) {
	var poll models.Poll
	err := m.polls.FindOne(ctx, bson.M{"shortCode": code}).Decode(&poll)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &poll, nil
}

func (m *MongoStore) GetPollsByCreator(ctx context.Context, creatorID string) ([]models.Poll, error) {
	oid, err := primitive.ObjectIDFromHex(creatorID)
	if err != nil {
		return nil, ErrNotFound
	}

	opts := options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}).SetLimit(100)
	cur, err := m.polls.Find(ctx, bson.M{"creatorId": oid}, opts)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	polls := make([]models.Poll, 0)
	if err := cur.All(ctx, &polls); err != nil {
		return nil, err
	}
	return polls, nil
}

func (m *MongoStore) UpdatePollControls(ctx context.Context, code, creatorID string, req models.UpdateControlsRequest) (*models.Poll, error) {
	oid, err := primitive.ObjectIDFromHex(creatorID)
	if err != nil {
		return nil, ErrForbidden
	}

	existing, err := m.GetPollByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	if existing.CreatorID != oid {
		return nil, ErrForbidden
	}

	setFields := bson.M{"updatedAt": time.Now().UTC()}
	if req.IsLocked != nil {
		setFields["isLocked"] = *req.IsLocked
	}
	if req.IsBlind != nil {
		setFields["isBlind"] = *req.IsBlind
		// When turning blind mode off, results are visible.
		if !*req.IsBlind && req.ResultsRevealed == nil {
			setFields["resultsRevealed"] = true
		}
	}
	if req.ResultsRevealed != nil {
		setFields["resultsRevealed"] = *req.ResultsRevealed
	}

	after := options.After
	var updated models.Poll
	err = m.polls.FindOneAndUpdate(
		ctx,
		bson.M{"_id": existing.ID, "creatorId": oid},
		bson.M{"$set": setFields},
		options.FindOneAndUpdate().SetReturnDocument(after),
	).Decode(&updated)
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

func (m *MongoStore) DeletePoll(ctx context.Context, code, creatorID string) (*models.Poll, error) {
	oid, err := primitive.ObjectIDFromHex(creatorID)
	if err != nil {
		return nil, ErrForbidden
	}

	existing, err := m.GetPollByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	if existing.CreatorID != oid {
		return nil, ErrForbidden
	}

	res, err := m.polls.DeleteOne(ctx, bson.M{"_id": existing.ID, "creatorId": oid})
	if err != nil {
		return nil, err
	}
	if res.DeletedCount == 0 {
		return nil, ErrNotFound
	}

	_, _ = m.votes.DeleteMany(ctx, bson.M{"pollId": existing.ID})
	return existing, nil
}

// PersistVote records a vote document durably and increments the option count in MongoDB.
func (m *MongoStore) PersistVote(ctx context.Context, pollID primitive.ObjectID, optionID, voterHash string) error {
	record := models.VoteRecord{
		ID:        primitive.NewObjectID(),
		PollID:    pollID,
		OptionID:  optionID,
		VoterHash: voterHash,
		CreatedAt: time.Now().UTC(),
	}
	_, err := m.votes.InsertOne(ctx, record)
	if mongo.IsDuplicateKeyError(err) {
		return ErrDuplicateVote
	}
	if err != nil {
		return err
	}

	_, err = m.polls.UpdateOne(
		ctx,
		bson.M{"_id": pollID, "options.id": optionID},
		bson.M{
			"$inc": bson.M{
				"options.$.votes": 1,
				"totalVotes":      1,
			},
			"$set": bson.M{"updatedAt": time.Now().UTC()},
		},
	)
	return err
}

// GetPollVoterHashes loads voterHash -> optionID for Redis hydration after a cold restart.
func (m *MongoStore) GetPollVoterHashes(ctx context.Context, pollID primitive.ObjectID) (map[string]string, error) {
	cur, err := m.votes.Find(ctx, bson.M{"pollId": pollID}, options.Find().SetProjection(bson.M{"voterHash": 1, "optionId": 1}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	voters := make(map[string]string)
	for cur.Next(ctx) {
		var rec models.VoteRecord
		if err := cur.Decode(&rec); err != nil {
			return nil, err
		}
		voters[rec.VoterHash] = rec.OptionID
	}
	return voters, cur.Err()
}
