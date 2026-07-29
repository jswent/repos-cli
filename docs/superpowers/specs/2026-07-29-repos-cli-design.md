# `repos` CLI — Design Spec

**Date:** 2026-07-29
**Status:** Approved for planning

## Purpose

A minimal, fast CLI that clones git repositories into a standard local layout
(`~/Repos/<owner>/<repo>`) and resolves shorthand names (`owner/repo`) against
an ordered list of configured git hosts — GitHub first by default, private
forges (e.g. a Forgejo instance) as fallbacks.

## Goals

- `repos add jswent/repos-cli` clones `git@github.com:jswent/repos-cli` into
  `~/Repos/jswent/repos-cli` with zero configuration.
- Full git URLs (SSH scp-style, `ssh://`, `https://`) clone directly into the
  same layout.
- Additional hosts can be configured; shorthand resolution probes them in
  priority order.
- Priority is reorderable interactively and overridable per invocation.

## Non-Goals (v1)

- No forge API integrations (no tokens, no repo creation, no forks/PRs).
- No host-specific path schemes (GitLab subgroups would nest as extra path
  segments naturally if ever needed).
- No bulk operations (update-all, sync).
- No fuzzy finder.

## Commands

```
repos add [--host <alias|hostname>] <owner/repo | alias:owner/repo | git-url>
repos list [-v]
repos path <owner/repo | repo>
repos rm [--force] <owner/repo>
repos config [list | add-host | remove-host]
```

## Configuration

TOML at `$XDG_CONFIG_HOME/repos/config.toml` (default
`~/.config/repos/config.toml`). Auto-created on first run with GitHub only.

```toml
root = "~/Repos"
probe_timeout_seconds = 5

[[hosts]]
name = "github"                  # alias — usable with --host and alias: prefix
host = "github.com"
protocol = "ssh"                 # ssh | https
ssh_user = "git"                 # default "git"

[[hosts]]
name = "forge"
host = "forge.stech-intra.net"
protocol = "ssh"
```

**Array order is resolution priority.** There is no separate priority field;
reordering the list is the single mechanism shared by the file, the TUI, and
the resolver.

Constraints:
- `name` must match `[a-z0-9_-]+` (no dots, no `@`, no `/`) and be unique.
  This guarantees alias-prefix parsing (below) is unambiguous.
- `host` must be unique.
- `root` supports `~` expansion.

## `add` — input forms

| Input | Behavior |
|---|---|
| `owner/repo` | Resolve via host priority list |
| `alias:owner/repo` | Direct clone from the host with that configured alias |
| `owner/repo --host <alias\|hostname>` | Direct clone from that host (a hostname not present in config is allowed) |
| `git@host:owner/repo[.git]` | Direct clone (scp-style SSH) |
| `ssh://git@host/owner/repo[.git]` | Direct clone |
| `https://host/owner/repo[.git]` | Direct clone over HTTPS, URL used as given |
| `file:///path/to/owner/repo[.git]` | Direct clone; owner/repo derived from the last two path segments (local mirrors, hermetic tests) |

Destination is always `<root>/<owner>/<repo>`, derived from owner/repo — never
from the host.

### Alias-prefix disambiguation

Input matching `<word>:<owner>/<repo>` where `<word>` contains no `@`, `.`, or
`/` is treated as an alias prefix. If `<word>` is not a configured host alias,
`add` errors and lists known aliases — it never silently falls through to
treating the word as a hostname. Inputs with `@` or a dot before the `:` parse
as scp-style URLs. If both an alias prefix and `--host` are given and they
disagree, error.

### Resolution algorithm (shorthand only)

1. Iterate configured hosts in priority order.
2. For each, build the clone URL from the host's `protocol`/`ssh_user` and run
   `git ls-remote <url> HEAD` with `probe_timeout_seconds` timeout.
3. First success wins: clone from that host and stop.
4. If every host fails, print one line per host with the failure class —
   *not found*, *timeout*, or *auth/connection error* — so a down VPN is
   distinguishable from a missing repo. Exit non-zero.

With `--host` or an alias prefix, probing is skipped entirely; `git clone`
runs directly and its own error surfaces on failure.

### Collision policy

First match wins. If the destination directory already exists, `add` is a
no-op that prints the path and the existing `origin` URL. To get a repo from a
different host, the user removes the clone first. Only one copy per
`owner/repo` ever exists locally.

### Cloning

Shell out to `git clone <url> <dest>` with inherited stdout/stderr (native
progress output; uses the user's SSH config, agent, and credential helpers).
Parent directories are created as needed. No embedded git library.

## `list`

Walk `<root>` exactly two levels deep; print `owner/repo` for each directory
containing `.git`, sorted. `-v` appends the `origin` remote URL. Non-git
directories at depth 2 are skipped silently.

## `path`

Print the absolute path for `owner/repo` and exit 0. A bare `repo` argument
resolves if exactly one owner has it; if several do, exit non-zero listing the
candidates; if none, exit non-zero with "not found". README documents the
companion shell function:

```sh
rcd() { cd "$(repos path "$1")" || return }
```

## `rm`

Accepts the same name forms as `path` (`owner/repo`, or bare `repo` if
unique). Show the resolved path; warn if the working tree is dirty
(`git status --porcelain`) or has commits not present on any remote-tracking
branch; prompt for confirmation; delete the directory. `--force` skips the
prompt (warnings still print). Empty leftover `<owner>` directories are
removed.

## `config`

- `repos config` — bubbletea TUI: ↑/↓ select a host, `J`/`K` (or shift+arrows)
  move it, `d` delete (with inline confirm), `enter` save, `q`/`esc` cancel
  without saving. When stdout is not a TTY, behaves as `config list`.
- `repos config list` — plain ordered printout: index, name, host, protocol.
- `repos config add-host <hostname> [--name <alias>] [--protocol ssh|https]` —
  appends at lowest priority; default alias is the first hostname label if it
  satisfies the name constraints and is unused, otherwise `--name` is required.
- `repos config remove-host <name|hostname>`.

Config writes are atomic (write temp file, rename).

## Implementation

- **Language:** Go, single static binary.
- **Dependencies:** `spf13/cobra` (commands/flags), bubbletea v2 + lipgloss v2
  (`charm.land/bubbletea/v2`, `charm.land/lipgloss/v2`) for the config TUI,
  `pelletier/go-toml/v2` (strict decoding catches config typos),
  `golang.org/x/term` (TTY detection). Git via `os/exec` only.
- **Layout:**
  - `cmd/repos/main.go` — entry point, ~5 lines.
  - `internal/cli` — cobra command definitions, thin.
  - `internal/config` — load/save/validate, defaults, atomic writes.
  - `internal/giturl` — parse all input forms into canonical
    `{host, owner, repo, protocol, sshUser}`; pure functions.
  - `internal/resolve` — priority iteration; probing behind a `Prober`
    interface for testability. Failure classification lives here.
  - `internal/git` — thin `os/exec` wrappers: `Probe` (ls-remote), `Clone`,
    `OriginURL`, `IsDirty`, `HasUnpushed`.
  - `internal/tui` — the reorder model.

## Error Handling

- Missing/corrupt config: corrupt fails with the TOML error and the file path;
  missing is regenerated with defaults.
- `git` binary absent: clear error at startup of any git-touching command.
- Probe failures are classified by `git ls-remote` exit code and stderr
  pattern (`Repository not found` / `Could not read from remote` etc.), with
  timeout tracked separately via context deadline.
- All errors go to stderr; exit codes: 0 success, 1 generic failure, 2 usage
  error.

## Testing

- Table-driven unit tests: `giturl` parsing (every input form plus
  malformed inputs), alias-prefix disambiguation, resolver ordering and
  failure aggregation with a mocked `Prober`, config load/save round-trips.
- Integration tests: `add` (direct URL), `list`, `path`, `rm` against local
  `file://` remotes created in a tempdir — no network required.
- TUI: manual verification (model unit tests only if cheap).
