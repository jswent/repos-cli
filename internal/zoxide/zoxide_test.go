package zoxide

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeZoxide puts a script named "zoxide" on an otherwise empty PATH and
// returns the file it logs its arguments to.
func fakeZoxide(t *testing.T, exitCode string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake zoxide is a shell script")
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	script := "#!/bin/sh\necho \"$@\" >> \"$ZOXIDE_TEST_LOG\"\nexit " + exitCode + "\n"
	if err := os.WriteFile(filepath.Join(dir, "zoxide"), []byte(script), 0o755); err != nil {
		t.Fatalf("writing fake zoxide: %v", err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("ZOXIDE_TEST_LOG", log)
	return log
}

func readLog(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading fake zoxide log: %v", err)
	}
	return strings.TrimSpace(string(data))
}

func TestAddInvokesZoxide(t *testing.T) {
	log := fakeZoxide(t, "0")
	if err := Add(context.Background(), "/repos/owner/name"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if got, want := readLog(t, log), "add -- /repos/owner/name"; got != want {
		t.Errorf("zoxide called with %q, want %q", got, want)
	}
}

func TestRemoveInvokesZoxide(t *testing.T) {
	log := fakeZoxide(t, "0")
	if err := Remove(context.Background(), "/repos/owner/name"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if got, want := readLog(t, log), "remove -- /repos/owner/name"; got != want {
		t.Errorf("zoxide called with %q, want %q", got, want)
	}
}

// A leading-dash path must reach zoxide as a path, not as a flag.
func TestAddSeparatesFlagsFromPath(t *testing.T) {
	log := fakeZoxide(t, "0")
	if err := Add(context.Background(), "-s"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if got, want := readLog(t, log), "add -- -s"; got != want {
		t.Errorf("zoxide called with %q, want %q", got, want)
	}
}

func TestAddIsNoOpWithoutZoxideInstalled(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if err := Add(context.Background(), "/repos/owner/name"); err != nil {
		t.Errorf("Add with no zoxide installed = %v, want nil", err)
	}
	if err := Remove(context.Background(), "/repos/owner/name"); err != nil {
		t.Errorf("Remove with no zoxide installed = %v, want nil", err)
	}
}

func TestAddReportsFailure(t *testing.T) {
	fakeZoxide(t, "1")
	if err := Add(context.Background(), "/repos/owner/name"); err == nil {
		t.Error("Add = nil, want error when zoxide exits non-zero")
	}
}
