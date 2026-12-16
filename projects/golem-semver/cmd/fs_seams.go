package cmd

import "os"

// Injectable filesystem seams so the write- and mkdir-failure branches are
// unit-testable by injection rather than by chmod. Permission bits are not a
// portable failure trigger: root bypasses them entirely, so a chmod-based test
// silently succeeds (and therefore fails its assertion) whenever the suite runs
// as root, which is the case inside the containerised CI build.
var (
	writeFileFn = os.WriteFile
	mkdirAllFn  = os.MkdirAll
)
