package sources

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"
)

// ProbeFunc reports whether host is reachable, returning why if not.
type ProbeFunc func(ctx context.Context, host string) error

// TCPProbe returns a probe that opens, then closes, a TCP connection to
// host:port. The connection needs DNS and a route, so a stale cached DNS answer
// right after a wake does not count as the network being up.
func TCPProbe(port string) ProbeFunc {
	return func(ctx context.Context, host string) error {
		var d net.Dialer
		conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
		if err != nil {
			return err
		}
		return conn.Close()
	}
}

// NetworkWait waits until any of Hosts passes Probe. macOS starts a missed
// launchd job the moment the machine wakes, before the network is up; without
// this wait every fetch of that scan fails at once with "no such host".
type NetworkWait struct {
	Probe        ProbeFunc
	Hosts        []string
	Timeout      time.Duration // the whole wait
	Interval     time.Duration // between rounds over Hosts
	ProbeTimeout time.Duration // one probe; a hanging one must not starve the rest
}

// Wait returns once a host passes, trying every host each Interval for up to
// Timeout. It returns ctx's error if ctx ends first, else an error naming
// Timeout and the last probe failure.
func (w NetworkWait) Wait(ctx context.Context) error {
	if len(w.Hosts) == 0 || w.Interval <= 0 || w.ProbeTimeout <= 0 {
		return errors.New("network wait: need probe hosts and a positive interval and probe timeout")
	}
	wctx, cancel := context.WithTimeout(ctx, w.Timeout)
	defer cancel()
	tick := time.NewTicker(w.Interval)
	defer tick.Stop()
	var last error
	for {
		for _, h := range w.Hosts {
			if last = w.probe(wctx, h); last == nil {
				return nil
			}
		}
		select {
		case <-wctx.Done():
		case <-tick.C:
			if wctx.Err() == nil {
				continue
			}
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		return fmt.Errorf("network not ready after %s: %w", w.Timeout, last)
	}
}

// probe runs Probe on host, cut off after ProbeTimeout.
func (w NetworkWait) probe(ctx context.Context, host string) error {
	pctx, cancel := context.WithTimeout(ctx, w.ProbeTimeout)
	defer cancel()
	return w.Probe(pctx, host)
}
