package tui

import (
	"testing"

	"github.com/jswent/repos-cli/internal/config"
)

func model3() HostsModel {
	return NewHostsModel([]config.Host{
		{Name: "a", Host: "a.com", Protocol: "ssh"},
		{Name: "b", Host: "b.com", Protocol: "ssh"},
		{Name: "c", Host: "c.com", Protocol: "ssh"},
	})
}

func press(t *testing.T, m HostsModel, keys ...string) HostsModel {
	t.Helper()
	for _, k := range keys {
		next, _ := m.handleKey(k)
		m = next.(HostsModel)
	}
	return m
}

func names(m HostsModel) []string {
	out := make([]string, len(m.Hosts()))
	for i, h := range m.Hosts() {
		out[i] = h.Name
	}
	return out
}

func TestCursorMovementClamps(t *testing.T) {
	m := press(t, model3(), "up", "up")
	if m.cursor != 0 {
		t.Errorf("cursor = %d", m.cursor)
	}
	m = press(t, m, "down", "down", "down", "down")
	if m.cursor != 2 {
		t.Errorf("cursor = %d", m.cursor)
	}
}

func TestMoveDown(t *testing.T) {
	m := press(t, model3(), "J")
	got := names(m)
	if got[0] != "b" || got[1] != "a" || m.cursor != 1 {
		t.Errorf("after J: %v cursor=%d", got, m.cursor)
	}
	// shift+down at bottom is a no-op
	m = press(t, m, "shift+down", "shift+down", "shift+down")
	if names(m)[2] != "a" {
		t.Errorf("a should sink to bottom: %v", names(m))
	}
}

func TestMoveUpAtTopNoop(t *testing.T) {
	m := press(t, model3(), "K", "shift+up")
	if got := names(m); got[0] != "a" || m.cursor != 0 {
		t.Errorf("got %v cursor=%d", got, m.cursor)
	}
}

func TestDeleteRequiresConfirm(t *testing.T) {
	m := press(t, model3(), "down", "d")
	if !m.confirm || len(m.Hosts()) != 3 {
		t.Fatalf("d alone must not delete")
	}
	m = press(t, m, "n")
	if m.confirm || len(m.Hosts()) != 3 {
		t.Fatalf("n must cancel: %v", names(m))
	}
	m = press(t, m, "d", "y")
	if len(m.Hosts()) != 2 || names(m)[1] != "c" {
		t.Fatalf("y must delete b: %v", names(m))
	}
}

func TestDeleteLastClampsCursor(t *testing.T) {
	m := press(t, model3(), "down", "down", "d", "y")
	if m.cursor != 1 || len(m.Hosts()) != 2 {
		t.Errorf("cursor=%d hosts=%v", m.cursor, names(m))
	}
}

func TestEnterSavesQuitDiscards(t *testing.T) {
	m := press(t, model3(), "enter")
	if !m.Saved() {
		t.Error("enter must set saved")
	}
	m2 := press(t, model3(), "J", "q")
	if m2.Saved() {
		t.Error("q must not set saved")
	}
}

func TestNewModelCopiesSlice(t *testing.T) {
	orig := []config.Host{{Name: "a", Host: "a.com", Protocol: "ssh"}, {Name: "b", Host: "b.com", Protocol: "ssh"}}
	m := NewHostsModel(orig)
	_ = press(t, m, "J")
	if orig[0].Name != "a" {
		t.Error("model must not mutate caller's slice")
	}
}
