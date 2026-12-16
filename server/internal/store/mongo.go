package store

import (
	"context"
	"errors"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type mongoRepo[T Doc] struct{ c *mongo.Collection }

func (r mongoRepo[T]) Get(ctx context.Context, id string) (T, error) {
	var d T
	err := r.c.FindOne(ctx, bson.M{"_id": id}).Decode(&d)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return d, ErrNotFound
	}
	return d, err
}

func (r mongoRepo[T]) Put(ctx context.Context, d T) error {
	_, err := r.c.ReplaceOne(ctx, bson.M{"_id": d.GetID()}, d, options.Replace().SetUpsert(true))
	return err
}

func (r mongoRepo[T]) Delete(ctx context.Context, id string) error {
	res, err := r.c.DeleteOne(ctx, bson.M{"_id": id})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return ErrNotFound
	}
	return nil
}

func (r mongoRepo[T]) Find(ctx context.Context, f Filter) ([]T, error) {
	q := bson.M{}
	for k, vs := range f {
		q[k] = bson.M{"$in": vs}
	}
	cur, err := r.c.Find(ctx, q, options.Find().SetSort(bson.D{{Key: "_id", Value: 1}}))
	if err != nil {
		return nil, err
	}
	var out []T
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// NewMongo connects and ensures indexes.
func NewMongo(ctx context.Context, uri, dbName string) (*Store, error) {
	cl, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		return nil, err
	}
	if err := cl.Ping(ctx, nil); err != nil {
		return nil, fmt.Errorf("mongo ping: %w", err)
	}
	db := cl.Database(dbName)
	s := &Store{
		Users: mongoRepo[userT]{db.Collection("users")}, Challenges: mongoRepo[challengeT]{db.Collection("login_challenges")},
		Sessions: mongoRepo[sessionT]{db.Collection("sessions")}, Pairings: mongoRepo[pairingT]{db.Collection("pairings")},
		Queues: mongoRepo[queueT]{db.Collection("queues")}, Stations: mongoRepo[stationT]{db.Collection("stations")},
		Andons: mongoRepo[andonT]{db.Collection("andons")}, Tickets: mongoRepo[ticketT]{db.Collection("tickets")},
		TicketEvents: mongoRepo[eventT]{db.Collection("ticket_events")}, Notifications: mongoRepo[notifT]{db.Collection("notification_log")},
		Shifts: mongoRepo[shiftT]{db.Collection("shifts")}, Calendars: mongoRepo[calT]{db.Collection("calendars")},
		Timers: mongoRepo[timerT]{db.Collection("timers")}, TimerRuns: mongoRepo[runT]{db.Collection("timer_runs")},
		Lines: mongoRepo[lineT]{db.Collection("lines")}, Channels: mongoRepo[chanT]{db.Collection("channels")},
		Audit: mongoRepo[auditT]{db.Collection("audit_log")}, Outbox: mongoRepo[outboxT]{db.Collection("outbox")},
		Groups: mongoRepo[groupT]{db.Collection("groups")}, Attachments: mongoRepo[attachT]{db.Collection("attachments")}, Settings: mongoRepo[settingsT]{db.Collection("settings")}, DocRoutes: mongoRepo[routeT]{db.Collection("doc_routes")}, Docs: mongoRepo[docT]{db.Collection("docs")},
		Close: cl.Disconnect,
	}
	idx := []struct {
		coll string
		m    mongo.IndexModel
	}{
		{"users", mongo.IndexModel{Keys: bson.D{{Key: "email", Value: 1}}, Options: options.Index().SetUnique(true)}},
		{"login_challenges", mongo.IndexModel{Keys: bson.D{{Key: "expiresAt", Value: 1}}, Options: options.Index().SetExpireAfterSeconds(3600)}},
		{"sessions", mongo.IndexModel{Keys: bson.D{{Key: "expiresAt", Value: 1}}, Options: options.Index().SetExpireAfterSeconds(0)}},
		{"pairings", mongo.IndexModel{Keys: bson.D{{Key: "expiresAt", Value: 1}}, Options: options.Index().SetExpireAfterSeconds(0)}},
		{"tickets", mongo.IndexModel{Keys: bson.D{{Key: "status", Value: 1}, {Key: "queueId", Value: 1}}}},
		{"tickets", mongo.IndexModel{Keys: bson.D{{Key: "stationId", Value: 1}, {Key: "status", Value: 1}}}},
		{"ticket_events", mongo.IndexModel{Keys: bson.D{{Key: "ticketId", Value: 1}, {Key: "at", Value: 1}}}},
		{"ticket_events", mongo.IndexModel{Keys: bson.D{{Key: "at", Value: 1}}}},
		{"timer_runs", mongo.IndexModel{Keys: bson.D{{Key: "startedAt", Value: 1}}}},
		{"audit_log", mongo.IndexModel{Keys: bson.D{{Key: "collection", Value: 1}, {Key: "docId", Value: 1}, {Key: "at", Value: -1}}}},
		{"timer_runs", mongo.IndexModel{Keys: bson.D{{Key: "item", Value: 1}, {Key: "startedAt", Value: 1}}}},
	}
	for _, i := range idx {
		if _, err := db.Collection(i.coll).Indexes().CreateOne(ctx, i.m); err != nil {
			return nil, fmt.Errorf("index %s: %w", i.coll, err)
		}
	}
	return s, nil
}
