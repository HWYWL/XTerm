package app

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"finallyshell/internal/config"
	"finallyshell/locales"

	"github.com/egoist/mygo/ui"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

// mongoDSN is the URI a MongoDB client opens.
func mongoDSN(h *config.Host, secret string) string {
	u := &url.URL{Scheme: "mongodb", Host: net.JoinHostPort(h.Addr, fmt.Sprint(h.DatabasePort()))}
	if h.User != "" {
		u.User = url.UserPassword(h.User, secret)
	}
	if name := h.DatabaseName(); name != "" {
		u.Path = "/" + name
	}
	q := u.Query()
	q.Set("authSource", "admin")
	q.Set("connectTimeoutMS", "12000")
	dbMergeParams(q, dbExtraParams(h))
	u.RawQuery = q.Encode()
	return u.String()
}

// connectMongo opens a MongoDB server and lists its databases and
// collections for the schema browser.
func (a *App) connectMongo(s *Session, secret string) {
	if s.cancel != nil {
		s.cancel()
	}
	s.status, s.err = statusConnecting, nil
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel, s.ctx = cancel, ctx
	s.databaseStateInit()
	a.restoreDBQueries(s)
	st := &s.dbState
	uri := mongoURI(s, secret)
	client, err := mongo.Connect(options.Client().ApplyURI(uri).SetConnectTimeout(12 * time.Second))
	if err == nil {
		pingCtx, pingCancel := context.WithTimeout(ctx, 12*time.Second)
		err = client.Ping(pingCtx, readpref.Primary())
		pingCancel()
	}
	if err != nil {
		if client != nil {
			_ = client.Disconnect(context.Background())
		}
		a.post(func() {
			s.status, s.err = statusFailed, err
			a.redraw()
		})
		return
	}
	a.post(func() {
		if ctx.Err() != nil {
			_ = client.Disconnect(context.Background())
			return
		}
		st.mongo, st.monitorReady = client, true
		st.mongoDB = s.Host.DatabaseName()
		s.status, s.err = statusConnected, nil
		s.ip = s.Host.Addr
		// A document console starts with an empty filter, not SQL.
		if len(st.queries) == 1 && dbPristineQuery(st.queries[0]) {
			st.queries[0].code.Buffer.Set("{}")
		}
		a.noteConnected(s.Host)
		a.setLeftPage(leftSystem)
		a.dbLoadMongoTables(s)
		a.redraw()
	})
}

// mongoServerStatus is the part of MongoDB's serverStatus the monitor
// reads.
type mongoServerStatus struct {
	Version     string  `bson:"version"`
	Uptime      float64 `bson:"uptime"`
	Connections struct {
		Current   int `bson:"current"`
		Available int `bson:"available"`
	} `bson:"connections"`
	Opcounters struct {
		Insert  int64 `bson:"insert"`
		Query   int64 `bson:"query"`
		Update  int64 `bson:"update"`
		Delete  int64 `bson:"delete"`
		GetMore int64 `bson:"getmore"`
		Command int64 `bson:"command"`
	} `bson:"opcounters"`
	Mem struct {
		Resident int64 `bson:"resident"`
	} `bson:"mem"`
	Asserts struct {
		Regular int64 `bson:"regular"`
		Warning int64 `bson:"warning"`
		Msg     int64 `bson:"msg"`
	} `bson:"asserts"`
	Metrics struct {
		Commands struct {
			Failed int64 `bson:"failed"`
		} `bson:"commands"`
		WiredTiger struct {
			Cache struct {
				BytesInCache   int64 `bson:"bytes currently in the cache"`
				MaxBytes       int64 `bson:"maximum bytes configured"`
				PagesRead      int64 `bson:"pages read into cache"`
				PagesRequested int64 `bson:"pages requested from the cache"`
			} `bson:"cache"`
		} `bson:"wiredTiger"`
	} `bson:"metrics"`
	Transactions struct {
		CurrentActive  int64 `bson:"currentActive"`
		TotalCommitted int64 `bson:"totalCommitted"`
		TotalAborted   int64 `bson:"totalAborted"`
	} `bson:"transactions"`
	GlobalLock struct {
		CurrentQueue struct {
			Total int `bson:"total"`
		} `bson:"currentQueue"`
	} `bson:"globalLock"`
}

// dbReadMongoMonitor reads MongoDB's serverStatus, current operations,
// the database's stats and the replica set's state.
func dbReadMongoMonitor(ctx context.Context, client *mongo.Client, h *config.Host, prev dbMonitorPrev) (dbMonitor, error) {
	start := time.Now()
	m := dbMonitor{
		hasSessions: true, hasRates: true, hasTxn: true, hasCache: true,
		hasStorage: true, hasRepl: true, hasErrors: true, hasCounts: true,
	}
	admin := client.Database("admin")
	var st mongoServerStatus
	if err := admin.RunCommand(ctx, bson.D{{Key: "serverStatus", Value: 1}}).Decode(&st); err != nil {
		return m, err
	}
	m.at, m.latency = time.Now(), time.Since(start)
	m.version = "MongoDB " + st.Version
	m.uptime = time.Duration(st.Uptime) * time.Second
	m.conn = st.Connections.Current
	m.maxConn = st.Connections.Current + st.Connections.Available
	m.qTotal = uint64(st.Opcounters.Insert + st.Opcounters.Query + st.Opcounters.Update +
		st.Opcounters.Delete + st.Opcounters.GetMore + st.Opcounters.Command)
	m.commitTotal = uint64(st.Transactions.TotalCommitted)
	m.rollbackTotal = uint64(st.Transactions.TotalAborted)
	m.failed = uint64(st.Metrics.Commands.Failed)
	m.conflicts = uint64(st.Asserts.Regular + st.Asserts.Warning + st.Asserts.Msg)
	m.memUsed = st.Mem.Resident << 20 // resident memory is in MB
	m.waitLocks = st.GlobalLock.CurrentQueue.Total
	if req, reads := st.Metrics.WiredTiger.Cache.PagesRequested, st.Metrics.WiredTiger.Cache.PagesRead; req > 0 {
		m.cacheHit = 1 - float64(reads)/float64(req)
	}

	var ops struct {
		Inprog []struct {
			SecsRunning int64 `bson:"secs_running"`
		} `bson:"inprog"`
	}
	if err := admin.RunCommand(ctx, bson.D{{Key: "currentOp", Value: 1}, {Key: "active", Value: true}}).Decode(&ops); err == nil {
		m.active = len(ops.Inprog)
		for _, op := range ops.Inprog {
			if d := time.Duration(op.SecsRunning) * time.Second; d > m.longQuery {
				m.longQuery = d
			}
		}
	}
	m.idle = max(0, m.conn-m.active)

	name := h.DatabaseName()
	if name == "" {
		name = "admin"
	}
	var stats struct {
		DataSize    int64 `bson:"dataSize"`
		IndexSize   int64 `bson:"indexSize"`
		Collections int   `bson:"collections"`
	}
	if err := client.Database(name).RunCommand(ctx, bson.D{{Key: "dbStats", Value: 1}}).Decode(&stats); err == nil {
		m.dbSize = stats.DataSize + stats.IndexSize
		m.collections = stats.Collections
	}

	var rs struct {
		Members []struct {
			Self       bool      `bson:"self"`
			StateStr   string    `bson:"stateStr"`
			OptimeDate time.Time `bson:"optimeDate"`
		} `bson:"members"`
	}
	if err := admin.RunCommand(ctx, bson.D{{Key: "replSetGetStatus", Value: 1}}).Decode(&rs); err == nil && len(rs.Members) > 0 {
		m.replKnown = true
		var primary time.Time
		for _, member := range rs.Members {
			if member.StateStr == "PRIMARY" {
				primary = member.OptimeDate
			}
		}
		for _, member := range rs.Members {
			if !member.Self {
				continue
			}
			m.replRunning = member.StateStr == "PRIMARY" || member.StateStr == "SECONDARY"
			if !primary.IsZero() && member.OptimeDate.Before(primary) {
				m.replLag = primary.Sub(member.OptimeDate)
			}
		}
	}
	dbRates(&m, prev)
	return m, nil
}

// mongoURI is the client's URI: the server, its login and the auth
// database.
func mongoURI(s *Session, secret string) string {
	return mongoDSN(s.Host, secret)
}

// dbLoadMongoTables lists the server's databases and the collections of
// the chosen one.
func (a *App) dbLoadMongoTables(s *Session) {
	st := &s.dbState
	if st.mongo == nil || st.mongoBusy {
		return
	}
	st.mongoBusy = true
	client := st.mongo
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		databases, err := client.ListDatabaseNames(ctx, bson.M{})
		if err != nil {
			a.post(func() {
				st.mongoBusy = false
				st.loaded = true
				st.monitorErr = err.Error()
				a.redraw()
			})
			return
		}
		dbName := st.mongoDB
		if dbName == "" {
			dbName = s.Host.DatabaseName()
		}
		if dbName == "" {
			dbName = "test"
			if !containsName(databases, dbName) {
				dbName = "admin"
			}
		}
		collections, err := client.Database(dbName).ListCollectionNames(ctx, bson.M{})
		a.post(func() {
			st.mongoBusy = false
			if err != nil {
				st.monitorErr = err.Error()
				st.loaded = true
				a.redraw()
				return
			}
			st.databases = databases
			st.database, st.schema, st.mongoDB = dbName, dbName, dbName
			st.tables, st.views, st.procedures, st.users = collections, nil, nil, nil
			st.loaded = true
			st.monitorErr = ""
			a.redraw()
		})
	}()
}

func containsName(names []string, name string) bool {
	for _, n := range names {
		if n == name {
			return true
		}
	}
	return false
}

// dbRunMongo runs the editor's JSON as a find filter, or an aggregation
// pipeline when it starts with [, over the chosen collection.
func (a *App) dbRunMongo(s *Session) {
	st := &s.dbState
	q := st.currentQuery()
	if q == nil || q.busy || st.mongo == nil {
		return
	}
	collection := st.activeTable
	if collection == "" {
		if i := strings.Index(q.name, " · "); i > 0 {
			collection = q.name[:i]
		}
	}
	if collection == "" {
		q.failed, q.message = "请先在左侧选择一个集合", ""
		st.resultTab = 1
		a.redraw()
		return
	}
	st.activeTable = collection
	text := strings.TrimSpace(q.code.Buffer.String())
	if text == "" {
		text = "{}"
	}
	limit := a.dbRowLimit(q)
	q.busy, q.failed, q.message = true, "", ""
	q.executed, q.total = 1, 1
	q.elapsed = 0
	ctx, cancel := context.WithCancel(context.Background())
	q.cancel = cancel
	a.redraw()
	client, db := st.mongo, st.database
	go func() {
		start := time.Now()
		columns, rows, truncated, err := dbMongoFind(ctx, client, db, collection, text, limit)
		a.post(func() {
			q.busy = false
			q.cancel = nil
			q.elapsed = time.Since(start)
			q.truncated = truncated
			if err != nil {
				q.failed, q.message, q.lastQuery = err.Error(), "", ""
				q.columns, q.types, q.rows = nil, nil, nil
				st.resultTab = 1
			} else {
				q.lastQuery = text
				q.columns, q.types, q.rows = columns, nil, rows
				// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
				q.list = ui.ListState{}
				q.message = fmt.Sprintf(locales.DatabaseResult(), len(rows), q.elapsed.Round(time.Millisecond))
				if len(columns) > 0 {
					st.resultTab = 0
					if q.row < 0 || q.row >= len(rows) {
						q.row = 0
					}
					st.resetGridSelection(q.row)
				} else {
					st.resultTab = 1
				}
			}
			a.redraw()
		})
	}()
}

// dbMongoFind reads a collection's documents for the console: a filter
// object, or a pipeline array, with limit rows (all when limit is 0 or
// less).
func dbMongoFind(ctx context.Context, client *mongo.Client, database, collection, text string, limit int) ([]string, [][]string, bool, error) {
	coll := client.Database(database).Collection(collection)
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var cursor *mongo.Cursor
	var err error
	if strings.HasPrefix(strings.TrimSpace(text), "[") {
		var pipeline bson.A
		if err = bson.UnmarshalExtJSON([]byte(text), true, &pipeline); err != nil {
			return nil, nil, false, err
		}
		if limit > 0 {
			pipeline = append(pipeline, bson.D{{Key: "$limit", Value: limit + 1}})
		}
		cursor, err = coll.Aggregate(ctx, pipeline)
	} else {
		var filter bson.M
		if err = bson.UnmarshalExtJSON([]byte(text), true, &filter); err != nil {
			return nil, nil, false, err
		}
		opts := options.Find()
		if limit > 0 {
			opts.SetLimit(int64(limit + 1))
		}
		cursor, err = coll.Find(ctx, filter, opts)
	}
	if err != nil {
		return nil, nil, false, err
	}
	defer cursor.Close(ctx)
	var docs []bson.M
	for cursor.Next(ctx) {
		var doc bson.M
		if err := cursor.Decode(&doc); err != nil {
			return nil, nil, false, err
		}
		docs = append(docs, doc)
	}
	if err := cursor.Err(); err != nil {
		return nil, nil, false, err
	}
	truncated := limit > 0 && len(docs) > limit
	if truncated {
		docs = docs[:limit]
	}
	seen := map[string]bool{}
	for _, doc := range docs {
		for key := range doc {
			seen[key] = true
		}
	}
	columns := make([]string, 0, len(seen))
	for key := range seen {
		if key != "_id" {
			columns = append(columns, key)
		}
	}
	sort.Strings(columns)
	if seen["_id"] {
		columns = append([]string{"_id"}, columns...)
	}
	rows := make([][]string, len(docs))
	for i, doc := range docs {
		row := make([]string, len(columns))
		for j, col := range columns {
			if v, ok := doc[col]; ok {
				row[j] = mongoText(v)
			} else {
				row[j] = "NULL"
			}
		}
		rows[i] = row
	}
	return columns, rows, truncated, nil
}

// mongoText is a document's value as the grid shows it.
func mongoText(v any) string {
	if v == nil {
		return "NULL"
	}
	if s, ok := v.(string); ok {
		return s
	}
	if id, ok := v.(bson.ObjectID); ok {
		return id.Hex()
	}
	if t, ok := v.(time.Time); ok {
		return t.Format(time.RFC3339)
	}
	data, err := bson.MarshalExtJSON(bson.M{"v": v}, false, false)
	if err == nil {
		s := string(data)
		if i := strings.Index(s, `"v":`); i >= 0 {
			s = strings.TrimSpace(s[i+4:])
			s = strings.TrimSuffix(s, "}")
			if unquoted, err := strconv.Unquote(s); err == nil {
				return unquoted
			}
			return s
		}
	}
	return fmt.Sprint(v)
}
