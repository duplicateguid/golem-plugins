package cmd

import "golang.org/x/sys/unix"

// The requests that read the mode of a terminal, set it once everything was
// written, and drop unread input as well.
const (
	ioctlGetMode        = unix.TCGETS
	ioctlSetMode        = unix.TCSETSW
	ioctlSetModeDiscard = unix.TCSETSF
)
