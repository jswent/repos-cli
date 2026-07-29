// Package resolve finds which configured host has a repository.
package resolve

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jswent/repos-cli/internal/config"
	"github.com/jswent/repos-cli/internal/git"
	"github.com/jswent/repos-cli/internal/giturl"
)

// Prober checks whether a clone URL points at an existing repository.
// *git.Client satisfies this.
type Prober interface {
	Probe(ctx context.Context, url string, timeout time.Duration) git.ProbeResult
}

// Attempt records the outcome of probing a single host.
type Attempt struct {
	Host   config.Host
	URL    string
	Result git.ProbeResult
}

// NotFoundError reports that a repository was not found on any configured
// host, along with the per-host probe outcomes.
type NotFoundError struct {
	Owner, Repo string
	Attempts    []Attempt
}

// Error implements the error interface, listing every attempted host and its
// failure classification.
func (e *NotFoundError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s/%s not found on any configured host:", e.Owner, e.Repo)
	for _, a := range e.Attempts {
		fmt.Fprintf(&b, "\n  %s (%s): %s", a.Host.Name, a.Host.Host, a.Result.Describe())
	}
	return b.String()
}

// Resolve probes hosts in priority order (slice order); the first host that
// reports the repository as found wins and its host and clone URL are
// returned. If ctx is cancelled, probing stops early. If no host has the
// repository, Resolve returns a *NotFoundError aggregating every attempt.
func Resolve(ctx context.Context, p Prober, hosts []config.Host, owner, repo string, timeout time.Duration) (config.Host, string, error) {
	if len(hosts) == 0 {
		return config.Host{}, "", errors.New("no hosts configured; add one with 'repos config add-host'")
	}
	attempts := make([]Attempt, 0, len(hosts))
	for _, h := range hosts {
		url := giturl.URLFor(h.Protocol, h.Host, h.User(), owner, repo)
		res := p.Probe(ctx, url, timeout)
		if res.Status == git.StatusFound {
			return h, url, nil
		}
		attempts = append(attempts, Attempt{Host: h, URL: url, Result: res})
		if ctx.Err() != nil {
			break
		}
	}
	return config.Host{}, "", &NotFoundError{Owner: owner, Repo: repo, Attempts: attempts}
}
