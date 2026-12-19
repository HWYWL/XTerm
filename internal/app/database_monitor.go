package app

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"finallyshell/internal/icons"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// monitorEvery is how often the database monitor reads the server while
// its panel shows.
const monitorEvery = 5 * time.Second

// dbMonitor is what the database's system page shows of the server: the
// numbers SQL exposes about connections, queries, transactions, storage
// and replication.
type dbMonitor struct {
	at              time.Time
	latency         time.Duration
	version         string
	uptime          time.Duration
	conn            int
	maxConn         int
	active          int
	idle            int
	qps             float64
	tps             float64
	slow            uint64
	cacheHit        float64
	commits         uint64
	rollbacks       uint64
	deadlocks       uint64
	lockWaits       uint64
	openTables      int
	openFiles       int
	dbSize          int64
	longQuery       time.Duration
	longTxn         time.Duration
	waitLocks       int
	abortedConnects uint64
	abortedClients  uint64
	conflicts       uint64
	replKnown       bool
	replRunning     bool
	replLag         time.Duration

	// What an engine can show: a server without sessions, transactions or
	// replication leaves those sections out rather than show zeroes.
	hasSessions bool
	hasRates    bool
	hasTxn      bool
	hasCache    bool
	hasStorage  bool
	hasRepl     bool
	hasErrors   bool
	hasCounts   bool

	// Engine-specific counts: a catalog's schemas, Hive's databases and
	// tables, Presto's nodes, MongoDB's collections and cached memory.
	databases   int
	tables      int
	collections int
	nodes       int
	running     int
	queued      int
	failed      uint64
	memUsed     int64

	// The totals the next read makes the rates from.
	qTotal, commitTotal, rollbackTotal, slowTotal uint64
}

// dbMonitorPrev is the totals of the last read, for the rates.
type dbMonitorPrev struct {
	at                          time.Time
	q, commits, rollbacks, slow uint64
}

// dbMonitorTick starts a read now and then every monitorEvery while the
// panel is drawn, and asks for the frame that makes the next one.
func (a *App) dbMonitorTick(s *Session) {
	c := ui.Current()
	st := &s.dbState
	if (s.db == nil && st.mongo == nil) || !st.monitorReady || st.monitorBusy {
		return
	}
	now := time.Now()
	if st.monitorNext.IsZero() {
		st.monitorNext = now.Add(monitorEvery)
		a.dbLoadMonitor(s)
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(monitorEvery)
		return
	}
	if now.Before(st.monitorNext) {
		return
	}
	st.monitorNext = now.Add(monitorEvery)
	a.dbLoadMonitor(s)
	// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
	c.After(monitorEvery)
}

// dbLoadMonitor reads the server's numbers on a goroutine.
func (a *App) dbLoadMonitor(s *Session) {
	st := &s.dbState
	if st.monitorBusy || (s.db == nil && st.mongo == nil) {
		return
	}
	st.monitorBusy = true
	prev := dbMonitorPrev{
		at: st.monitorPrevAt, q: st.monitorPrevQ,
		commits: st.monitorPrevC, rollbacks: st.monitorPrevR, slow: st.monitorPrevSlow,
	}
	db, client, dialect, host := s.db, st.mongo, dbDialectOf(s.Host), s.Host
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		var m dbMonitor
		var err error
		if client != nil {
			m, err = dbReadMongoMonitor(ctx, client, host, prev)
		} else {
			m, err = dbReadMonitor(ctx, db, dialect, prev)
		}
		a.post(func() {
			if (client != nil && st.mongo != client) || (client == nil && s.db != db) {
				st.monitorBusy = false
				return
			}
			st.monitorBusy = false
			if err != nil {
				st.monitorErr = err.Error()
				a.redraw()
				return
			}
			st.monitorErr = ""
			st.monitor = m
			st.monitorPrevAt = m.at
			st.monitorPrevQ, st.monitorPrevC, st.monitorPrevR, st.monitorPrevSlow =
				m.qTotal, m.commitTotal, m.rollbackTotal, m.slowTotal
			metric := m.qps
			switch {
			case dialect == dbPostgresDialect:
				metric = m.tps
			case !m.hasRates:
				metric = float64(m.latency.Milliseconds())
			}
			st.monitorHistory = append(st.monitorHistory, metric)
			if len(st.monitorHistory) > 40 {
				st.monitorHistory = st.monitorHistory[len(st.monitorHistory)-40:]
			}
			a.redraw()
		})
	}()
}

// dbReadMonitor reads the database's numbers, which engine it is.
func dbReadMonitor(ctx context.Context, db *sql.DB, dialect dbDialect, prev dbMonitorPrev) (dbMonitor, error) {
	start := time.Now()
	if err := db.PingContext(ctx); err != nil {
		return dbMonitor{}, err
	}
	m := dbMonitor{at: time.Now(), latency: time.Since(start)}
	var err error
	switch dialect {
	case dbPostgresDialect:
		err = dbReadPostgres(ctx, db, &m, prev)
	case dbSQLServerDialect:
		err = dbReadSQLServer(ctx, db, &m)
	case dbHiveDialect:
		err = dbReadHive(ctx, db, &m)
	case dbPrestoDialect:
		err = dbReadPresto(ctx, db, &m)
	case dbOracleDialect:
		err = dbReadOracle(ctx, db, &m, prev)
	default:
		err = dbReadMySQL(ctx, db, &m, prev)
	}
	return m, err
}

// dbReadOracle reads Oracle's V$ views: sessions, waits, buffer cache,
// the instance's statistics and its size. A login without the catalog
// role reads what it can and the panel leaves out the rest.
func dbReadOracle(ctx context.Context, db *sql.DB, m *dbMonitor, prev dbMonitorPrev) error {
	m.hasStorage, m.hasRepl = true, true
	var banner string
	if err := db.QueryRowContext(ctx, `SELECT banner FROM v$version WHERE ROWNUM = 1`).Scan(&banner); err == nil {
		m.version = banner
	} else {
		_ = db.QueryRowContext(ctx,
			`SELECT version FROM product_component_version WHERE product LIKE 'Oracle Database%' AND ROWNUM = 1`).
			Scan(&m.version)
	}
	var started time.Time
	if err := db.QueryRowContext(ctx, `SELECT startup_time FROM v$instance`).Scan(&started); err == nil {
		m.uptime = time.Since(started)
	}

	stats := map[string]uint64{}
	rows, err := db.QueryContext(ctx, `SELECT name, value FROM v$sysstat WHERE name IN (
	        'execute count', 'user commits', 'user rollbacks', 'db block gets',
	        'consistent gets', 'physical reads', 'enqueue deadlocks')`)
	if err == nil {
		for rows.Next() {
			var name, value string
			if rows.Scan(&name, &value) != nil {
				continue
			}
			if n, err := strconv.ParseUint(value, 10, 64); err == nil {
				stats[name] = n
			}
		}
		rows.Close()
		m.hasRates, m.hasTxn = true, true
		m.qTotal = stats["execute count"]
		m.commitTotal = stats["user commits"]
		m.rollbackTotal = stats["user rollbacks"]
		m.deadlocks = stats["enqueue deadlocks"]
		if gets := stats["db block gets"] + stats["consistent gets"]; gets > 0 {
			m.hasCache = true
			m.cacheHit = min(1, max(0, 1-float64(stats["physical reads"])/float64(gets)))
		}
		dbRates(m, prev)
	}

	var total, active int64
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*),
	        COALESCE(SUM(CASE WHEN status = 'ACTIVE' THEN 1 ELSE 0 END), 0)
	      FROM v$session WHERE type = 'USER'`).Scan(&total, &active); err == nil {
		m.hasSessions = true
		m.conn, m.active = int(total), int(active)
		m.idle = max(0, m.conn-m.active)
	}
	var sessions string
	if err := db.QueryRowContext(ctx, `SELECT value FROM v$parameter WHERE name = 'sessions'`).Scan(&sessions); err == nil {
		m.maxConn, _ = strconv.Atoi(strings.TrimSpace(sessions))
	}
	var blocked, longest int64
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM v$session
	      WHERE blocking_session IS NOT NULL AND type = 'USER'`).Scan(&blocked)
	m.waitLocks = int(blocked)
	_ = db.QueryRowContext(ctx, `SELECT COALESCE(MAX(last_call_et), 0) FROM v$session
	      WHERE status = 'ACTIVE' AND type = 'USER'`).Scan(&longest)
	m.longQuery = time.Duration(longest) * time.Second

	_ = db.QueryRowContext(ctx, `SELECT COALESCE(SUM(bytes), 0) FROM user_segments`).Scan(&m.dbSize)
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_tables`).Scan(&m.openTables)
	_ = db.QueryRowContext(ctx, `SELECT COALESCE(SUM(bytes), 0) FROM v$sgastat`).Scan(&m.memUsed)
	var role string
	if err := db.QueryRowContext(ctx, `SELECT database_role FROM v$database`).Scan(&role); err == nil &&
		strings.Contains(strings.ToUpper(role), "STANDBY") {
		m.replKnown, m.replRunning = true, true
	}
	return nil
}

// dbReadHive reads what HiveServer2 exposes over SQL: its version, the
// databases it has and the current database's tables. It has no session
// or query counters to read.
func dbReadHive(ctx context.Context, db *sql.DB, m *dbMonitor) error {
	m.hasCounts = true
	_ = db.QueryRowContext(ctx, "SELECT version()").Scan(&m.version)
	m.databases = dbCountRows(ctx, db, "SHOW DATABASES")
	m.tables = dbCountRows(ctx, db, "SHOW TABLES")
	return nil
}

// dbReadPresto reads a Presto or Trino coordinator's numbers from its
// system.runtime tables.
func dbReadPresto(ctx context.Context, db *sql.DB, m *dbMonitor) error {
	m.hasRates, m.hasCounts, m.hasErrors = true, true, true
	_ = db.QueryRowContext(ctx, "SELECT version()").Scan(&m.version)
	var nodes int64
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM system.runtime.nodes`).Scan(&nodes)
	m.nodes = int(nodes)

	var running, queued, failed int64
	if err := db.QueryRowContext(ctx, `SELECT
	        COALESCE(SUM(CASE WHEN state = 'RUNNING' THEN 1 ELSE 0 END), 0),
	        COALESCE(SUM(CASE WHEN state = 'QUEUED' THEN 1 ELSE 0 END), 0),
	        COALESCE(SUM(CASE WHEN state = 'FAILED' THEN 1 ELSE 0 END), 0)
	      FROM system.runtime.queries`).Scan(&running, &queued, &failed); err == nil {
		m.running, m.queued = int(running), int(queued)
		m.active, m.conn = int(running), int(running)
		m.failed = uint64(failed)
	}
	var recent int64
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM system.runtime.queries
	      WHERE create_time > now() - interval '5' second`).Scan(&recent); err == nil {
		m.qps = float64(recent) / 5
	}
	var ms float64
	_ = db.QueryRowContext(ctx, `SELECT COALESCE(MAX(date_diff('millisecond', create_time, now())), 0)
	      FROM system.runtime.queries WHERE state = 'RUNNING'`).Scan(&ms)
	m.longQuery = time.Duration(ms) * time.Millisecond
	return nil
}

// dbCountRows is how many rows a query returns, as SHOW DATABASES counts.
func dbCountRows(ctx context.Context, db *sql.DB, query string) int {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return 0
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		n++
	}
	return n
}

// dbReadMySQL reads the MySQL server's numbers.
func dbReadMySQL(ctx context.Context, db *sql.DB, m *dbMonitor, prev dbMonitorPrev) error {
	m.hasSessions, m.hasRates, m.hasTxn, m.hasCache = true, true, true, true
	m.hasStorage, m.hasRepl, m.hasErrors = true, true, true
	status, err := dbReadStringMap(ctx, db, "SHOW GLOBAL STATUS")
	if err != nil {
		return err
	}
	vars, err := dbReadStringMap(ctx, db, "SHOW GLOBAL VARIABLES")
	if err != nil {
		vars = map[string]string{}
	}
	m.version = vars["version"]
	m.maxConn = int(dbUint(vars, "max_connections"))
	m.conn = int(dbUint(status, "Threads_connected"))
	m.active = int(dbUint(status, "Threads_running"))
	m.idle = max(0, m.conn-m.active)
	m.uptime = time.Duration(dbUint(status, "Uptime")) * time.Second
	m.abortedConnects = dbUint(status, "Aborted_connects")
	m.abortedClients = dbUint(status, "Aborted_clients")
	m.openTables = int(dbUint(status, "Open_tables"))
	m.openFiles = int(dbUint(status, "Open_files"))
	m.deadlocks = dbUint(status, "Innodb_deadlocks")
	if m.deadlocks == 0 {
		m.deadlocks = dbUint(status, "Deadlocks")
	}
	m.lockWaits = dbUint(status, "Innodb_row_lock_waits")
	m.slowTotal = dbUint(status, "Slow_queries")
	m.qTotal = dbUint(status, "Questions")
	m.commitTotal = dbUint(status, "Com_commit")
	m.rollbackTotal = dbUint(status, "Com_rollback")

	if req, reads := dbUint(status, "Innodb_buffer_pool_read_requests"), dbUint(status, "Innodb_buffer_pool_reads"); req > 0 {
		m.cacheHit = 1 - float64(reads)/float64(req)
	}

	// The sessions as SQL sees them, and the longest one running.
	var sessions, sleeping, locked int64
	var longest int64
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*),
	        COALESCE(SUM(COMMAND = 'Sleep'), 0),
	        COALESCE(SUM(STATE LIKE '%lock%'), 0),
	        COALESCE(MAX(CASE WHEN COMMAND <> 'Sleep' THEN TIME END), 0)
	      FROM information_schema.processlist`).Scan(&sessions, &sleeping, &locked, &longest)
	if sessions > 0 {
		m.conn = int(sessions)
		m.idle = int(sleeping)
		m.active = max(0, m.conn-m.idle)
	}
	m.waitLocks = int(locked)
	m.longQuery = time.Duration(longest) * time.Second

	_ = db.QueryRowContext(ctx, `SELECT COALESCE(SUM(data_length+index_length), 0)
	      FROM information_schema.tables WHERE table_schema = DATABASE()`).Scan(&m.dbSize)
	_ = db.QueryRowContext(ctx, `SELECT COALESCE(MAX(TIMESTAMPDIFF(SECOND, trx_started, NOW())), 0)
	      FROM information_schema.innodb_trx`).Scan(&longest)
	if longest > 0 {
		m.longTxn = time.Duration(longest) * time.Second
	}

	m.replKnown, m.replRunning, m.replLag = mysqlReplication(ctx, db)
	dbRates(m, prev)
	return nil
}

// dbReadPostgres reads the PostgreSQL server's numbers.
func dbReadPostgres(ctx context.Context, db *sql.DB, m *dbMonitor, prev dbMonitorPrev) error {
	m.hasSessions, m.hasRates, m.hasTxn, m.hasCache = true, true, true, true
	m.hasStorage, m.hasRepl, m.hasErrors = true, true, true
	var start time.Time
	if err := db.QueryRowContext(ctx, `SELECT version(), pg_postmaster_start_time(),
	        current_setting('max_connections')::int, pg_database_size(current_database())`).
		Scan(&m.version, &start, &m.maxConn, &m.dbSize); err != nil {
		return err
	}
	m.uptime = time.Since(start)

	var xactCommit, xactRollback, blksRead, blksHit, deadlocks, conflicts, numBackends uint64
	if err := db.QueryRowContext(ctx, `SELECT numbackends, xact_commit, xact_rollback,
	        blks_read, blks_hit, deadlocks, conflicts
	      FROM pg_stat_database WHERE datname = current_database()`).
		Scan(&numBackends, &xactCommit, &xactRollback, &blksRead, &blksHit, &deadlocks, &conflicts); err != nil {
		return err
	}
	m.conn = int(numBackends)
	m.commitTotal, m.rollbackTotal = xactCommit, xactRollback
	m.deadlocks, m.conflicts = deadlocks, conflicts
	if blksRead+blksHit > 0 {
		m.cacheHit = float64(blksHit) / float64(blksRead+blksHit)
	}

	var total, active, idle, waiting int64
	var longestQuery, longestTxn float64
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*),
	        COUNT(*) FILTER (WHERE state = 'active'),
	        COUNT(*) FILTER (WHERE state = 'idle'),
	        COUNT(*) FILTER (WHERE wait_event_type = 'Lock'),
	        COALESCE(MAX(EXTRACT(EPOCH FROM (now()-query_start))) FILTER (WHERE state = 'active'), 0),
	        COALESCE(MAX(EXTRACT(EPOCH FROM (now()-xact_start))) FILTER (WHERE xact_start IS NOT NULL), 0)
	      FROM pg_stat_activity WHERE datname = current_database()`).
		Scan(&total, &active, &idle, &waiting, &longestQuery, &longestTxn)
	m.conn, m.active, m.idle = int(total), int(active), int(idle)
	m.waitLocks = int(waiting)
	m.longQuery = time.Duration(longestQuery * float64(time.Second))
	m.longTxn = time.Duration(longestTxn * float64(time.Second))

	var notGranted int
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM pg_locks WHERE NOT granted`).Scan(&notGranted)
	m.waitLocks = max(m.waitLocks, notGranted)

	var replCount int
	var replLag float64
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(MAX(EXTRACT(EPOCH FROM replay_lag)), 0)
	      FROM pg_stat_replication`).Scan(&replCount, &replLag)
	if replCount > 0 {
		m.replKnown, m.replRunning = true, true
		m.replLag = time.Duration(replLag * float64(time.Second))
	}

	dbRates(m, prev)
	return nil
}

// dbReadSQLServer reads the SQL Server's numbers, from its DMVs and
// performance counters.
func dbReadSQLServer(ctx context.Context, db *sql.DB, m *dbMonitor) error {
	m.hasSessions, m.hasRates, m.hasTxn, m.hasCache = true, true, true, true
	m.hasStorage, m.hasRepl, m.hasErrors = true, true, true
	var version, edition string
	_ = db.QueryRowContext(ctx, `SELECT CAST(SERVERPROPERTY('ProductVersion') AS varchar(64)),
	        CAST(SERVERPROPERTY('Edition') AS varchar(128))`).Scan(&version, &edition)
	m.version = strings.TrimSpace("SQL Server " + version + " " + edition)
	var start time.Time
	_ = db.QueryRowContext(ctx, `SELECT sqlserver_start_time FROM sys.dm_os_sys_info`).Scan(&start)
	m.uptime = time.Since(start)

	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sys.dm_exec_sessions WHERE is_user_process = 1`).Scan(&m.conn)
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sys.dm_exec_requests WHERE session_id <> @@SPID`).Scan(&m.active)
	m.idle = max(0, m.conn-m.active)
	_ = db.QueryRowContext(ctx, `SELECT CAST(value AS int) FROM sys.configurations WHERE name = 'user connections'`).Scan(&m.maxConn)
	_ = db.QueryRowContext(ctx, `SELECT COALESCE(SUM(CAST(size AS bigint)), 0) * 8192 FROM sys.database_files`).Scan(&m.dbSize)
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sys.dm_exec_requests WHERE blocking_session_id <> 0`).Scan(&m.waitLocks)
	var longest int64
	_ = db.QueryRowContext(ctx, `SELECT COALESCE(MAX(DATEDIFF(SECOND, start_time, GETDATE())), 0)
	      FROM sys.dm_exec_requests WHERE session_id <> @@SPID`).Scan(&longest)
	m.longQuery = time.Duration(longest) * time.Second

	if v, err := sQLServerCounter(ctx, db, "Batch Requests/sec%"); err == nil {
		m.qps = v
	}
	if v, err := sQLServerCounter(ctx, db, "Transactions/sec%"); err == nil {
		m.tps = v
	}
	if v, err := sQLServerCounter(ctx, db, "Buffer cache hit ratio%"); err == nil {
		m.cacheHit = min(1, max(0, v/100))
	}
	if v, err := sQLServerCounter(ctx, db, "Number of Deadlocks/sec%"); err == nil {
		m.deadlocks = uint64(max(0, v))
	}
	return nil
}

func sQLServerCounter(ctx context.Context, db *sql.DB, name string) (float64, error) {
	var v float64
	err := db.QueryRowContext(ctx, `SELECT TOP 1 cntr_value FROM sys.dm_os_performance_counters
	      WHERE counter_name LIKE '`+strings.ReplaceAll(name, "'", "''")+`'`).Scan(&v)
	return v, err
}

// dbRates fills the per-second rates from the totals of this read and the
// one before it.
func dbRates(m *dbMonitor, prev dbMonitorPrev) {
	seconds := 0.0
	if !prev.at.IsZero() {
		seconds = m.at.Sub(prev.at).Seconds()
	}
	delta := func(now, before uint64) float64 {
		if seconds <= 0 || now < before {
			return 0
		}
		return float64(now-before) / seconds
	}
	m.qps = delta(m.qTotal, prev.q)
	m.tps = delta(m.commitTotal+m.rollbackTotal, prev.commits+prev.rollbacks)
	m.slow = m.slowTotal
}

// dbReadStringMap reads the two columns of SHOW ... as a map.
func dbReadStringMap(ctx context.Context, db *sql.DB, query string) (map[string]string, error) {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var key, value string
		if rows.Scan(&key, &value) == nil {
			out[key] = value
		}
	}
	return out, rows.Err()
}

func dbUint(values map[string]string, key string) uint64 {
	if v := values[key]; v != "" {
		n, _ := strconv.ParseUint(v, 10, 64)
		return n
	}
	return 0
}

// mysqlReplication reads MySQL's replica status, if this server is one.
func mysqlReplication(ctx context.Context, db *sql.DB) (known, running bool, lag time.Duration) {
	for _, query := range []string{"SHOW REPLICA STATUS", "SHOW SLAVE STATUS"} {
		rows, err := db.QueryContext(ctx, query)
		if err != nil {
			continue
		}
		cols, err := rows.Columns()
		if err != nil || !rows.Next() {
			rows.Close()
			continue
		}
		values := make([]sql.NullString, len(cols))
		ptrs := make([]any, len(cols))
		for i := range values {
			ptrs[i] = &values[i]
		}
		err = rows.Scan(ptrs...)
		rows.Close()
		if err != nil {
			continue
		}
		at := map[string]string{}
		for i, col := range cols {
			at[strings.ToLower(col)] = values[i].String
		}
		io, sqlThread := at["replica_io_running"], at["replica_sql_running"]
		if io == "" {
			io, sqlThread = at["slave_io_running"], at["slave_sql_running"]
		}
		seconds, _ := strconv.ParseInt(at["seconds_behind_source"], 10, 64)
		if seconds == 0 {
			seconds, _ = strconv.ParseInt(at["seconds_behind_master"], 10, 64)
		}
		if seconds > 0 {
			lag = time.Duration(seconds) * time.Second
		}
		return true, io == "Yes" && sqlThread == "Yes", lag
	}
	return false, false, 0
}

// databasePanel is the System page of a database tab: the server's
// connections, queries, transactions, storage and replication, with the
// icons of the section each is in.
func (a *App) databasePanel(s *Session) {
	st := &s.dbState
	noMonitor := s.Host.IsSQLite()
	if !noMonitor {
		a.dbMonitorTick(s)
	}
	m := st.monitor
	ui.Column().Style(style.Width(style.Fill), style.Padding(10, 10, 8, 10), style.Gap(7)).Children(func() {
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			a.hostIcon(s.Host, 16, theme.Text)
			ui.Text(s.Host.Title()).Style(style.FontSize(12), style.FontWeight(style.Bold), style.SingleLine(true), style.MinWidth(0))
			ui.Spacer()
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if st.monitorBusy {
				ui.Spinner().Style(style.FontSize(11), style.TextColor(theme.TextMuted))
			}
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if !noMonitor && widgets.IconButton("refresh-cw", locales.Refresh()).Clicked() {
				st.monitorNext = time.Now().Add(monitorEvery)
				a.dbLoadMonitor(s)
			}
		})
		ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
			ui.Box().Style(style.Width(5), style.Height(5), style.Radius(3), style.Background(theme.Success))
			ui.Text(s.Host.Target()).Style(style.FontSize(11), style.SingleLine(true), style.MinWidth(0))
			ui.Spacer()
			if m.at.IsZero() {
				widgets.Muted("—").Style(style.FontSize(11))
			} else {
				widgets.Muted(dbDurationText(m.latency)).Style(style.FontSize(10.5))
			}
		})
		database := s.dbCurrentDatabase()
		if database == "" {
			database = locales.DatabaseDefault()
		}
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Icon(icons.Get("database")).Style(style.FontSize(11), style.TextColor(theme.TextMuted))
			widgets.Muted(database).Style(style.FontSize(11), style.SingleLine(true), style.MinWidth(0))
			ui.Spacer()
			if m.version != "" {
				widgets.Muted(m.version).Style(style.FontSize(10), style.SingleLine(true), style.Ellipsis("…"), style.MaxWidth(150)).Tooltip(m.version)
			}
		})
		if noMonitor {
			widgets.Muted(fmt.Sprintf(locales.DatabaseMonitorUnsupportedEngine(), dbEngineLabel(s.Host))).
				Style(style.FontSize(11.5), style.Wrap(true))
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if m.at.IsZero() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Padding(8, 0)).Children(func() {
				ui.Spinner().Style(style.FontSize(14), style.TextColor(theme.TextMuted))
				widgets.Muted(locales.DatabaseMonitorLoading()).Style(style.FontSize(11.5))
			})
			if st.monitorErr != "" {
				ui.Textf(locales.DatabaseMonitorFailed(), st.monitorErr).
					Style(style.FontSize(10.5), style.TextColor(theme.Danger))
			}
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if st.monitorErr != "" {
			ui.Textf(locales.DatabaseMonitorFailed(), st.monitorErr).
				Style(style.FontSize(10.5), style.TextColor(theme.Danger))
		}

		a.dbMonitorGauges(m)

		if m.hasSessions {
			dbSection("plug", locales.DatabaseConnections())
			used := 0.0
			if m.maxConn > 0 {
				used = float64(m.conn) / float64(m.maxConn)
			}
			widgets.UsageBar("", used, dbConnUsage(m.conn, m.maxConn), theme.Accent)
			dbStatRow(
				dbStatItem{"users", locales.DatabaseActiveSessions(), strconv.Itoa(m.active), theme.Success},
				dbStatItem{"moon", locales.DatabaseIdleSessions(), strconv.Itoa(m.idle), theme.TextMuted})
		}

		if m.hasCounts {
			dbSection("database", locales.DatabaseServer())
			switch {
			case s.Host.IsMongo():
				dbStatRow(
					dbStatItem{"columns-2", locales.DatabaseCollections(), strconv.Itoa(m.collections), theme.Accent},
					dbStatItem{"hard-drive", locales.DatabaseMemory(), formatBytes(float64(m.memUsed)), theme.TextMuted})
			case s.Host.IsPresto():
				dbStatRow(
					dbStatItem{"git-branch", locales.DatabaseNodes(), strconv.Itoa(m.nodes), theme.Accent},
					dbStatItem{"timer", locales.DatabaseQueuedQueries(), strconv.Itoa(m.queued), theme.Warning})
			default:
				dbStatRow(
					dbStatItem{"database", locales.DatabaseDatabases(), strconv.Itoa(m.databases), theme.Accent},
					dbStatItem{"columns-2", locales.DatabaseTables(), strconv.Itoa(m.tables), theme.TextMuted})
			}
		}

		if m.hasRates {
			dbSection("activity", locales.DatabaseQueries())
			rate, rateLabel := m.qps, locales.DatabaseQPS()
			switch {
			case s.Host.IsPostgres():
				rate, rateLabel = m.tps, locales.DatabaseTPS()
			case s.Host.IsMongo():
				rateLabel = locales.DatabaseOps()
			}
			other, otherLabel := dbDurationText(m.longQuery), locales.DatabaseLongQuery()
			switch {
			case m.failed > 0 || s.Host.IsPresto() || s.Host.IsMongo():
				other, otherLabel = dbCount(m.failed), locales.DatabaseFailedQueries()
			case s.Host.IsOracle():
				// The longest running session instead of a slow query count.
			case !s.Host.IsPostgres():
				other, otherLabel = dbCount(m.slowTotal), locales.DatabaseSlowQueries()
			}
			dbStatRow(
				dbStatItem{"activity", rateLabel, fmt.Sprintf("%.1f", rate), theme.Accent},
				dbStatItem{"timer", otherLabel, other, theme.Warning})
			if m.hasCache {
				hitColor := theme.Warning
				if m.cacheHit >= 0.95 {
					hitColor = theme.Success
				}
				widgets.UsageBar(locales.DatabaseCacheHit(), m.cacheHit, percentText(m.cacheHit), hitColor)
			}
			if len(st.monitorHistory) > 1 {
				widgets.Sparkline(40, [][]float64{st.monitorHistory}, []style.Color{theme.Accent},
					func(v float64) string { return fmt.Sprintf("%.1f", v) })
			}
		} else if len(st.monitorHistory) > 1 {
			dbSection("activity", locales.DatabaseLatency())
			dbStatRow(
				dbStatItem{"timer", locales.DatabaseLatency(), dbDurationText(m.latency), theme.Success})
			widgets.Sparkline(40, [][]float64{st.monitorHistory}, []style.Color{theme.Accent},
				func(v float64) string { return fmt.Sprintf("%d ms", int64(v)) })
		}

		if m.hasTxn {
			dbSection("lock", locales.DatabaseTransactions())
			dbStatRow(
				dbStatItem{"check", locales.DatabaseCommits(), dbCount(m.commitTotal), theme.Success},
				dbStatItem{"undo-2", locales.DatabaseRollbacks(), dbCount(m.rollbackTotal), theme.Warning})
			dbStatRow(
				dbStatItem{"triangle-alert", locales.DatabaseDeadlocks(), dbCount(m.deadlocks), theme.Danger},
				dbStatItem{"lock", locales.DatabaseWaitingLocks(), strconv.FormatInt(int64(m.waitLocks), 10), theme.Warning})
			dbStatRow(
				dbStatItem{"timer", locales.DatabaseLongTxn(), dbDurationText(m.longTxn), theme.TextMuted},
				dbStatItem{"activity", locales.DatabaseLongQuery(), dbDurationText(m.longQuery), theme.TextMuted})
		}

		if m.hasStorage {
			dbSection("hard-drive", locales.DatabaseStorage())
			if s.Host.IsMongo() {
				dbStatRow(
					dbStatItem{"database", locales.DatabaseSize(), formatBytes(float64(m.dbSize)), theme.Accent},
					dbStatItem{"columns-2", locales.DatabaseCollections(), strconv.Itoa(m.collections), theme.TextMuted})
				dbStatRow(
					dbStatItem{"hard-drive", locales.DatabaseMemory(), formatBytes(float64(m.memUsed)), theme.TextMuted},
					dbStatItem{"timer", locales.DatabaseUptime(), dbDurationText(m.uptime), theme.TextMuted})
			} else if s.Host.IsOracle() {
				dbStatRow(
					dbStatItem{"database", locales.DatabaseSize(), formatBytes(float64(m.dbSize)), theme.Accent},
					dbStatItem{"columns-2", locales.DatabaseOpenTables(), strconv.Itoa(m.openTables), theme.TextMuted})
				dbStatRow(
					dbStatItem{"hard-drive", locales.DatabaseMemory(), formatBytes(float64(m.memUsed)), theme.TextMuted},
					dbStatItem{"timer", locales.DatabaseUptime(), dbDurationText(m.uptime), theme.TextMuted})
			} else {
				open := strconv.Itoa(m.openTables)
				if m.openTables == 0 {
					open = "—"
				}
				files := strconv.Itoa(m.openFiles)
				if m.openFiles == 0 {
					files = "—"
				}
				dbStatRow(
					dbStatItem{"database", locales.DatabaseSize(), formatBytes(float64(m.dbSize)), theme.Accent},
					dbStatItem{"columns-2", locales.DatabaseOpenTables(), open, theme.TextMuted})
				dbStatRow(
					dbStatItem{"file", locales.DatabaseOpenFiles(), files, theme.TextMuted},
					dbStatItem{"timer", locales.DatabaseUptime(), dbDurationText(m.uptime), theme.TextMuted})
			}
		}

		if m.hasRepl {
			dbSection("git-branch", locales.DatabaseReplication())
			status, statusColor := locales.DatabaseReplNone(), theme.TextMuted
			if m.replKnown {
				if m.replRunning {
					status, statusColor = locales.DatabaseReplRunning(), theme.Success
				} else {
					status, statusColor = locales.DatabaseReplStopped(), theme.Danger
				}
			}
			dbStatRow(
				dbStatItem{"git-branch", locales.DatabaseReplication(), status, statusColor},
				dbStatItem{"timer", locales.DatabaseReplLag(), dbDurationText(m.replLag), theme.Warning})
		}

		if m.hasErrors {
			dbSection("triangle-alert", locales.DatabaseErrors())
			switch {
			case s.Host.IsMongo():
				dbStatRow(
					dbStatItem{"unplug", locales.DatabaseFailedQueries(), dbCount(m.failed), theme.Danger},
					dbStatItem{"triangle-alert", locales.DatabaseAssertions(), dbCount(m.conflicts), theme.Warning})
				dbStatRow(
					dbStatItem{"lock", locales.DatabaseWaitingLocks(), strconv.FormatInt(int64(m.waitLocks), 10), theme.Warning},
					dbStatItem{"triangle-alert", locales.DatabaseDeadlocks(), dbCount(m.deadlocks), theme.Danger})
			case s.Host.IsPresto():
				dbStatRow(
					dbStatItem{"unplug", locales.DatabaseFailedQueries(), dbCount(m.failed), theme.Danger},
					dbStatItem{"timer", locales.DatabaseLongQuery(), dbDurationText(m.longQuery), theme.Warning})
			default:
				dbStatRow(
					dbStatItem{"unplug", locales.DatabaseAbortedConnects(), dbCount(m.abortedConnects), theme.Danger},
					dbStatItem{"plug", locales.DatabaseAbortedClients(), dbCount(m.abortedClients), theme.Warning})
				dbStatRow(
					dbStatItem{"triangle-alert", locales.DatabaseConflicts(), dbCount(m.conflicts), theme.Danger},
					dbStatItem{"triangle-alert", locales.DatabaseDeadlocks(), dbCount(m.deadlocks), theme.Danger})
			}
		}
	})
}

// dbMonitorGauges is the row of rings at the top of the monitor: the
// sessions in use, how many are busy, the cache's hits and, where there is
// no session count, the round-trip time.
func (a *App) dbMonitorGauges(m dbMonitor) {
	ui.Row().Style(style.Gap(4), style.Padding(2, 0, 2, 0)).Children(func() {
		if m.hasSessions {
			used := 0.0
			if m.maxConn > 0 {
				used = float64(m.conn) / float64(m.maxConn)
			}
			color := theme.Accent
			switch {
			case used >= 0.9:
				color = theme.Danger
			case used >= 0.7:
				color = theme.Warning
			}
			widgets.Donut(locales.DatabaseConnections(), used, strconv.Itoa(m.conn), color)
			busy := 0.0
			if m.conn > 0 {
				busy = float64(m.active) / float64(m.conn)
			}
			widgets.Donut(locales.DatabaseActiveSessions(), busy, strconv.Itoa(m.active), theme.Success)
		} else if m.hasRates {
			total := m.running + m.queued
			frac := 0.0
			if total > 0 {
				frac = float64(m.running) / float64(total)
			}
			widgets.Donut(locales.DatabaseRunningQueries(), frac, strconv.Itoa(m.running), theme.Accent)
		}
		if m.hasCache {
			color := theme.Warning
			if m.cacheHit >= 0.95 {
				color = theme.Success
			}
			widgets.Donut(locales.DatabaseCacheHit(), m.cacheHit, percentText(m.cacheHit), color)
		} else {
			health := 1 - math.Min(float64(m.latency.Milliseconds())/500, 1)
			color := theme.Success
			if health < 0.5 {
				color = theme.Warning
			}
			widgets.Donut(locales.DatabaseLatency(), health, dbDurationText(m.latency), color)
		}
	})
}

// dbSection is a titled group of the database's page.
func dbSection(icon, title string) {
	ui.Row().Style(style.Height(20), style.Gap(5), style.Margin(6, 0, 0, 0), style.Align(style.Center)).Children(func() {
		ui.Icon(icons.Get(icon)).Style(style.FontSize(12), style.TextColor(theme.Accent), style.NoShrink(true))
		ui.Text(title).Style(style.FontSize(12), style.FontWeight(600), style.SingleLine(true))
	})
	ui.Box().Style(style.Height(1), style.Margin(0, 0, 2, 0), style.Background(colors.frame))
}

type dbStatItem struct {
	icon, label, value string
	color              style.Color
}

func dbStatRow(items ...dbStatItem) {
	ui.Row().Style(style.Gap(6)).Children(func() {
		for _, item := range items {
			ui.Column().Style(style.Basis(0), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2), style.Padding(6), style.Radius(6), style.BorderWidth(1), style.BorderColor(colors.frame)).Children(func() {
				ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(item.color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(icons.Get(item.icon)).Style(style.FontSize(10), style.TextColor(item.color), style.NoShrink(true))
					ui.Text(item.label).Style(style.FontSize(10), style.TextColor(theme.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
				})
				ui.Text(item.value).Style(style.FontSize(13), style.FontWeight(600), style.SingleLine(true), style.Ellipsis("…")).
					Tooltip(item.value)
			})
		}
	})
}

func dbConnUsage(current, max int) string {
	if max <= 0 {
		return strconv.Itoa(current)
	}
	return fmt.Sprintf("%d / %d  %.0f%%", current, max, 100*float64(current)/float64(max))
}

func dbCount(n uint64) string {
	return strconv.FormatUint(n, 10)
}

// dbDurationText is a duration as the monitor shows it: milliseconds,
// seconds, minutes, hours or days.
func dbDurationText(d time.Duration) string {
	switch {
	case d <= 0:
		return "—"
	case d < time.Second:
		return fmt.Sprintf("%d ms", d.Milliseconds())
	case d < time.Minute:
		return fmt.Sprintf("%.1f s", d.Seconds())
	case d < time.Hour:
		return fmt.Sprintf("%.0f min", d.Minutes())
	case d < 24*time.Hour:
		return fmt.Sprintf("%.1f h", d.Hours())
	default:
		return fmt.Sprintf("%.0f d", d.Hours()/24)
	}
}
