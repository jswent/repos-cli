package giturl

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    Input
		wantErr string
	}{
		{"shorthand", "jswent/repos-cli", Input{Kind: Shorthand, Owner: "jswent", Repo: "repos-cli"}, ""},
		{"shorthand strips .git", "jswent/repos-cli.git", Input{Kind: Shorthand, Owner: "jswent", Repo: "repos-cli"}, ""},
		{"alias prefix", "forge:jswent/private-repo", Input{Kind: Alias, Alias: "forge", Owner: "jswent", Repo: "private-repo"}, ""},
		{"alias with digits", "gh2:o/r", Input{Kind: Alias, Alias: "gh2", Owner: "o", Repo: "r"}, ""},
		{"scp with user", "git@forge.stech-intra.net:jswent/repos-cli", Input{Kind: Direct, Owner: "jswent", Repo: "repos-cli", CloneURL: "git@forge.stech-intra.net:jswent/repos-cli"}, ""},
		{"scp with user and .git", "git@github.com:jswent/x.git", Input{Kind: Direct, Owner: "jswent", Repo: "x", CloneURL: "git@github.com:jswent/x.git"}, ""},
		{"scp dotted host no user", "forge.example.com:jswent/x", Input{Kind: Direct, Owner: "jswent", Repo: "x", CloneURL: "forge.example.com:jswent/x"}, ""},
		{"https", "https://forge.stech-intra.net/jswent/repos-cli", Input{Kind: Direct, Owner: "jswent", Repo: "repos-cli", CloneURL: "https://forge.stech-intra.net/jswent/repos-cli"}, ""},
		{"https .git", "https://github.com/o/r.git", Input{Kind: Direct, Owner: "o", Repo: "r", CloneURL: "https://github.com/o/r.git"}, ""},
		{"ssh url", "ssh://git@forge.example.com/o/r.git", Input{Kind: Direct, Owner: "o", Repo: "r", CloneURL: "ssh://git@forge.example.com/o/r.git"}, ""},
		{"file url last two segments", "file:///tmp/mirrors/o/r.git", Input{Kind: Direct, Owner: "o", Repo: "r", CloneURL: "file:///tmp/mirrors/o/r.git"}, ""},
		{"https deep path rejected", "https://gitlab.com/group/sub/repo", Input{}, "owner/repo"},
		{"https too shallow", "https://github.com/onlyowner", Input{}, "owner/repo"},
		{"bare word", "repos-cli", Input{}, "expected"},
		{"three segments", "a/b/c", Input{}, "expected"},
		{"empty owner", "/repo", Input{}, "expected"},
		{"empty repo", "owner/", Input{}, "expected"},
		{"invalid alias chars", "For.ge:o", Input{}, "expected"},
		{"alias missing repo", "forge:justowner", Input{}, "owner/repo"},
		{"file url empty owner segment", "file:///a//b", Input{}, "owner/repo"},
		{"leading colon", ":o/r", Input{}, "expected"},
		// Owner and repo become directory names: reject anything that could
		// walk out of (or alias) the repository root.
		{"file url dotdot owner", "file:///m/o/../r.git", Input{}, `must not be`},
		{"file url dotdot repo", "file:///m/o/..", Input{}, `must not be`},
		{"file url dot owner", "file:///m/./r.git", Input{}, `must not be`},
		{"file url repo is .git only", "file:///m/o/.git", Input{}, `must not be`},
		{"file url encoded dotdot", "file:///m/o%2f..%2fr.git", Input{}, `must not be`},
		{"shorthand dotdot repo", "jswent/..", Input{}, `must not be`},
		{"shorthand dotdot owner", "../x", Input{}, `must not be`},
		{"shorthand dot owner", "./x", Input{}, `must not be`},
		{"scp dotdot owner", "git@host:../r", Input{}, `must not be`},
		{"scp dotdot repo", "git@host:o/..", Input{}, `must not be`},
		{"https dotdot owner", "https://h/../r", Input{}, `must not be`},
		{"alias dotdot owner", "forge:../r", Input{}, `must not be`},
		{"alias dotdot repo", "forge:o/..", Input{}, `must not be`},
		{"ssh url dotdot owner", "ssh://git@h/../r.git", Input{}, `must not be`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.raw)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Parse(%q) err = %v, want containing %q", tt.raw, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse(%q): %v", tt.raw, err)
			}
			if got != tt.want {
				t.Errorf("Parse(%q) = %+v, want %+v", tt.raw, got, tt.want)
			}
		})
	}
}

func TestURLFor(t *testing.T) {
	if got := URLFor("ssh", "github.com", "git", "o", "r"); got != "git@github.com:o/r.git" {
		t.Errorf("ssh: got %q", got)
	}
	if got := URLFor("https", "forge.example.com", "git", "o", "r"); got != "https://forge.example.com/o/r.git" {
		t.Errorf("https: got %q", got)
	}
	if got := URLFor("ssh", "forge.example.com", "gituser", "o", "r"); got != "gituser@forge.example.com:o/r.git" {
		t.Errorf("custom user: got %q", got)
	}
}
