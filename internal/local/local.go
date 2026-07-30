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
		return nil, fmt.Errorf("local: read root %s: %w", root, err)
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

// Path resolves arg to a repository path under root. If arg contains a "/"
// it is treated as an exact owner/repo pair, which must contain .git. If
// arg is a bare name it is resolved against all repos under root and must
// match exactly one; multiple matches return an *AmbiguousError. No match
// returns an error wrapping os.ErrNotExist. arg must resolve to a path
// strictly inside root; anything that escapes (e.g. via "..") is rejected
// before it is ever stat'd.
func Path(root, arg string) (string, error) {
	if strings.Contains(arg, "/") {
		rootAbs, err := filepath.Abs(root)
		if err != nil {
			return "", fmt.Errorf("local: resolve root %s: %w", root, err)
		}
		p := filepath.Join(rootAbs, arg)
		if p != rootAbs && !strings.HasPrefix(p, rootAbs+string(filepath.Separator)) {
			return "", fmt.Errorf("local: %s: escapes repository root", arg)
		}
		if _, err := os.Stat(filepath.Join(p, ".git")); err != nil {
			return "", fmt.Errorf("local: %s: %w", arg, os.ErrNotExist)
		}
		return p, nil
	}

	repos, err := List(root)
	if err != nil {
		return "", fmt.Errorf("local: resolve %s: %w", arg, err)
	}

	var matches []Repo
	for _, r := range repos {
		if r.Name == arg {
			matches = append(matches, r)
		}
	}

	switch len(matches) {
	case 0:
		return "", fmt.Errorf("local: %s: %w", arg, os.ErrNotExist)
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
