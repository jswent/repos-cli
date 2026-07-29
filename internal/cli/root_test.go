package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestRootVersion(t *testing.T) {
	cmd := NewRootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--version"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !strings.Contains(out.String(), "repos version dev") {
		t.Errorf("version output = %q, want to contain %q", out.String(), "repos version dev")
	}
}

func TestUnknownFlagIsUsageError(t *testing.T) {
	cmd := NewRootCmd()
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"--nonsense"})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("want error for unknown flag")
	}
	var ue *usageError
	if !errors.As(err, &ue) {
		t.Errorf("want *usageError, got %T: %v", err, err)
	}
}
