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
	for _, want := range []string{"o/r", "github.com", "not found", "forge.example.com", "timed out"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q missing %q", msg, want)
		}
	}
}

func TestResolveNoHosts(t *testing.T) {
	_, _, err := Resolve(context.Background(), &fakeProber{}, nil, "o", "r", time.Second)
	if err == nil || !strings.Contains(err.Error(), "no hosts configured") {
		t.Fatalf("got %v", err)
	}
}
