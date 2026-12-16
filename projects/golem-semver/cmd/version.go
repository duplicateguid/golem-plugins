package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

// newVersionCmd prints the embedded build metadata.
func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   cmdVersion,
		Short: "Print " + progName + " version, commit and build date",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			_, err := fmt.Fprintf(command.OutOrStdout(),
				versionLinePrefix+"%s\ncommit: %s\nbuilt: %s\n",
				Version, GitCommit, BuildDate)
			return err
		},
	}
}
