// Package tui contains the interactive host-priority editor.
package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/jswent/repos-cli/internal/config"
)

var (
	titleStyle    = lipgloss.NewStyle().Bold(true)
	selectedStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212"))
	helpStyle     = lipgloss.NewStyle().Faint(true)
)

// HostsModel is a reorderable list of configured hosts.
type HostsModel struct {
	hosts   []config.Host
	cursor  int
	confirm bool // pending delete confirmation
	saved   bool
}

// NewHostsModel returns a model editing a copy of hosts, so that edits the user
// cancels never leak back to the caller through a shared backing array.
func NewHostsModel(hosts []config.Host) HostsModel {
	hs := make([]config.Host, len(hosts))
	copy(hs, hosts)
	return HostsModel{hosts: hs}
}

// Saved reports whether the user committed their edits rather than quitting.
func (m HostsModel) Saved() bool { return m.saved }

// Hosts returns the hosts in their current priority order.
func (m HostsModel) Hosts() []config.Host { return m.hosts }

// Init implements tea.Model; the editor needs no startup command.
func (m HostsModel) Init() tea.Cmd { return nil }

// Update implements tea.Model, dispatching key presses to handleKey.
func (m HostsModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		return m.handleKey(key.String())
	}
	return m, nil
}

// handleKey applies a single key press to the model. It is pure with respect to
// the terminal, which keeps the editor's behaviour directly unit-testable.
func (m HostsModel) handleKey(k string) (tea.Model, tea.Cmd) {
	if m.confirm {
		if k == "y" || k == "Y" {
			m.hosts = append(m.hosts[:m.cursor], m.hosts[m.cursor+1:]...)
			if m.cursor >= len(m.hosts) && m.cursor > 0 {
				m.cursor--
			}
		}
		m.confirm = false
		return m, nil
	}
	switch k {
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < len(m.hosts)-1 {
			m.cursor++
		}
	case "K", "shift+up":
		if m.cursor > 0 {
			m.hosts[m.cursor-1], m.hosts[m.cursor] = m.hosts[m.cursor], m.hosts[m.cursor-1]
			m.cursor--
		}
	case "J", "shift+down":
		if m.cursor < len(m.hosts)-1 {
			m.hosts[m.cursor+1], m.hosts[m.cursor] = m.hosts[m.cursor], m.hosts[m.cursor+1]
			m.cursor++
		}
	case "d":
		if len(m.hosts) > 0 {
			m.confirm = true
		}
	case "enter":
		m.saved = true
		return m, tea.Quit
	case "q", "esc", "ctrl+c":
		return m, tea.Quit
	}
	return m, nil
}

// View implements tea.Model, rendering the priority list and its key help.
func (m HostsModel) View() tea.View {
	var b strings.Builder
	b.WriteString(titleStyle.Render("Resolution priority") + "\n\n")
	for i, h := range m.hosts {
		line := fmt.Sprintf("%d. %s  %s (%s)", i+1, h.Name, h.Host, h.Protocol)
		if i == m.cursor {
			b.WriteString(selectedStyle.Render("> "+line) + "\n")
		} else {
			b.WriteString("  " + line + "\n")
		}
	}
	if m.confirm {
		_, _ = fmt.Fprintf(&b, "\ndelete %q? (y/N)", m.hosts[m.cursor].Name)
	} else {
		b.WriteString(helpStyle.Render("\n↑/↓ select · K/J move · d delete · enter save · q cancel"))
	}
	return tea.NewView(b.String())
}
