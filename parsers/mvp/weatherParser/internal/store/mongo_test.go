package store

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/chris/weatherparser/internal/model"
)

// Integration tests run only when WP_TEST_MONGO_URI is set, e.g.
//
//	WP_TEST_MONGO_URI=mongodb://localhost:27017 go test ./internal/store/
func connectTest(t *testing.T) *Mongo {
	t.Helper()
	uri := os.Getenv("WP_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("WP_TEST_MONGO_URI not set")
	}
	ctx := context.Background()
	db := fmt.Sprintf("weatherparser_test_%d", time.Now().UnixNano())
	m, err := Connect(ctx, uri, db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = m.db.Drop(context.Background())
		_ = m.Close(context.Background())
	})
	if err := m.EnsureIndexes(ctx); err != nil {
		t.Fatal(err)
	}
	return m
}

func f(v float64) *float64 { return &v }

func TestObservationsUpsertIdempotent(t *testing.T) {
	m := connectTest(t)
	ctx := context.Background()
	t1 := time.Date(2026, 11, 28, 8, 51, 0, 0, time.UTC)
	t2 := t1.Add(time.Hour)
	obs := []model.Observation{
		{ID: "KSTL|" + t1.Format(time.RFC3339), StationID: "KSTL", ObservedAt: t1, TemperatureC: f(3.9),
			Location: model.NewPoint(-90.37, 38.75), Source: model.SourceNWS},
		{ID: "KSTL|" + t2.Format(time.RFC3339), StationID: "KSTL", ObservedAt: t2, TemperatureC: f(3.3),
			Location: model.NewPoint(-90.37, 38.75), Source: model.SourceNWS},
	}
	r, err := m.UpsertObservations(ctx, obs)
	if err != nil {
		t.Fatal(err)
	}
	if r.Inserted != 2 {
		t.Errorf("inserted = %d", r.Inserted)
	}

	obs[1].TemperatureC = f(3.1) // a correction
	r, err = m.UpsertObservations(ctx, obs)
	if err != nil {
		t.Fatal(err)
	}
	if r.Inserted != 0 || r.Modified != 1 {
		t.Errorf("second upsert = %+v, want 0 inserted / 1 modified", r)
	}

	n, _ := m.db.Collection(CollObservations).CountDocuments(ctx, bson.D{})
	if n != 2 {
		t.Errorf("count = %d", n)
	}

	latest, ok, err := m.LatestObservationTime(ctx, "KSTL")
	if err != nil || !ok || !latest.Equal(t2) {
		t.Errorf("latest = %v %v %v", latest, ok, err)
	}
	if _, ok, _ := m.LatestObservationTime(ctx, "KSUS"); ok {
		t.Error("KSUS should have no observations")
	}

	var got model.Observation
	if err := m.db.Collection(CollObservations).FindOne(ctx, bson.D{{Key: "_id", Value: obs[1].ID}}).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if *got.TemperatureC != 3.1 || got.Location.Coordinates[0] != -90.37 || got.DewpointC != nil {
		t.Errorf("round trip = %+v", got)
	}
}

func TestSyncAlertsLifecycle(t *testing.T) {
	m := connectTest(t)
	ctx := context.Background()
	coll := m.db.Collection(CollAlerts)
	t0 := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)

	a := model.Alert{ID: "urn:a", Event: "Wind Advisory", Severity: "Moderate", Active: true, Source: model.SourceNWS, Sent: t0}
	b := model.Alert{ID: "urn:b", Event: "Frost Advisory", Severity: "Minor", Active: true, Source: model.SourceNWS, Sent: t0}

	if _, _, err := m.SyncAlerts(ctx, []model.Alert{a, b}, t0); err != nil {
		t.Fatal(err)
	}
	// Later run: only A still active, and A's headline changed.
	a.Headline = "updated"
	res, deact, err := m.SyncAlerts(ctx, []model.Alert{a}, t0.Add(5*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if res.Inserted != 0 || deact != 1 {
		t.Errorf("res=%+v deactivated=%d", res, deact)
	}

	var docA, docB bson.M
	_ = coll.FindOne(ctx, bson.D{{Key: "_id", Value: "urn:a"}}).Decode(&docA)
	_ = coll.FindOne(ctx, bson.D{{Key: "_id", Value: "urn:b"}}).Decode(&docB)
	first := docA["firstSeenAt"].(bson.DateTime).Time().UTC()
	last := docA["lastSeenAt"].(bson.DateTime).Time().UTC()
	if !first.Equal(t0) || !last.Equal(t0.Add(5*time.Minute)) || docA["headline"] != "updated" {
		t.Errorf("A = %v", docA)
	}
	if docB["active"] != false || docB["inactiveSince"] == nil {
		t.Errorf("B = %v", docB)
	}

	// Empty feed deactivates everything.
	if _, deact, err := m.SyncAlerts(ctx, nil, t0.Add(10*time.Minute)); err != nil || deact != 1 {
		t.Errorf("empty sync: deact=%d err=%v", deact, err)
	}
}

func TestStationsNearQuery(t *testing.T) {
	m := connectTest(t)
	ctx := context.Background()
	_, err := m.UpsertStations(ctx, []model.Station{
		{ID: "KSTL", Name: "Lambert", Location: model.NewPoint(-90.37, 38.75), Source: model.SourceNWS},
		{ID: "KSUS", Name: "Spirit", Location: model.NewPoint(-90.65, 38.66), Source: model.SourceNWS},
		{ID: "KCPS", Name: "Downtown", Location: model.NewPoint(-90.16, 38.57), Source: model.SourceNWS},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Nearest station to Ellisville, MO should be Spirit of St. Louis.
	cur, err := m.db.Collection(CollStations).Find(ctx, bson.D{{Key: "location", Value: bson.D{
		{Key: "$near", Value: bson.D{{Key: "$geometry", Value: model.NewPoint(-90.5871, 38.5925)}}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	var got []model.Station
	if err := cur.All(ctx, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].ID != "KSUS" {
		t.Errorf("near order = %v", got)
	}
}
