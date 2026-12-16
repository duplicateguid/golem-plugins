package cmd

// Build metadata embedded at link time via
// -ldflags "-X <module>/cmd.Version=… -X <module>/cmd.GitCommit=… -X <module>/cmd.BuildDate=…".
// Release builds inject these; the defaults apply to plain `go build` / `go run`
// (dev) builds.
var (
	// Version is the semantic version of this binary.
	Version = "dev"
	// GitCommit is the short git commit hash the binary was built from.
	GitCommit = "unknown"
	// BuildDate is the UTC build date (YYYY-MM-DD).
	BuildDate = "unknown"
)
