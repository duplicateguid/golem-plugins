package cmd

// Command names referenced in multiple places (cobra Use fields, switches).
// Centralised so they stay consistent.
const (
	// progName is the binary/config name, used for the root command's Use
	// field, viper's config name, and test argv[0].
	progName = "golem-semver"

	// pluginInvocation is what users type to run the tool through its Golem
	// plugin. The plugin's binary lives in the plugin directory rather than on
	// PATH, so help and hints use this form.
	pluginInvocation = "gol " + pluginName

	// pluginName is the name Golem knows this plugin by.
	pluginName = "semver"

	// versionLinePrefix starts the first line of `version` output, which the
	// registered merge driver checks before handing over to the binary.
	versionLinePrefix = progName + " version: "

	// envPrefix namespaces the environment overrides (GOLEM_SEMVER_*).
	envPrefix = "GOLEM_SEMVER"

	// configFileName and userConfigDir locate the optional config file, which is
	// searched for in the working directory and then the user config directory.
	configFileName = progName + ".yaml"
	userConfigDir  = "$HOME/.config/" + progName

	cmdResolve = "resolve"
	cmdUpdate  = "update"
	cmdVersion = "version"

	cmdRepoVersion = "repo-version"
	cmdBump        = "bump"
	cmdDeconflict  = "deconflict"

	cmdRelease          = "release"
	cmdVersionConflicts = "version-conflicts"
	cmdMergeDriver      = "merge-driver"

	// keyMajor, keyMinor and keyPatch are the version.yaml numeric component
	// keys. They are centralised here because they recur across the repo-version
	// JSON payload and the bump command's parsing/help so the literals live once.
	keyMajor = "major"
	keyMinor = "minor"
	keyPatch = "patch"
)
