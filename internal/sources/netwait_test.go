package sources

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeProbe reaches the hosts in up, but only after failing calls failures in
// total; every other probe fails with "no such host".
type fakeProbe struct {
	up       map[string]bool
	failures int

	mu    sync.Mutex
	calls []string
}

func (f *fakeProbe) probe(_ context.Context, host string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, host)
	if len(f.calls) > f.failures && f.up[host] {
		return nil
	}
	return errors.New("dial tcp: lookup " + host + ": no such host")
}

func (f *fakeProbe) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func TestNetworkWaitRetriesUntilReachable(t *testing.T) {
	f := &fakeProbe{up: map[string]bool{"a.example": true}, failures: 2}
	if err := (NetworkWait{Probe: f.probe, Hosts: []string{"a.example"}, Timeout: time.Second, Interval: time.Millisecond, ProbeTimeout: time.Second}).Wait(context.Background()); err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if n := len(f.Calls()); n != 3 {
		t.Errorf("probes = %d, want 3", n)
	}
}

func TestNetworkWaitAnyHostSuffices(t *testing.T) {
	f := &fakeProbe{up: map[string]bool{"up.example": true}}
	hosts := []string{"down.example", "up.example"}
	if err := (NetworkWait{Probe: f.probe, Hosts: hosts, Timeout: time.Second, Interval: time.Hour, ProbeTimeout: time.Second}).Wait(context.Background()); err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if got := strings.Join(f.Calls(), ","); got != "down.example,up.example" {
		t.Errorf("probes = %s", got)
	}
}

func TestNetworkWaitTimesOut(t *testing.T) {
	f := &fakeProbe{}
	err := (NetworkWait{Probe: f.probe, Hosts: []string{"a.example"}, Timeout: 30 * time.Millisecond, Interval: 5 * time.Millisecond, ProbeTimeout: time.Second}).Wait(context.Background())
	if err == nil || !strings.Contains(err.Error(), "no such host") || !strings.Contains(err.Error(), "30ms") {
		t.Fatalf("err = %v, want timeout naming 30ms and the probe error", err)
	}
	if n := len(f.Calls()); n < 2 {
		t.Errorf("probes = %d, want retries", n)
	}
}

// A probe that hangs (an unreachable DNS server, a black-holed SYN) must not
// stretch the wait past its timeout.
func TestNetworkWaitBoundsBlockingProbe(t *testing.T) {
	block := func(ctx context.Context, _ string) error { <-ctx.Done(); return ctx.Err() }
	done := make(chan error, 1)
	go func() {
		done <- (NetworkWait{Probe: block, Hosts: []string{"a.example"}, Timeout: 50 * time.Millisecond, Interval: 5 * time.Millisecond, ProbeTimeout: time.Minute}).Wait(context.Background())
	}()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "network not ready after 50ms") {
			t.Fatalf("err = %v, want a 50ms timeout", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Wait still blocked 2s after a 50ms timeout")
	}
}

// One probe hanging (a black-holed SYN) must not starve the other hosts.
func TestNetworkWaitProbeTimeoutTriesOtherHosts(t *testing.T) {
	probe := func(ctx context.Context, host string) error {
		if host == "blackhole.example" {
			<-ctx.Done()
			return ctx.Err()
		}
		return nil
	}
	w := NetworkWait{Probe: probe, Hosts: []string{"blackhole.example", "up.example"},
		Timeout: time.Minute, Interval: time.Second, ProbeTimeout: 20 * time.Millisecond}
	start := time.Now()
	if err := w.Wait(context.Background()); err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("returned after %s, want just past the 20ms probe timeout", d)
	}
}

func TestNetworkWaitStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	err := (NetworkWait{Probe: (&fakeProbe{}).probe, Hosts: []string{"a.example"}, Timeout: time.Minute, Interval: time.Second, ProbeTimeout: time.Second}).Wait(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if d := time.Since(start); d > 500*time.Millisecond {
		t.Errorf("returned after %s, want promptly", d)
	}
}

func TestNetworkWaitRejectsBadArgs(t *testing.T) {
	f := &fakeProbe{up: map[string]bool{"a.example": true}}
	if err := (NetworkWait{Probe: f.probe, Hosts: nil, Timeout: time.Second, Interval: time.Millisecond, ProbeTimeout: time.Second}).Wait(context.Background()); err == nil {
		t.Error("no hosts: err = nil")
	}
	if err := (NetworkWait{Probe: f.probe, Hosts: []string{"a.example"}, Timeout: time.Second, Interval: 0, ProbeTimeout: time.Second}).Wait(context.Background()); err == nil {
		t.Error("zero interval: err = nil")
	}
	if err := (NetworkWait{Probe: f.probe, Hosts: []string{"a.example"}, Timeout: time.Second, Interval: time.Millisecond}).Wait(context.Background()); err == nil {
		t.Error("zero probe timeout: err = nil")
	}
	if n := len(f.Calls()); n != 0 {
		t.Errorf("probes = %d, want none", n)
	}
}

func TestTCPProbe(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	if err := TCPProbe(port)(context.Background(), "127.0.0.1"); err != nil {
		t.Errorf("open port: %v", err)
	}
	ln.Close()
	if err := TCPProbe(port)(context.Background(), "127.0.0.1"); err == nil {
		t.Error("closed port: err = nil")
	}
}
