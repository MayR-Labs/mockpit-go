//go:build mongo

package history

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func init() {
	openers["mongodb"] = openMongo
}

type mongoStore struct {
	client                            *mongo.Client
	reqs, users, sess, sets, counters *mongo.Collection
	keep                              int
	inserts                           int
}

type mongoEntry struct {
	ID         int64       `bson:"_id"`
	TS         int64       `bson:"ts"`
	Method     string      `bson:"method"`
	Path       string      `bson:"path"`
	Full       string      `bson:"full"` // path?query, for search
	Query      string      `bson:"query"`
	Status     int         `bson:"status"`
	DurationMs float64     `bson:"durationMs"`
	Kind       string      `bson:"kind"`
	Route      string      `bson:"route"`
	Response   string      `bson:"response"`
	RemoteIP   string      `bson:"remoteIp"`
	ReqHeaders http.Header `bson:"reqHeaders,omitempty"`
	ReqBody    []byte      `bson:"reqBody,omitempty"`
	ReqSize    int         `bson:"reqSize"`
	ResHeaders http.Header `bson:"resHeaders,omitempty"`
	ResBody    []byte      `bson:"resBody,omitempty"`
	ResSize    int         `bson:"resSize"`
}

func ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 10*time.Second)
}

func openMongo(dsn string, keep int) (Store, error) {
	cs := options.Client().ApplyURI(dsn)
	client, err := mongo.Connect(cs)
	if err != nil {
		return nil, err
	}
	c, cancel := ctx()
	defer cancel()
	if err := client.Ping(c, nil); err != nil {
		return nil, fmt.Errorf("database %s: %w", Redact(dsn), err)
	}
	name := "mockpit"
	if i := strings.Index(dsn, "://"); i > 0 {
		if rest := dsn[i+3:]; strings.Contains(rest, "/") {
			db := strings.SplitN(strings.SplitN(rest, "/", 2)[1], "?", 2)[0]
			if db != "" {
				name = db
			}
		}
	}
	db := client.Database(name)
	s := &mongoStore{client: client, keep: keep, reqs: db.Collection("requests"), users: db.Collection("users"),
		sess: db.Collection("sessions"), sets: db.Collection("settings"), counters: db.Collection("counters")}
	_, err = s.reqs.Indexes().CreateMany(c, []mongo.IndexModel{{Keys: bson.D{{Key: "ts", Value: 1}}}, {Keys: bson.D{{Key: "route", Value: 1}}}, {Keys: bson.D{{Key: "status", Value: 1}}}})
	if err == nil {
		_, err = s.sess.Indexes().CreateOne(c, mongo.IndexModel{Keys: bson.D{{Key: "username", Value: 1}}})
	}
	if err != nil {
		client.Disconnect(c)
		return nil, err
	}
	return s, nil
}

func (s *mongoStore) Kind() string { return "mongodb" }
func (s *mongoStore) Close() error {
	c, cancel := ctx()
	defer cancel()
	return s.client.Disconnect(c)
}

func (s *mongoStore) nextID(c context.Context) (int64, error) {
	var doc struct {
		Seq int64 `bson:"seq"`
	}
	err := s.counters.FindOneAndUpdate(c, bson.M{"_id": "requests"}, bson.M{"$inc": bson.M{"seq": 1}},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)).Decode(&doc)
	return doc.Seq, err
}

func (s *mongoStore) Add(e *Entry) error {
	c, cancel := ctx()
	defer cancel()
	id, err := s.nextID(c)
	if err != nil {
		return err
	}
	e.ID = id
	full := e.Path
	if e.Query != "" {
		full += "?" + e.Query
	}
	_, err = s.reqs.InsertOne(c, mongoEntry{ID: id, TS: e.Time.UnixMilli(), Method: e.Method, Path: e.Path, Full: full, Query: e.Query, Status: e.Status,
		DurationMs: e.DurationMs, Kind: e.Kind, Route: e.Route, Response: e.Response, RemoteIP: e.RemoteIP, ReqHeaders: e.ReqHeaders,
		ReqBody: e.ReqBody, ReqSize: e.ReqSize, ResHeaders: e.ResHeaders, ResBody: e.ResBody, ResSize: e.ResSize})
	if err != nil {
		return err
	}
	if s.inserts++; s.inserts%100 == 0 {
		_, err = s.reqs.DeleteMany(c, bson.M{"_id": bson.M{"$lte": id - int64(s.keep)}})
	}
	return err
}

func (s *mongoStore) List(f Filter) ([]Entry, error) {
	q := bson.M{}
	if f.Method != "" {
		q["method"] = strings.ToUpper(f.Method)
	}
	if lo, hi, exact, ok := statusRange(f.Status); ok {
		if exact {
			q["status"] = lo
		} else {
			q["status"] = bson.M{"$gte": lo, "$lt": hi}
		}
	}
	if f.Path != "" {
		q["full"] = bson.M{"$regex": regexp.QuoteMeta(f.Path), "$options": "i"}
	}
	if f.Route != "" {
		q["route"] = f.Route
	}
	if f.Kind != "" {
		q["kind"] = f.Kind
	}
	if f.BeforeID > 0 {
		q["_id"] = bson.M{"$lt": f.BeforeID}
	}
	c, cancel := ctx()
	defer cancel()
	opts := options.Find().SetSort(bson.M{"_id": -1}).SetLimit(int64(f.limit())).
		SetProjection(bson.M{"reqHeaders": 0, "resHeaders": 0, "reqBody": 0, "resBody": 0})
	cur, err := s.reqs.Find(c, q, opts)
	if err != nil {
		return nil, err
	}
	var docs []mongoEntry
	if err := cur.All(c, &docs); err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(docs))
	for _, d := range docs {
		out = append(out, d.entry())
	}
	return out, nil
}

func (d mongoEntry) entry() Entry {
	return Entry{ID: d.ID, Time: time.UnixMilli(d.TS), Method: d.Method, Path: d.Path, Query: d.Query, Status: d.Status, DurationMs: d.DurationMs,
		Kind: d.Kind, Route: d.Route, Response: d.Response, RemoteIP: d.RemoteIP, ReqHeaders: d.ReqHeaders, ReqBody: d.ReqBody, ReqSize: d.ReqSize,
		ResHeaders: d.ResHeaders, ResBody: d.ResBody, ResSize: d.ResSize}
}

func (s *mongoStore) Get(id int64) (*Entry, error) {
	c, cancel := ctx()
	defer cancel()
	var d mongoEntry
	err := s.reqs.FindOne(c, bson.M{"_id": id}).Decode(&d)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	e := d.entry()
	e.fill()
	return &e, nil
}

func (s *mongoStore) Clear() error {
	c, cancel := ctx()
	defer cancel()
	_, err := s.reqs.DeleteMany(c, bson.M{})
	return err
}

func (s *mongoStore) Prune(before time.Time) (int64, error) {
	c, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	res, err := s.reqs.DeleteMany(c, bson.M{"ts": bson.M{"$lt": before.UnixMilli()}})
	if err != nil {
		return 0, err
	}
	return res.DeletedCount, nil
}

type mongoUser struct {
	Username string `bson:"_id"`
	Hash     string `bson:"hash"`
	Created  int64  `bson:"created"`
}

func (s *mongoStore) CountUsers() (int, error) {
	c, cancel := ctx()
	defer cancel()
	n, err := s.users.CountDocuments(c, bson.M{})
	return int(n), err
}

func (s *mongoStore) ListUsers() ([]User, error) {
	c, cancel := ctx()
	defer cancel()
	cur, err := s.users.Find(c, bson.M{}, options.Find().SetSort(bson.M{"_id": 1}))
	if err != nil {
		return nil, err
	}
	var docs []mongoUser
	if err := cur.All(c, &docs); err != nil {
		return nil, err
	}
	out := []User{}
	for _, d := range docs {
		out = append(out, User{Username: d.Username, Created: time.UnixMilli(d.Created)})
	}
	return out, nil
}

func (s *mongoStore) GetUser(name string) (*User, error) {
	c, cancel := ctx()
	defer cancel()
	var d mongoUser
	err := s.users.FindOne(c, bson.M{"_id": name}).Decode(&d)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	return &User{Username: d.Username, Hash: d.Hash, Created: time.UnixMilli(d.Created)}, err
}

func (s *mongoStore) CreateUser(name, hash string) error {
	c, cancel := ctx()
	defer cancel()
	_, err := s.users.InsertOne(c, mongoUser{Username: name, Hash: hash, Created: time.Now().UnixMilli()})
	return err
}

func (s *mongoStore) SetPassword(name, hash string) error {
	c, cancel := ctx()
	defer cancel()
	res, err := s.users.UpdateOne(c, bson.M{"_id": name}, bson.M{"$set": bson.M{"hash": hash}})
	if err == nil && res.MatchedCount == 0 {
		err = ErrNotFound
	}
	return err
}

func (s *mongoStore) DeleteUser(name string) error {
	c, cancel := ctx()
	defer cancel()
	res, err := s.users.DeleteOne(c, bson.M{"_id": name})
	if err == nil && res.DeletedCount == 0 {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return s.DeleteSessions(name)
}

func (s *mongoStore) CreateSession(key, name string, expires time.Time) error {
	c, cancel := ctx()
	defer cancel()
	_, _ = s.sess.DeleteMany(c, bson.M{"expires": bson.M{"$lt": time.Now().UnixMilli()}})
	_, err := s.sess.InsertOne(c, bson.M{"_id": key, "username": name, "expires": expires.UnixMilli()})
	return err
}

func (s *mongoStore) GetSession(key string) (string, error) {
	c, cancel := ctx()
	defer cancel()
	var d struct {
		Username string `bson:"username"`
	}
	err := s.sess.FindOne(c, bson.M{"_id": key, "expires": bson.M{"$gt": time.Now().UnixMilli()}}).Decode(&d)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", ErrNotFound
	}
	return d.Username, err
}

func (s *mongoStore) DeleteSession(key string) error {
	c, cancel := ctx()
	defer cancel()
	_, err := s.sess.DeleteOne(c, bson.M{"_id": key})
	return err
}

func (s *mongoStore) DeleteSessions(name string) error {
	c, cancel := ctx()
	defer cancel()
	_, err := s.sess.DeleteMany(c, bson.M{"username": name})
	return err
}

func (s *mongoStore) Setting(key string) (string, error) {
	c, cancel := ctx()
	defer cancel()
	var d struct {
		V string `bson:"v"`
	}
	err := s.sets.FindOne(c, bson.M{"_id": key}).Decode(&d)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", nil
	}
	return d.V, err
}

func (s *mongoStore) SetSetting(key, value string) error {
	c, cancel := ctx()
	defer cancel()
	_, err := s.sets.UpdateOne(c, bson.M{"_id": key}, bson.M{"$set": bson.M{"v": value}}, options.UpdateOne().SetUpsert(true))
	return err
}
