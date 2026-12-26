package cmd

import (
	"context"
	"errors"
	"io"

	"charm.land/fang/v2"
	"charm.land/lipgloss/v2"
)

// renderError is fang's error handler with the message printed verbatim, as
// Golem core prints its own. fang's default rewrites the first word, joins
// every line and appends a full stop, which corrupts repository names, paths and
// commands meant to be copied.
func renderError(w io.Writer, styles fang.Styles, err error) {
	// Whoever pressed Ctrl+C knows why the command ended.
	if errors.Is(err, context.Canceled) {
		return
	}
	say(w, "%s", styles.ErrorHeader.String())
	say(w, "%s", styles.ErrorText.UnsetTransform().Render(err.Error()))
	say(w, "")
	if !errors.Is(err, errUsage) && !errors.Is(err, errUnknownSubcommand) {
		return
	}
	say(w, "%s", lipgloss.JoinHorizontal(
		lipgloss.Left,
		styles.ErrorText.UnsetWidth().UnsetTransform().Render("Try"),
		styles.Program.Flag.Render(" --help "),
		styles.ErrorText.UnsetWidth().UnsetMargins().UnsetTransform().Render("for usage."),
	))
	say(w, "")
}
