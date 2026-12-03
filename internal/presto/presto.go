// Package presto is a small database/sql driver for Presto's and Trino's
// HTTP statement protocol. It keeps the app free of a large client and of
// Kerberos and compression libraries: the console's queries and metadata
// reads are all the driver needs.
package presto

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func init() { sql.Register("presto", &Driver{}) }

// Driver opens connections to a Presto coordinator.
type Driver struct{}

func (d *Driver) Open(name string) (driver.Conn, error) {
	cfg, err := parseDSN(name)
	if err != nil {
		return nil, err
	}
	return &conn{cfg: cfg}, nil
}

type config struct {
	endpoint string
	user     string
	pass     string
	catalog  string
	schema   string
}

func parseDSN(dsn string) (*config, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("presto: unsupported scheme %q", u.Scheme)
	}
	c := &config{
		endpoint: u.Scheme + "://" + u.Host + "/v1/statement",
		catalog:  u.Query().Get("catalog"),
		schema:   u.Query().Get("schema"),
	}
	if u.User != nil {
		c.user = u.User.Username()
		c.pass, _ = u.User.Password()
	}
	return c, nil
}

type conn struct{ cfg *config }

func (c *conn) Prepare(query string) (driver.Stmt, error) {
	return &stmt{conn: c, query: query}, nil
}
func (c *conn) Close() error { return nil }
func (c *conn) Begin() (driver.Tx, error) {
	return nil, errors.New("presto: transactions are not supported")
}

func (c *conn) Ping(ctx context.Context) error {
	_, _, _, err := c.query(ctx, "SELECT 1")
	return err
}

func (c *conn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if len(args) > 0 {
		return nil, errors.New("presto: parameters are not supported")
	}
	cols, data, _, err := c.query(ctx, query)
	if err != nil {
		return nil, err
	}
	return &rows{cols: cols, data: data}, nil
}

func (c *conn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if len(args) > 0 {
		return nil, errors.New("presto: parameters are not supported")
	}
	_, _, msg, err := c.query(ctx, query)
	if err != nil {
		return nil, err
	}
	_ = msg
	return driver.RowsAffected(0), nil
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

type statement struct {
	ID      string `json:"id"`
	NextURI string `json:"nextUri"`
	Columns []struct {
		Name string `json:"name"`
	} `json:"columns"`
	Data  [][]any `json:"data"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (c *conn) query(ctx context.Context, query string) ([]string, [][]driver.Value, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.endpoint, strings.NewReader(query))
	if err != nil {
		return nil, nil, "", err
	}
	c.headers(req)
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, "", err
	}
	defer resp.Body.Close()
	var st statement
	if err := decode(resp, &st); err != nil {
		return nil, nil, "", err
	}
	var cols []string
	var data [][]driver.Value
	for {
		if st.Error != nil {
			return nil, nil, "", errors.New(st.Error.Message)
		}
		if len(st.Columns) > 0 {
			cols = make([]string, len(st.Columns))
			for i, col := range st.Columns {
				cols[i] = col.Name
			}
		}
		for _, row := range st.Data {
			out := make([]driver.Value, len(row))
			for i, v := range row {
				if v == nil {
					out[i] = nil
				} else {
					out[i] = fmt.Sprint(v)
				}
			}
			data = append(data, out)
		}
		if st.NextURI == "" {
			return cols, data, "", nil
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, st.NextURI, nil)
		if err != nil {
			return nil, nil, "", err
		}
		c.headers(req)
		resp, err := client.Do(req)
		if err != nil {
			return nil, nil, "", err
		}
		st = statement{}
		err = decode(resp, &st)
		resp.Body.Close()
		if err != nil {
			return nil, nil, "", err
		}
	}
}

func (c *conn) headers(req *http.Request) {
	if c.cfg.user != "" {
		req.Header.Set("X-Presto-User", c.cfg.user)
		req.Header.Set("X-Trino-User", c.cfg.user)
	}
	if c.cfg.catalog != "" {
		req.Header.Set("X-Presto-Catalog", c.cfg.catalog)
		req.Header.Set("X-Trino-Catalog", c.cfg.catalog)
	}
	if c.cfg.schema != "" {
		req.Header.Set("X-Presto-Schema", c.cfg.schema)
		req.Header.Set("X-Trino-Schema", c.cfg.schema)
	}
	if c.cfg.pass != "" {
		req.SetBasicAuth(c.cfg.user, c.cfg.pass)
	}
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
}

func decode(resp *http.Response, v any) error {
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// A web server's HTML page means the address is not a Presto
		// coordinator, which is worth saying instead of pasting the page.
		if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") {
			return fmt.Errorf("presto: %s: the server answered with an HTML page, not a Presto response; check the address and port", resp.Status)
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("presto: %s: %s", resp.Status, bytes.TrimSpace(body))
	}
	return json.NewDecoder(resp.Body).Decode(v)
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
