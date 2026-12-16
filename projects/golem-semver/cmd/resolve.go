package cmd

import "github.com/spf13/cobra"

const resolveLong = `resolve groups the deterministic resolution commands:

  resolve release            decide which components must build, test, version and
                             release for a set of changed paths (the selective-build
                             engine; emits a stable JSON contract for CI).
  resolve version-conflicts  deterministically reconcile a version.yaml merge
                             conflict, or install the git merge-driver that does it
                             automatically during a rebase.

Both are repository-agnostic and driven by data (components.yaml, version.yaml),
never by repository-specific code in this binary.`

// newResolveCmd groups the resolution subcommands. It has no action of its own;
// running it prints help so the two distinct resolvers stay discoverable.
func newResolveCmd() *cobra.Command {
	command := &cobra.Command{
		Use:   cmdResolve,
		Short: "Deterministic build/release and version-conflict resolution",
		Long:  resolveLong,
		Args:  cobra.NoArgs,
	}
	command.AddCommand(newResolveReleaseCmd(), newResolveVersionConflictsCmd())
	return command
}
