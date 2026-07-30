package local

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fixture creates root/<owner>/<repo>/.git dirs.
func fixture(t *testing.T, repos ...string) string {
	t.Helper()
	root := t.TempDir()
	for _, r := range repos {
		if err := os.MkdirAll(filepath.Join(root, r, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestList(t *testing.T) {
	root := fixture(t, "bob/tool", "alice/web", "alice/api")
	// noise: not a git repo, and a stray file
	if err := os.MkdirAll(filepath.Join(root, "alice", "notgit"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "README"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := List(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"alice/api", "alice/web", "bob/tool"}
	if len(got) != len(want) {
		t.Fatalf("got %d repos: %+v", len(got), got)
	}
	for i, w := range want {
		if got[i].Owner+"/"+got[i].Name != w {
			t.Errorf("[%d] = %s/%s, want %s", i, got[i].Owner, got[i].Name, w)
		}
	}
}

func TestListMissingRoot(t *testing.T) {
	got, err := List(filepath.Join(t.TempDir(), "nope"))
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestListGitFileWorktree(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "o", "wt")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git"), []byte("gitdir: /elsewhere"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := List(root)
	if err != nil || len(got) != 1 {
		t.Fatalf(".git file (worktree) must count: %v, %v", got, err)
	}
}

func TestPath(t *testing.T) {
	root := fixture(t, "alice/web", "bob/web", "alice/solo")

	if p, err := Path(root, "alice/web"); err != nil || p != filepath.Join(root, "alice/web") {
		t.Errorf("exact: %q, %v", p, err)
	}
	if p, err := Path(root, "solo"); err != nil || p != filepath.Join(root, "alice/solo") {
		t.Errorf("unique bare: %q, %v", p, err)
	}

	_, err := Path(root, "web")
	var ae *AmbiguousError
	if !errors.As(err, &ae) || len(ae.Candidates) != 2 {
		t.Errorf("ambiguous: %v", err)
	}

	if _, err := Path(root, "ghost"); err == nil {
		t.Error("missing bare name must error")
	}
	if _, err := Path(root, "alice/ghost"); err == nil {
		t.Error("missing owner/repo must error")
	}
}

func TestPathNotFoundMessage(t *testing.T) {
	root := fixture(t, "alice/web")

	for _, arg := range []string{"ghost", "alice/ghost"} {
		_, err := Path(root, arg)
		if err == nil {
			t.Fatalf("Path(%q) = nil error", arg)
		}
		msg := err.Error()
		if !strings.Contains(msg, "not found") {
			t.Errorf("Path(%q) error = %q, want it to say %q", arg, msg, "not found")
		}
		if strings.Contains(msg, "local:") || strings.Contains(msg, "file does not exist") {
			t.Errorf("Path(%q) error = %q, must not leak the package name or file wording", arg, msg)
		}
		if !strings.Contains(msg, root) {
			t.Errorf("Path(%q) error = %q, want it to name the root %q", arg, msg, root)
		}
		if !errors.Is(err, os.ErrNotExist) {
			t.Errorf("Path(%q) error = %q, must still wrap os.ErrNotExist", arg, msg)
		}
	}
}

func TestUnder(t *testing.T) {
	sep := string(filepath.Separator)
	in := []struct {
		root, path string
		want       bool
	}{
		{sep + "a", sep + "a" + sep + "b", true},
		{sep + "a" + sep, sep + "a" + sep + "b", true},
		{sep + "a", sep + "a", false},
		{sep + "a", sep + "ab", false},
		{sep, sep + "a", true},
		{sep + "a", sep + "b", false},
	}
	for _, c := range in {
		if got := Under(c.root, c.path); got != c.want {
			t.Errorf("Under(%q, %q) = %v, want %v", c.root, c.path, got, c.want)
		}
	}
}

func TestPathRejectsEscape(t *testing.T) {
	root := fixture(t, "alice/web")

	// sanity: a legitimate owner/repo still resolves.
	if p, err := Path(root, "alice/web"); err != nil || p != filepath.Join(root, "alice/web") {
		t.Fatalf("sanity exact: %q, %v", p, err)
	}

	cases := []string{
		"../x",
		"a/../../x",
		"../../outside/victim",
		"../alice/web",
		"alice/../../escape",
	}
	for _, arg := range cases {
		_, err := Path(root, arg)
		if err == nil {
			t.Errorf("Path(%q) = nil error, want escape error", arg)
			continue
		}
		if !strings.Contains(err.Error(), "escapes") {
			t.Errorf("Path(%q) error = %q, want it to mention escaping", arg, err.Error())
		}
		if errors.Is(err, os.ErrNotExist) {
			t.Errorf("Path(%q) error = %q, must not be confusable with a not-found error", arg, err.Error())
		}
	}
}
