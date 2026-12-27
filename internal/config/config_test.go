package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadMissingCreatesDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config.toml")
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Root != "~/Repos" || cfg.ProbeTimeoutSeconds != 5 {
		t.Errorf("defaults wrong: %+v", cfg)
	}
	if len(cfg.Hosts) != 1 || cfg.Hosts[0].Name != "github" || cfg.Hosts[0].Host != "github.com" || cfg.Hosts[0].Protocol != "ssh" {
		t.Errorf("default hosts wrong: %+v", cfg.Hosts)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("default config not written: %v", err)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	cfg := Default()
	cfg.Hosts = append(cfg.Hosts, Host{Name: "forge", Host: "forge.example.com", Protocol: "ssh", SSHUser: "gituser"})
	if err := cfg.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(got.Hosts) != 2 || got.Hosts[1].SSHUser != "gituser" {
		t.Errorf("round trip lost data: %+v", got.Hosts)
	}
}

func TestLoadRejectsUnknownKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("root = \"~/Repos\"\nbogus_key = 1\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("want error for unknown key")
	}
}

func TestZoxideEnabled(t *testing.T) {
	tests := []struct {
		name string
		toml string
		want bool
	}{
		{"absent means enabled", "root = \"~/Repos\"\n", true},
		{"explicitly disabled", "root = \"~/Repos\"\nzoxide = false\n", false},
		{"explicitly enabled", "root = \"~/Repos\"\nzoxide = true\n", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.toml")
			if err := os.WriteFile(path, []byte(tt.toml), 0o644); err != nil {
				t.Fatalf("WriteFile: %v", err)
			}
			cfg, err := Load(path)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if got := cfg.ZoxideEnabled(); got != tt.want {
				t.Errorf("ZoxideEnabled() = %v, want %v", got, tt.want)
			}
		})
	}
}

// The default config must not mention zoxide: the key exists to turn the
// integration off, and writing it out would freeze today's default into every
// config file created from now on.
func TestDefaultConfigOmitsZoxide(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if _, err := Load(path); err != nil {
		t.Fatalf("Load: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if strings.Contains(string(data), "zoxide") {
		t.Errorf("default config mentions zoxide:\n%s", data)
	}
}

func TestZoxideDisabledSurvivesRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	cfg := Default()
	off := false
	cfg.Zoxide = &off
	if err := cfg.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.ZoxideEnabled() {
		t.Error("zoxide = false was lost on round trip")
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		hosts   []Host
		wantErr string
	}{
		{"valid", []Host{{Name: "gh", Host: "github.com", Protocol: "ssh"}}, ""},
		{"bad alias chars", []Host{{Name: "Bad.Name", Host: "x.com", Protocol: "ssh"}}, "alias"},
		{"dup name", []Host{{Name: "a", Host: "x.com", Protocol: "ssh"}, {Name: "a", Host: "y.com", Protocol: "ssh"}}, "duplicate"},
		{"dup host", []Host{{Name: "a", Host: "x.com", Protocol: "ssh"}, {Name: "b", Host: "x.com", Protocol: "ssh"}}, "duplicate"},
		{"bad protocol", []Host{{Name: "a", Host: "x.com", Protocol: "ftp"}}, "protocol"},
		{"empty host", []Host{{Name: "a", Host: "", Protocol: "ssh"}}, "hostname"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{Root: "~/Repos", ProbeTimeoutSeconds: 5, Hosts: tt.hosts}
			err := cfg.Validate()
			if tt.wantErr == "" && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Fatalf("error = %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestDefaultPathXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/xdg")
	p, err := DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	if p != filepath.Join("/xdg", "repos", "config.toml") {
		t.Errorf("got %q", p)
	}
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "/home/u")
	p, _ = DefaultPath()
	if p != filepath.Join("/home/u", ".config", "repos", "config.toml") {
		t.Errorf("got %q", p)
	}
}

func TestRootDirExpandsTilde(t *testing.T) {
	t.Setenv("HOME", "/home/u")
	cfg := &Config{Root: "~/Repos"}
	got, err := cfg.RootDir()
	if err != nil {
		t.Fatal(err)
	}
	if got != "/home/u/Repos" {
		t.Errorf("got %q", got)
	}
}

func TestRootDirAbsolutizes(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{"repos", "./repos", "../repos", "a/../repos"} {
		cfg := &Config{Root: root}
		got, err := cfg.RootDir()
		if err != nil {
			t.Fatal(err)
		}
		if !filepath.IsAbs(got) {
			t.Errorf("RootDir() for %q = %q, want an absolute path", root, got)
		}
		if want := filepath.Join(wd, root); got != want {
			t.Errorf("RootDir() for %q = %q, want %q", root, got, want)
		}
	}
}

func TestHostLookups(t *testing.T) {
	cfg := &Config{Hosts: []Host{
		{Name: "github", Host: "github.com", Protocol: "ssh"},
		{Name: "forge", Host: "forge.example.com", Protocol: "ssh"},
	}}
	if _, ok := cfg.HostByAlias("forge"); !ok {
		t.Error("HostByAlias(forge) not found")
	}
	if _, ok := cfg.HostByAlias("forge.example.com"); ok {
		t.Error("HostByAlias must not match hostnames")
	}
	if h, ok := cfg.HostFor("forge.example.com"); !ok || h.Name != "forge" {
		t.Error("HostFor by hostname failed")
	}
	if got := cfg.AliasNames(); len(got) != 2 || got[0] != "github" {
		t.Errorf("AliasNames = %v", got)
	}
}

func TestHostUserDefault(t *testing.T) {
	if (Host{}).User() != "git" {
		t.Error("default ssh user must be git")
	}
	if (Host{SSHUser: "u"}).User() != "u" {
		t.Error("explicit ssh user ignored")
	}
}
