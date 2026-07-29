package git

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// initTestRepo creates a repo with one commit and returns its path.
func initTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run(t, dir, "git", "init", "-q")
	run(t, dir, "git", "commit", "-q", "--allow-empty", "-m", "init")
	return dir
}

func run(t *testing.T, dir string, name string, args ...string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
}

func TestMain(m *testing.M) {
	// Hermetic git: no user config, deterministic identity.
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL":   os.DevNull,
		"GIT_CONFIG_SYSTEM":   os.DevNull,
		"GIT_AUTHOR_NAME":     "test",
		"GIT_AUTHOR_EMAIL":    "test@example.com",
		"GIT_COMMITTER_NAME":  "test",
		"GIT_COMMITTER_EMAIL": "test@example.com",
	} {
		if err := os.Setenv(k, v); err != nil {
			panic(err)
		}
	}
	os.Exit(m.Run())
}

func TestProbeFoundAndNotFound(t *testing.T) {
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	src := initTestRepo(t)
	if res := c.Probe(context.Background(), "file://"+src, 5*time.Second); res.Status != StatusFound {
		t.Errorf("existing repo: %+v", res)
	}
	missing := filepath.Join(t.TempDir(), "nope")
	if res := c.Probe(context.Background(), "file://"+missing, 5*time.Second); res.Status != StatusNotFound {
		t.Errorf("missing repo: %+v", res)
	}
}

func TestCloneAndInspect(t *testing.T) {
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	src := initTestRepo(t)
	dest := filepath.Join(t.TempDir(), "deep", "nested", "clone")
	if err := c.Clone(context.Background(), "file://"+src, dest, io.Discard, io.Discard); err != nil {
		t.Fatalf("Clone: %v", err)
	}

	origin, err := c.OriginURL(dest)
	if err != nil || origin != "file://"+src {
		t.Errorf("OriginURL = %q, %v", origin, err)
	}

	dirty, err := c.IsDirty(dest)
	if err != nil || dirty {
		t.Errorf("fresh clone dirty = %v, %v", dirty, err)
	}
	if err := os.WriteFile(filepath.Join(dest, "junk.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if dirty, _ = c.IsDirty(dest); !dirty {
		t.Error("untracked file not detected as dirty")
	}

	unpushed, err := c.HasUnpushed(dest)
	if err != nil || unpushed {
		t.Errorf("fresh clone unpushed = %v, %v", unpushed, err)
	}
	run(t, dest, "git", "commit", "-q", "--allow-empty", "-m", "local only")
	if unpushed, _ = c.HasUnpushed(dest); !unpushed {
		t.Error("local commit not detected as unpushed")
	}
}

func TestCloneError(t *testing.T) {
	c, _ := New()
	err := c.Clone(context.Background(), "file:///nonexistent-path-xyz", filepath.Join(t.TempDir(), "d"), io.Discard, io.Discard)
	if err == nil {
		t.Fatal("want clone error")
	}
}

func TestClassify(t *testing.T) {
	tests := []struct {
		name   string
		runErr error
		ctxErr error
		stderr string
		want   ProbeStatus
	}{
		{"success", nil, nil, "", StatusFound},
		{"github not found", errors.New("exit status 128"), nil, "ERROR: Repository not found.\nfatal: Could not read from remote repository.", StatusNotFound},
		{"local does not appear", errors.New("exit status 128"), nil, "fatal: '/x' does not appear to be a git repository", StatusNotFound},
		{"gitea does not exist", errors.New("exit status 128"), nil, "remote: repository does not exist", StatusNotFound},
		{"timeout", errors.New("signal: killed"), context.DeadlineExceeded, "", StatusTimeout},
		{"auth", errors.New("exit status 128"), nil, "git@example.com: Permission denied (publickey).", StatusError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := classify(tt.runErr, tt.ctxErr, tt.stderr); got.Status != tt.want {
				t.Errorf("classify() = %+v, want status %v", got, tt.want)
			}
		})
	}
}
