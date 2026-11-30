package monitor

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestRunWSL(t *testing.T) {
	out := strings.Join([]string{
		"100.00 200.00",
		"0.10 0.20 0.30 1/100 123",
		"cpu  100 0 100 800 0 0 0 0 0 0",
		"MemTotal: 1000 kB\nMemAvailable: 400 kB\nSwapTotal: 0 kB\nSwapFree: 0 kB",
		"Inter-|   Receive                                                |  Transmit\n face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed\n  eth0: 1000 0 0 0 0 0 0 0 2000 0 0 0 0 0 0 0",
		"Filesystem 1024-blocks Used Available Capacity Mounted on\n/dev/sda 100000 50000 50000 50% /",
		"",
		"42",
		"1",
		"eth0 1000",
	}, sep+"\n")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	got := make(chan Stats, 1)
	go RunWSL(ctx, func(context.Context, string) (string, error) { return out + "\n", nil }, 10*time.Millisecond, func(s Stats) {
		select {
		case got <- s:
		default:
		}
	})
	select {
	case s := <-got:
		if !s.OK || s.MemTotal == 0 || s.ProcTotal != 42 {
			t.Errorf("stats %+v", s)
		}
	case <-time.After(time.Second):
		t.Fatal("no stats")
	}
}
