// Package config loads and persists the repos configuration file.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

const defaultProbeTimeout = 5

// Host is one configured git host; slice order in Config is resolution priority.
type Host struct {
	Name     string `toml:"name"`
	Host     string `toml:"host"`
	Protocol string `toml:"protocol"`
	SSHUser  string `toml:"ssh_user,omitempty"`
}

// User returns the SSH user, defaulting to "git".
func (h Host) User() string {
	if h.SSHUser == "" {
		return "git"
	}
	return h.SSHUser
}

// Config is the top-level repos configuration.
type Config struct {
	Root                string `toml:"root"`
	ProbeTimeoutSeconds int    `toml:"probe_timeout_seconds"`
	// Zoxide is nil when unset, which means enabled; see ZoxideEnabled.
	Zoxide *bool  `toml:"zoxide,omitempty"`
	Hosts  []Host `toml:"hosts"`
}

// ZoxideEnabled reports whether clones should be recorded in the zoxide
// index. Unset means enabled: the integration is a no-op when zoxide is not
// installed, so it costs nothing to leave on.
func (c *Config) ZoxideEnabled() bool {
	return c.Zoxide == nil || *c.Zoxide
}

// Default returns the built-in configuration used when no config file exists.
func Default() *Config {
	return &Config{
		Root:                "~/Repos",
		ProbeTimeoutSeconds: defaultProbeTimeout,
		Hosts:               []Host{{Name: "github", Host: "github.com", Protocol: "ssh"}},
	}
}

// DefaultPath is $XDG_CONFIG_HOME/repos/config.toml, else ~/.config/repos/config.toml.
// Deliberately not os.UserConfigDir: on macOS that is ~/Library/Application Support.
func DefaultPath() (string, error) {
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "repos", "config.toml"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locating config: %w", err)
	}
	return filepath.Join(home, ".config", "repos", "config.toml"), nil
}

// Load reads the config, creating it with defaults if absent.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		cfg := Default()
		if err := cfg.Save(path); err != nil {
			return nil, fmt.Errorf("writing default config: %w", err)
		}
		return cfg, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading config %s: %w", path, err)
	}
	var cfg Config
	dec := toml.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", path, err)
	}
	if cfg.Root == "" {
		cfg.Root = "~/Repos"
	}
	if cfg.ProbeTimeoutSeconds == 0 {
		cfg.ProbeTimeoutSeconds = defaultProbeTimeout
	}
	for i := range cfg.Hosts {
		if cfg.Hosts[i].Protocol == "" {
			cfg.Hosts[i].Protocol = "ssh"
		}
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &cfg, nil
}

// Save writes atomically via a temp file in the target directory.
func (c *Config) Save(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating config dir %s: %w", dir, err)
	}
	data, err := toml.Marshal(c)
	if err != nil {
		return fmt.Errorf("marshaling config: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".config-*.toml")
	if err != nil {
		return fmt.Errorf("creating temp config file: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("writing temp config file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("closing temp config file: %w", err)
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return fmt.Errorf("setting config file permissions: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("renaming temp config file into place: %w", err)
	}
	return nil
}

var nameRE = regexp.MustCompile(`^[a-z0-9_-]+$`)

// ValidAlias reports whether name satisfies the alias syntax rules enforced
// by Validate, letting callers pre-check a candidate alias (e.g. one derived
// from a hostname) before it reaches Validate's generic error message.
func ValidAlias(name string) bool {
	return nameRE.MatchString(name)
}

// Validate checks that all configured hosts have well-formed, unique aliases
// and hostnames and a supported protocol.
func (c *Config) Validate() error {
	seenName := map[string]bool{}
	seenHost := map[string]bool{}
	for _, h := range c.Hosts {
		if !nameRE.MatchString(h.Name) {
			return fmt.Errorf("host alias %q: must match [a-z0-9_-]+", h.Name)
		}
		if h.Host == "" {
			return fmt.Errorf("host %q: hostname must not be empty", h.Name)
		}
		if h.Protocol != "ssh" && h.Protocol != "https" {
			return fmt.Errorf("host %q: protocol must be ssh or https, got %q", h.Name, h.Protocol)
		}
		if seenName[h.Name] {
			return fmt.Errorf("duplicate host alias %q", h.Name)
		}
		if seenHost[h.Host] {
			return fmt.Errorf("duplicate hostname %q", h.Host)
		}
		seenName[h.Name] = true
		seenHost[h.Host] = true
	}
	return nil
}

// RootDir returns Root with ~ expanded, as a cleaned absolute path. Callers
// join owner/repo onto it and compare the result against it for containment,
// which only holds if the root itself is absolute.
func (c *Config) RootDir() (string, error) {
	root := c.Root
	if root == "~" || strings.HasPrefix(root, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("expanding home directory: %w", err)
		}
		root = filepath.Join(home, strings.TrimPrefix(root, "~"))
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolving root %s: %w", root, err)
	}
	return abs, nil
}

// HostByAlias looks up a host by its configured alias (Name) only.
func (c *Config) HostByAlias(name string) (Host, bool) {
	for _, h := range c.Hosts {
		if h.Name == name {
			return h, true
		}
	}
	return Host{}, false
}

// HostFor looks up a host by its alias (Name) or its hostname (Host).
func (c *Config) HostFor(s string) (Host, bool) {
	for _, h := range c.Hosts {
		if h.Name == s || h.Host == s {
			return h, true
		}
	}
	return Host{}, false
}

// AliasNames returns the configured host aliases in priority order.
func (c *Config) AliasNames() []string {
	names := make([]string, len(c.Hosts))
	for i, h := range c.Hosts {
		names[i] = h.Name
	}
	return names
}
