// Package hive is a small database/sql driver for HiveServer2, on
// gohive. It fetches a statement's rows at once, which is what a database
// console shows.
package hive

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	gohive "github.com/beltran/gohive"
)

func init() { sql.Register("hive", &Driver{}) }

// Driver opens HiveServer2 connections.
type Driver struct{}

func (d *Driver) Open(name string) (driver.Conn, error) {
	return open(name)
}

func open(dsn string) (*conn, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "hive" {
		return nil, fmt.Errorf("hive: unsupported scheme %q", u.Scheme)
	}
	user, pass := "", ""
	if u.User != nil {
		user = u.User.Username()
		pass, _ = u.User.Password()
	}
	auth := u.Query().Get("auth")
	if auth == "" {
		auth = "NOSASL"
		if user != "" {
			auth = "LDAP"
		}
	}
	cfg := gohive.NewConnectConfiguration()
	cfg.Username, cfg.Password = user, pass
	cfg.Database = strings.TrimPrefix(u.Path, "/")
	cfg.ConnectTimeout = 12 * time.Second
	cfg.SocketTimeout = 30 * time.Second
	host := u.Hostname()
	port := 10000
	if p := u.Port(); p != "" {
		_, _ = fmt.Sscan(p, &port)
	}
	var hc *gohive.Connection
	var last error
	for _, a := range []string{auth, "NOSASL", "NONE"} {
		hc, last = gohive.Connect(host, port, a, cfg)
		if last == nil {
			return &conn{hc: hc}, nil
		}
	}
	return nil, last
}

type conn struct{ hc *gohive.Connection }

func (c *conn) Prepare(query string) (driver.Stmt, error) {
	return &stmt{conn: c, query: query}, nil
}
func (c *conn) Close() error { return c.hc.Close() }
func (c *conn) Begin() (driver.Tx, error) {
	return nil, errors.New("hive: transactions are not supported")
}

func (c *conn) Ping(ctx context.Context) error {
	_, _, err := c.query(ctx, "SELECT 1")
	return err
}

func (c *conn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if len(args) > 0 {
		return nil, errors.New("hive: parameters are not supported")
	}
	cols, data, err := c.query(ctx, query)
	if err != nil {
		return nil, err
	}
	return &rows{cols: cols, data: data}, nil
}

func (c *conn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if len(args) > 0 {
		return nil, errors.New("hive: parameters are not supported")
	}
	_, _, err := c.query(ctx, query)
	return driver.RowsAffected(0), err
}

func (c *conn) query(ctx context.Context, query string) ([]string, [][]driver.Value, error) {
	cursor := c.hc.Cursor()
	cursor.Exec(ctx, query)
	if cursor.Err != nil {
		cursor.Close()
		return nil, nil, cursor.Err
	}
	defer cursor.Close()
	desc := cursor.Description()
	cols := make([]string, len(desc))
	for i := range desc {
		if len(desc[i]) > 0 {
			cols[i] = desc[i][0]
		}
	}
	var data [][]driver.Value
	for cursor.HasMore(ctx) {
		m := cursor.RowMap(ctx)
		if cursor.Err != nil {
			return nil, nil, cursor.Err
		}
		row := make([]driver.Value, len(cols))
		for i, col := range cols {
			if v, ok := m[col]; ok && v != nil {
				row[i] = fmt.Sprint(v)
			}
		}
		data = append(data, row)
	}
	if cursor.Err != nil {
		return nil, nil, cursor.Err
	}
	return cols, data, nil
}

type stmt struct {
	conn  *conn
	query string
}

func (s *stmt) Close() error  { return nil }
func (s *stmt) NumInput() int { return -1 }
func (s *stmt) Exec(args []driver.Value) (driver.Result, error) {
	return s.conn.ExecContext(context.Background(), s.query, nil)
}
func (s *stmt) Query(args []driver.Value) (driver.Rows, error) {
	return s.conn.QueryContext(context.Background(), s.query, nil)
}

type rows struct {
	cols []string
	data [][]driver.Value
	at   int
}

func (r *rows) Columns() []string { return r.cols }
func (r *rows) Close() error      { return nil }
func (r *rows) Next(dest []driver.Value) error {
	if r.at >= len(r.data) {
		return io.EOF
	}
	copy(dest, r.data[r.at])
	r.at++
	return nil
}
