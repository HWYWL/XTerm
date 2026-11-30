package rdp

import (
	"context"
	"net"
	"sync/atomic"
)

// countingConn counts the bytes the session reads and writes, for the
// side panel's traffic figures.
type countingConn struct {
	net.Conn
	in, out *atomic.Uint64
}

func (c *countingConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.in.Add(uint64(n))
	return n, err
}

func (c *countingConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	c.out.Add(uint64(n))
	return n, err
}

type countingDialer struct {
	in, out *atomic.Uint64
}

func (d countingDialer) dial(ctx context.Context, network, address string) (net.Conn, error) {
	conn, err := (&net.Dialer{}).DialContext(ctx, network, address)
	if err != nil {
		return nil, err
	}
	return &countingConn{Conn: conn, in: d.in, out: d.out}, nil
}
