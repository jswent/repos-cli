package resolve

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jswent/repos-cli/internal/config"
	"github.com/jswent/repos-cli/internal/git"
)

// fakeProber maps clone URL -> result; unknown URLs are NotFound.
type fakeProber struct {
	results map[string]git.ProbeResult
	calls   []string
}

func (f *fakeProber) Probe(_ context.Context, url string, _ time.Duration) git.ProbeResult {
	f.calls = append(f.calls, url)
	if r, ok := f.results[url]; ok {
		return r
	}
	return git.ProbeResult{Status: git.StatusNotFound}
}

var hosts = []config.Host{
	{Name: "github", Host: "github.com", Protocol: "ssh"},
	{Name: "forge", Host: "forge.example.com", Protocol: "ssh"},
}

func TestResolveFirstHostWins(t *testing.T) {
	p := &fakeProber{results: map[string]git.ProbeResult{
		"git@github.com:o/r.git":        {Status: git.StatusFound},
		"git@forge.example.com:o/r.git": {Status: git.StatusFound},
	}}
	h, url, err := Resolve(context.Background(), p, hosts, "o", "r", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if h.Name != "github" || url != "git@github.com:o/r.git" {
		t.Errorf("got %s %s", h.Name, url)
	}
	if len(p.calls) != 1 {
		t.Errorf("must stop at first hit, probed %v", p.calls)
	}
}

func TestResolveFallsThrough(t *testing.T) {
	p := &fakeProber{results: map[string]git.ProbeResult{
		"git@forge.example.com:o/r.git": {Status: git.StatusFound},
	}}
	h, _, err := Resolve(context.Background(), p, hosts, "o", "r", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if h.Name != "forge" {
		t.Errorf("got %s", h.Name)
	}
}

func TestResolveNotFoundAggregates(t *testing.T) {
	p := &fakeProber{results: map[string]git.ProbeResult{
		"git@forge.example.com:o/r.git": {Status: git.StatusTimeout},
	}}
	_, _, err := Resolve(context.Background(), p, hosts, "o", "r", time.Second)
	var nfe *NotFoundError
	if !errors.As(err, &nfe) {
		t.Fatalf("want NotFoundError, got %v", err)
	}
	if len(nfe.Attempts) != 2 {
		t.Fatalf("attempts = %d", len(nfe.Attempts))
	}
	msg := err.Error()
	// The probed URL is part of the message: a wrong ssh_user or protocol is
	// otherwise invisible in the failure output.
	for _, want := range []string{
		"o/r",
		"github (github.com) git@github.com:o/r.git: not found",
		"forge (forge.example.com) git@forge.example.com:o/r.git: timed out",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q missing %q", msg, want)
		}
	}
}

func TestResolveCancelledBeforeAnyProbe(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p := &fakeProber{}

	_, _, err := Resolve(ctx, p, hosts, "o", "r", time.Second)
	if err == nil {
		t.Fatal("cancelled context must produce an error")
	}
	if len(p.calls) != 0 {
		t.Errorf("cancelled before starting, want 0 probes, got %v", p.calls)
	}
	var nfe *NotFoundError
	if errors.As(err, &nfe) {
		t.Errorf("cancellation must not be reported as not-found: %v", err)
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("error %v does not wrap context.Canceled", err)
	}
	if !strings.Contains(err.Error(), "cancelled") {
		t.Errorf("error %q should say it was cancelled", err)
	}
}

func TestResolveCancelledMidProbe(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	p := &cancellingProber{cancel: cancel}

	_, _, err := Resolve(ctx, p, hosts, "o", "r", time.Second)
	if p.calls != 1 {
		t.Errorf("want exactly 1 probe before the cancel takes effect, got %d", p.calls)
	}
	if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "cancelled") {
		t.Errorf("got %v, want a cancellation error", err)
	}
}

// cancellingProber cancels the context from inside the first probe, standing
// in for a Ctrl-C landing while git ls-remote is running.
type cancellingProber struct {
	cancel context.CancelFunc
	calls  int
}

func (c *cancellingProber) Probe(_ context.Context, _ string, _ time.Duration) git.ProbeResult {
	c.calls++
	c.cancel()
	return git.ProbeResult{Status: git.StatusNotFound}
}

func TestResolveNoHosts(t *testing.T) {
	_, _, err := Resolve(context.Background(), &fakeProber{}, nil, "o", "r", time.Second)
	if err == nil || !strings.Contains(err.Error(), "no hosts configured") {
		t.Fatalf("got %v", err)
	}
}
