// Package store persists normalized weather documents in MongoDB.
// Every write is an idempotent upsert keyed on a deterministic _id, so the
// ingester can be re-run or overlap its fetch windows safely.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/chris/weatherparser/internal/model"
)

const (
	CollStations     = "stations"
	CollObservations = "observations"
	CollForecasts    = "forecasts"
	CollAlerts       = "alerts"
)

// Mongo is the MongoDB-backed store.
type Mongo struct {
	client *mongo.Client
	db     *mongo.Database
}

// Connect opens a client and verifies the server is reachable.
func Connect(ctx context.Context, uri, dbName string) (*Mongo, error) {
	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		return nil, fmt.Errorf("mongo connect: %w", err)
	}
	if err := client.Ping(ctx, nil); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, fmt.Errorf("mongo ping: %w", err)
	}
	return &Mongo{client: client, db: client.Database(dbName)}, nil
}

func (m *Mongo) Close(ctx context.Context) error { return m.client.Disconnect(ctx) }

// Database exposes the underlying database (handy for tests and a future API).
func (m *Mongo) Database() *mongo.Database { return m.db }

// EnsureIndexes creates the indexes queries will rely on. Safe to call on every start.
func (m *Mongo) EnsureIndexes(ctx context.Context) error {
	specs := map[string][]mongo.IndexModel{
		CollStations: {
			{Keys: bson.D{{Key: "location", Value: "2dsphere"}}},
		},
		CollObservations: {
			{Keys: bson.D{{Key: "stationId", Value: 1}, {Key: "observedAt", Value: -1}}},
			{Keys: bson.D{{Key: "observedAt", Value: -1}}},
			{Keys: bson.D{{Key: "location", Value: "2dsphere"}}},
		},
		CollForecasts: {
			{Keys: bson.D{{Key: "gridId", Value: 1}, {Key: "kind", Value: 1}, {Key: "startTime", Value: 1}}},
		},
		CollAlerts: {
			{Keys: bson.D{{Key: "active", Value: 1}, {Key: "expires", Value: 1}}},
			{Keys: bson.D{{Key: "sent", Value: -1}}},
		},
	}
	for coll, idx := range specs {
		if _, err := m.db.Collection(coll).Indexes().CreateMany(ctx, idx); err != nil {
			return fmt.Errorf("indexes on %s: %w", coll, err)
		}
	}
	return nil
}

// WriteResult summarizes a bulk upsert.
type WriteResult struct {
	Inserted int64 // new documents
	Modified int64 // existing documents that changed
}

func replaceAll[T any](ctx context.Context, coll *mongo.Collection, docs []T, id func(T) string) (WriteResult, error) {
	if len(docs) == 0 {
		return WriteResult{}, nil
	}
	models := make([]mongo.WriteModel, 0, len(docs))
	for _, d := range docs {
		models = append(models, mongo.NewReplaceOneModel().
			SetFilter(bson.D{{Key: "_id", Value: id(d)}}).
			SetReplacement(d).
			SetUpsert(true))
	}
	res, err := coll.BulkWrite(ctx, models, options.BulkWrite().SetOrdered(false))
	if res == nil {
		return WriteResult{}, err
	}
	return WriteResult{Inserted: res.UpsertedCount, Modified: res.ModifiedCount}, err
}

func (m *Mongo) UpsertStations(ctx context.Context, s []model.Station) (WriteResult, error) {
	return replaceAll(ctx, m.db.Collection(CollStations), s, func(x model.Station) string { return x.ID })
}

func (m *Mongo) UpsertObservations(ctx context.Context, o []model.Observation) (WriteResult, error) {
	return replaceAll(ctx, m.db.Collection(CollObservations), o, func(x model.Observation) string { return x.ID })
}

func (m *Mongo) UpsertForecastPeriods(ctx context.Context, p []model.ForecastPeriod) (WriteResult, error) {
	return replaceAll(ctx, m.db.Collection(CollForecasts), p, func(x model.ForecastPeriod) string { return x.ID })
}

// LatestObservationTime returns the newest stored observedAt for a station.
func (m *Mongo) LatestObservationTime(ctx context.Context, stationID string) (time.Time, bool, error) {
	var doc struct {
		ObservedAt time.Time `bson:"observedAt"`
	}
	err := m.db.Collection(CollObservations).FindOne(ctx,
		bson.D{{Key: "stationId", Value: stationID}},
		options.FindOne().
			SetSort(bson.D{{Key: "observedAt", Value: -1}}).
			SetProjection(bson.D{{Key: "observedAt", Value: 1}}),
	).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	return doc.ObservedAt, true, nil
}

// SyncAlerts upserts the currently active alerts (keeping firstSeenAt from the
// first time each was seen) and marks any previously active alert that is no
// longer in the feed as inactive.
func (m *Mongo) SyncAlerts(ctx context.Context, alerts []model.Alert, now time.Time) (WriteResult, int64, error) {
	coll := m.db.Collection(CollAlerts)
	now = now.UTC()

	var res WriteResult
	ids := make([]string, 0, len(alerts))
	if len(alerts) > 0 {
		models := make([]mongo.WriteModel, 0, len(alerts))
		for _, a := range alerts {
			set, err := toSetDoc(a)
			if err != nil {
				return WriteResult{}, 0, err
			}
			set["lastSeenAt"] = now
			models = append(models, mongo.NewUpdateOneModel().
				SetFilter(bson.D{{Key: "_id", Value: a.ID}}).
				SetUpdate(bson.D{
					{Key: "$set", Value: set},
					{Key: "$setOnInsert", Value: bson.D{{Key: "firstSeenAt", Value: now}}},
					{Key: "$unset", Value: bson.D{{Key: "inactiveSince", Value: ""}}},
				}).
				SetUpsert(true))
			ids = append(ids, a.ID)
		}
		r, err := coll.BulkWrite(ctx, models, options.BulkWrite().SetOrdered(false))
		if err != nil {
			return WriteResult{}, 0, fmt.Errorf("upsert alerts: %w", err)
		}
		res = WriteResult{Inserted: r.UpsertedCount, Modified: r.ModifiedCount}
	}

	r, err := coll.UpdateMany(ctx,
		bson.D{{Key: "active", Value: true}, {Key: "_id", Value: bson.D{{Key: "$nin", Value: ids}}}},
		bson.D{{Key: "$set", Value: bson.D{{Key: "active", Value: false}, {Key: "inactiveSince", Value: now}}}},
	)
	if err != nil {
		return res, 0, fmt.Errorf("deactivate alerts: %w", err)
	}
	return res, r.ModifiedCount, nil
}

// toSetDoc marshals v to a document suitable for $set (without _id, which is immutable).
func toSetDoc(v any) (bson.M, error) {
	raw, err := bson.Marshal(v)
	if err != nil {
		return nil, err
	}
	var m bson.M
	if err := bson.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	delete(m, "_id")
	return m, nil
}
