// Package giturl parses repos add inputs and builds clone URLs.
package giturl

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// Kind identifies how a repos add argument was classified.
type Kind int

const (
	// Shorthand is owner/repo, resolved against configured hosts.
	Shorthand Kind = iota
	// Alias is alias:owner/repo, cloned from the configured alias host.
	Alias
	// Direct is a full URL, cloned as given.
	Direct
)

// Input is a parsed add argument.
type Input struct {
	Kind     Kind
	Alias    string // Kind == Alias only
	Owner    string
	Repo     string
	CloneURL string // Kind == Direct only: URL to clone verbatim
}

var aliasRE = regexp.MustCompile(`^[a-z0-9_-]+$`)

// Parse classifies raw as a shorthand, alias-prefixed shorthand, or direct URL.
func Parse(raw string) (Input, error) {
	for _, scheme := range []string{"https://", "http://", "ssh://", "file://"} {
		if strings.HasPrefix(raw, scheme) {
			return parseURL(raw)
		}
	}
	if i := strings.Index(raw, ":"); i >= 0 {
		prefix, rest := raw[:i], raw[i+1:]
		// Spec rule: @ or a dot before the colon means scp-style; a bare
		// word must be a configured alias (checked later by the caller).
		if strings.ContainsAny(prefix, "@.") {
			owner, repo, err := splitOwnerRepo(rest)
			if err != nil {
				return Input{}, fmt.Errorf("parsing %q: %w", raw, err)
			}
			return Input{Kind: Direct, Owner: owner, Repo: repo, CloneURL: raw}, nil
		}
		if !aliasRE.MatchString(prefix) {
			return Input{}, fmt.Errorf("parsing %q: expected owner/repo, alias:owner/repo, or a git URL", raw)
		}
		owner, repo, err := splitOwnerRepo(rest)
		if err != nil {
			return Input{}, fmt.Errorf("parsing %q: %w", raw, err)
		}
		return Input{Kind: Alias, Alias: prefix, Owner: owner, Repo: repo}, nil
	}
	owner, repo, err := splitOwnerRepo(raw)
	if err != nil {
		return Input{}, fmt.Errorf("parsing %q: expected owner/repo, alias:owner/repo, or a git URL", raw)
	}
	return Input{Kind: Shorthand, Owner: owner, Repo: repo}, nil
}

func parseURL(raw string) (Input, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return Input{}, fmt.Errorf("parsing %q: %w", raw, err)
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	if u.Scheme == "file" {
		if len(segs) < 2 {
			return Input{}, fmt.Errorf("parsing %q: need at least owner/repo path segments", raw)
		}
		segs = segs[len(segs)-2:]
		if segs[0] == "" || segs[1] == "" {
			return Input{}, fmt.Errorf("parsing %q: need at least owner/repo path segments", raw)
		}
	} else if len(segs) != 2 || segs[0] == "" || segs[1] == "" {
		return Input{}, fmt.Errorf("parsing %q: path must be owner/repo", raw)
	}
	return Input{
		Kind:     Direct,
		Owner:    segs[0],
		Repo:     strings.TrimSuffix(segs[1], ".git"),
		CloneURL: raw,
	}, nil
}

func splitOwnerRepo(s string) (owner, repo string, err error) {
	parts := strings.Split(s, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("expected owner/repo, got %q", s)
	}
	return parts[0], strings.TrimSuffix(parts[1], ".git"), nil
}

// URLFor builds the clone URL for a configured host.
func URLFor(protocol, host, user, owner, repo string) string {
	if protocol == "https" {
		return fmt.Sprintf("https://%s/%s/%s.git", host, owner, repo)
	}
	return fmt.Sprintf("%s@%s:%s/%s.git", user, host, owner, repo)
}
