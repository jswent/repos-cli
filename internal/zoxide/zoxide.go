// Package zoxide records and forgets directories in the zoxide index by
// shelling out to the zoxide binary. zoxide stores its database in a private
// binary format, so its CLI is the only supported way in.
//
// Every call is best-effort: a missing zoxide binary is not an error, and
// callers are expected to keep going when one is returned.
package zoxide

import (
	"context"
	"fmt"
	"os/exec"
)

// Add records dir in the zoxide index, creating the entry or bumping its rank.
func Add(ctx context.Context, dir string) error {
	return run(ctx, "add", dir)
}

// Remove drops dir from the zoxide index. zoxide fails when the path was
// never indexed, which is the common case for a repo cloned before the
// integration was enabled; callers ignore that.
func Remove(ctx context.Context, dir string) error {
	return run(ctx, "remove", dir)
}

// run invokes a zoxide subcommand on dir, doing nothing if zoxide is not
// installed. The environment is inherited so the user's _ZO_DATA_DIR,
// _ZO_EXCLUDE_DIRS and _ZO_RESOLVE_SYMLINKS settings still apply, and output
// is discarded so zoxide's diagnostics do not interleave with ours.
func run(ctx context.Context, sub, dir string) error {
	bin, err := exec.LookPath("zoxide")
	if err != nil {
		return nil
	}
	// "--" so a path that looks like a flag is still treated as a path.
	if err := exec.CommandContext(ctx, bin, sub, "--", dir).Run(); err != nil {
		return fmt.Errorf("zoxide %s %s: %w", sub, dir, err)
	}
	return nil
}
