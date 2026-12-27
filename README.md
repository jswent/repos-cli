# repos

Minimal CLI that clones git repositories into `~/Repos/<owner>/<repo>` and
resolves shorthand names against an ordered list of git hosts.

## Install

With Go (see `go.mod` for the required version):

    go install github.com/jswent/repos-cli/cmd/repos@latest

On Debian or Ubuntu, install the `.deb`, which pulls in `git`:

    VERSION=0.1.0 ARCH=$(dpkg --print-architecture)  # amd64 or arm64
    curl -fLO "https://github.com/jswent/repos-cli/releases/download/v${VERSION}/repos_${VERSION}_${ARCH}.deb"
    sudo apt install "./repos_${VERSION}_${ARCH}.deb"

Tarballs for Linux and macOS (amd64 and arm64) are on the
[releases page](https://github.com/jswent/repos-cli/releases); unpack one and
put `repos` on your `PATH`. `git` must be installed.

Hosts use SSH by default, so on a new machine set up a key and run
`ssh -T git@github.com` once to accept the host key. Otherwise shorthand names
fail with `Host key verification failed`. To avoid SSH, set
`protocol = "https"` for the host in the config file.

## Usage

    repos add jswent/repos-cli                       # resolve hosts in priority order, clone via SSH
    repos add forge:jswent/private-repo              # clone from the host aliased "forge"
    repos add --host forge.stech-intra.net o/r       # one-off host override
    repos add git@forge.stech-intra.net:jswent/x     # full URLs clone directly
    repos add https://forge.stech-intra.net/jswent/x

    repos list -v                                    # cloned repos with origins
    repos path repos-cli                             # print a repo's path
    repos rm jswent/old-thing                        # delete a clone (confirms; warns if dirty)
    repos rm --force jswent/old-thing                # skip the confirmation prompt (-f)

## Hosts

    repos config                                     # interactive priority editor (TUI)
    repos config list
    repos config add-host forge.stech-intra.net --name forge
    repos config remove-host forge

Config lives at `~/.config/repos/config.toml`, or
`$XDG_CONFIG_HOME/repos/config.toml` when `XDG_CONFIG_HOME` is set. It is
created with defaults on first run. Host order in the file IS the
resolution priority. Shorthand names probe each host with `git ls-remote`
(5s timeout, `probe_timeout_seconds` to change) and clone from the first hit.

## zoxide

If [zoxide](https://github.com/ajeetdsouza/zoxide) is installed, `add` records
the clone in its index and `rm` drops it again, so a freshly cloned repo is
reachable with `z <repo>` without visiting it first. Re-running `add` on an
existing clone bumps its rank. The integration is best-effort: it never fails
a clone, and it does nothing when zoxide is not on `PATH`. To turn it off:

    zoxide = false                                   # in config.toml

## Shell helper

    rcd() { cd "$(repos path "$1")" || return }
