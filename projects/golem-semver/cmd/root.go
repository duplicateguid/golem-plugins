// Package cmd defines the golem-semver Cobra command tree: it computes
// repo/component versions, resolves version.yaml merge conflicts
// deterministically, and resolves selective build/test/version/release sets from
// a repository-owned component manifest.
//
// The tree is repository-agnostic — all repository-specific policy is data
// (version.yaml, components.yaml), never code here. Configuration is layered by
// viper: defaults < config file (golem-semver.yaml) < GOLEM_SEMVER_* environment.
package cmd

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/charmbracelet/fang"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// configFile is the optional explicit config-file path (persistent --config flag).
var configFile string

const rootLong = progName + ` is a deterministic versioning CLI, run as ` + "`" + pluginInvocation +
	" <command>`" + ` when installed as a Golem plugin.

It provides:
  • repo-version               — deterministic repo/component semver from version.yaml
  • bump                       — in-place canonical version.yaml bump (major|minor|patch, --pre/--release)
  • deconflict                 — deterministic version.yaml conflict resolver
  • resolve release            — selective build/test/version/release from a component manifest
  • resolve version-conflicts  — deterministic version.yaml merge-conflict resolution (+ git merge-driver)

Every repository-specific decision is data (version.yaml, components.yaml), never
code in this binary, so the same tool serves every repository. Configuration is
layered: defaults, then an optional ` + configFileName + `, then ` + envPrefix + `_* environment.`

// NewRootCmd builds the command tree with independent flag state so tests can
// construct isolated instances.
func NewRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:               progName,
		Short:             "Deterministic versioning CLI",
		Long:              rootLong,
		Version:           Version,
		SilenceUsage:      true,
		SilenceErrors:     true,
		PersistentPreRunE: rootPreRun,
	}
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	root.PersistentFlags().StringVar(&configFile, "config", "",
		"config file (default: ./"+configFileName+" or "+userConfigDir+"/"+configFileName+")")

	root.AddCommand(
		newRepoVersionCmd(),
		newBumpCmd(),
		newDeconflictCmd(),
		newResolveCmd(),
		newUpdateCmd(),
		newVersionCmd(),
	)
	return root
}

// rootPreRun runs before every command and initialises viper configuration. It
// deliberately never checks for or installs updates: the binary may be owned by
// a package manager (aqua), and silently replacing it would break that
// manager's version pin. Updating is opt-in via `golem-semver update`.
func rootPreRun(_ *cobra.Command, _ []string) error {
	if err := initConfig(); err != nil {
		return usageErr(err)
	}
	return nil
}

// initConfig wires viper: an explicit --config file when given, otherwise a
// search for golem-semver.yaml in the working directory and the user config dir, plus
// GOLEM_SEMVER_* environment overrides. A missing config file is not an error.
func initConfig() error {
	viper.SetEnvPrefix(envPrefix)
	viper.SetEnvKeyReplacer(strings.NewReplacer("-", "_"))
	viper.AutomaticEnv()

	if configFile != "" {
		viper.SetConfigFile(configFile)
	} else {
		viper.SetConfigName(progName)
		viper.SetConfigType("yaml")
		viper.AddConfigPath(".")
		viper.AddConfigPath(userConfigDir)
	}

	if err := viper.ReadInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if configFile != "" || !isConfigNotFound(err, &notFound) {
			return fmt.Errorf("reading config: %w", err)
		}
	}
	return nil
}

// isConfigNotFound reports whether err is viper's "no config file found"
// sentinel (only meaningful when no explicit file was requested).
func isConfigNotFound(err error, target *viper.ConfigFileNotFoundError) bool {
	if e, ok := err.(viper.ConfigFileNotFoundError); ok {
		*target = e
		return true
	}
	return false
}

// Execute runs the root command tree under fang (styled help/errors, --version).
func Execute() error {
	return fang.Execute(
		context.Background(),
		NewRootCmd(),
		fang.WithVersion(Version),
		fang.WithErrorHandler(preserveFlagTokensErrorHandler),
	)
}

// preserveFlagTokensErrorHandler renders errors exactly like fang's default
// styled handler but guarantees command-line flag tokens survive verbatim.
//
// fang's default ErrorText style applies a "title-case the first word"
// transform. When an error message begins with a flag token (e.g.
// "--version-evidence is only valid with --changed-paths-file"), that transform
// rewrites the leading token to "--Version-Evidence", mutating the flag
// spelling. golem-semver's diagnostics are a consumer-tested contract — callers grep
// for and copy-paste exact "--flag" tokens — so we strip the transform for the
// whole error message. This preserves every "--..." token globally rather than
// patching individual message strings.
func preserveFlagTokensErrorHandler(w io.Writer, styles fang.Styles, err error) {
	styles.ErrorText = styles.ErrorText.UnsetTransform()
	fang.DefaultErrorHandler(w, styles, err)
}
