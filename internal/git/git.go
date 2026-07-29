// Package git shells out to the git binary; it is never mocked in tests.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Client runs git commands via the git binary found in PATH.
type Client struct {
	gitPath string
}

// New locates the git binary in PATH and returns a Client for running
// git commands. It errors if git is not found.
func New() (*Client, error) {
	p, err := exec.LookPath("git")
	if err != nil {
		return nil, errors.New("git not found in PATH")
	}
	return &Client{gitPath: p}, nil
}

// ProbeStatus classifies the outcome of a Probe call.
type ProbeStatus int

// Probe outcomes.
const (
	StatusFound ProbeStatus = iota
	StatusNotFound
	StatusTimeout
	StatusError
)

// ProbeResult holds the outcome of a Probe call.
type ProbeResult struct {
	Status ProbeStatus
	Detail string // first stderr line, for reporting
}

// Describe returns a short human-readable description of the result.
func (r ProbeResult) Describe() string {
	switch r.Status {
	case StatusFound:
		return "found"
	case StatusNotFound:
		return "not found"
	case StatusTimeout:
		return "timed out"
	default:
		if r.Detail != "" {
			return r.Detail
		}
		return "connection or auth error"
	}
}

// Probe checks whether url is a reachable git repository.
func (c *Client) Probe(ctx context.Context, url string, timeout time.Duration) ProbeResult {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, c.gitPath, "ls-remote", url, "HEAD")
	cmd.Stderr = &stderr
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	err := cmd.Run()
	return classify(err, ctx.Err(), stderr.String())
}

func classify(runErr, ctxErr error, stderr string) ProbeResult {
	if runErr == nil {
		return ProbeResult{Status: StatusFound}
	}
	if errors.Is(ctxErr, context.DeadlineExceeded) {
		return ProbeResult{Status: StatusTimeout}
	}
	detail := firstLine(stderr)
	lower := strings.ToLower(stderr)
	for _, pat := range []string{"not found", "does not exist", "does not appear to be a git repository"} {
		if strings.Contains(lower, pat) {
			return ProbeResult{Status: StatusNotFound, Detail: detail}
		}
	}
	return ProbeResult{Status: StatusError, Detail: detail}
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return s
}

// Clone runs git clone with streaming output; parent dirs are created.
func (c *Client) Clone(ctx context.Context, url, dest string, stdout, stderr io.Writer) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return fmt.Errorf("creating parent dir for %s: %w", dest, err)
	}
	cmd := exec.CommandContext(ctx, c.gitPath, "clone", url, dest)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	cmd.Stdin = os.Stdin // allow ssh passphrase prompts
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git clone %s: %w", url, err)
	}
	return nil
}

func (c *Client) output(dir string, args ...string) (string, error) {
	var out, errb bytes.Buffer
	cmd := exec.Command(c.gitPath, append([]string{"-C", dir}, args...)...)
	cmd.Stdout = &out
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(errb.String()))
	}
	return strings.TrimSpace(out.String()), nil
}

// OriginURL returns the URL of the "origin" remote for the repo at dir.
func (c *Client) OriginURL(dir string) (string, error) {
	return c.output(dir, "remote", "get-url", "origin")
}

// IsDirty reports whether the working tree at dir has any uncommitted
// changes, including untracked files.
func (c *Client) IsDirty(dir string) (bool, error) {
	out, err := c.output(dir, "status", "--porcelain")
	return out != "", err
}

// HasUnpushed reports whether any local branch has commits absent from all
// remote-tracking branches.
func (c *Client) HasUnpushed(dir string) (bool, error) {
	out, err := c.output(dir, "rev-list", "--count", "--branches", "--not", "--remotes")
	if err != nil {
		return false, err
	}
	n, err := strconv.Atoi(out)
	if err != nil {
		return false, fmt.Errorf("parsing rev-list count %q: %w", out, err)
	}
	return n > 0, nil
}
