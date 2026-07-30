// Package local enumerates cloned repositories under the root directory.
package local

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Repo describes a locally cloned repository.
type Repo struct {
	Owner string
	Name  string
	Path  string
}

// List walks root exactly two levels deep (owner directories, then repo
// directories). A directory counts as a repo when it contains .git, whether
// as a directory or a file (worktrees use a file). Dot-prefixed owner
// directories and non-directory entries are skipped. A missing root is not
// an error: List returns (nil, nil). Results are sorted by Owner/Name.
func List(root string) ([]Repo, error) {
	owners, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading repository root %s: %w", root, err)
	}

	var repos []Repo
	for _, o := range owners {
		if !o.IsDir() || strings.HasPrefix(o.Name(), ".") {
			continue
		}
		ownerDir := filepath.Join(root, o.Name())
		entries, err := os.ReadDir(ownerDir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			path := filepath.Join(ownerDir, e.Name())
			if _, err := os.Stat(filepath.Join(path, ".git")); err == nil {
				repos = append(repos, Repo{Owner: o.Name(), Name: e.Name(), Path: path})
			}
		}
	}

	sort.Slice(repos, func(i, j int) bool {
		return repos[i].Owner+"/"+repos[i].Name < repos[j].Owner+"/"+repos[j].Name
	})
	return repos, nil
}

// AmbiguousError indicates a bare repo name matched more than one owner.
type AmbiguousError struct {
	Name       string
	Candidates []string
}

// Error implements the error interface.
func (e *AmbiguousError) Error() string {
	return fmt.Sprintf("%q is ambiguous; candidates: %s", e.Name, strings.Join(e.Candidates, ", "))
}

// NotFoundError reports that an argument matched no repository under root.
// It unwraps to os.ErrNotExist so callers can still use errors.Is, without
// os.ErrNotExist's "file does not exist" wording leaking into the message.
type NotFoundError struct {
	Arg  string
	Root string
}

// Error implements the error interface.
func (e *NotFoundError) Error() string {
	return fmt.Sprintf("%q not found under %s", e.Arg, e.Root)
}

// Unwrap makes errors.Is(err, os.ErrNotExist) report true.
func (e *NotFoundError) Unwrap() error { return os.ErrNotExist }

// Under reports whether path lies strictly inside root. Both are compared
// lexically, so a path built with filepath.Join (which cleans "..") cannot
// smuggle an escape past it; root itself is not "inside" root.
func Under(root, path string) bool {
	sep := string(filepath.Separator)
	root = filepath.Clean(root)
	if !strings.HasSuffix(root, sep) {
		root += sep
	}
	return strings.HasPrefix(path, root)
}

// Path resolves arg to a repository path under root, which must be absolute
// (config.RootDir returns one). If arg contains a "/" it is treated as an
// exact owner/repo pair, which must contain .git. If arg is a bare name it is
// resolved against all repos under root and must match exactly one; multiple
// matches return an *AmbiguousError. No match returns a *NotFoundError, which
// wraps os.ErrNotExist. arg must resolve to a path strictly inside root;
// anything that escapes (e.g. via "..") is rejected before it is ever stat'd.
func Path(root, arg string) (string, error) {
	if strings.Contains(arg, "/") {
		p := filepath.Join(root, arg)
		if !Under(root, p) {
			return "", fmt.Errorf("%s: escapes repository root", arg)
		}
		if _, err := os.Stat(filepath.Join(p, ".git")); err != nil {
			return "", &NotFoundError{Arg: arg, Root: root}
		}
		return p, nil
	}

	repos, err := List(root)
	if err != nil {
		return "", fmt.Errorf("resolving %s: %w", arg, err)
	}

	var matches []Repo
	for _, r := range repos {
		if r.Name == arg {
			matches = append(matches, r)
		}
	}

	switch len(matches) {
	case 0:
		return "", &NotFoundError{Arg: arg, Root: root}
	case 1:
		return matches[0].Path, nil
	default:
		cands := make([]string, len(matches))
		for i, m := range matches {
			cands[i] = m.Owner + "/" + m.Name
		}
		return "", &AmbiguousError{Name: arg, Candidates: cands}
	}
}
