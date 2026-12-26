//go:build linux || darwin

package cmd

import (
	"bytes"
	"errors"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/sys/unix"
)

const ttyPath = "/dev/tty"

var errBackground = errors.New("the command does not run in the foreground of its terminal")

// tty is a terminal device.
type tty struct {
	fd int
	// before is the mode that leave restores.
	before *unix.Termios
	// signals holds back what would end the command before it restored the mode.
	signals chan os.Signal
}

func openConsole() (console, error) {
	t, err := openTTY(ttyPath)
	if err != nil {
		return nil, err
	}
	// Changing the mode from the background would stop the command.
	if group, err := unix.IoctlGetInt(t.fd, unix.TIOCGPGRP); err != nil || group != unix.Getpgrp() {
		_ = t.Close()
		return nil, errBackground
	}
	return t, nil
}

func openTTY(path string) (*tty, error) {
	fd, err := unix.Open(path, unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return &tty{fd: fd}, nil
}

func (t *tty) Close() error { return unix.Close(t.fd) }

// enter turns off the signals of the keys too. gol would otherwise end at Ctrl+C
// and the shell be back before the mode is restored and the replies are read.
func (t *tty) enter() error {
	before, err := unix.IoctlGetTermios(t.fd, ioctlGetMode)
	if err != nil {
		return err
	}
	t.signals = make(chan os.Signal, 8)
	signal.Notify(t.signals, unix.SIGINT, unix.SIGTERM, unix.SIGHUP, unix.SIGQUIT, unix.SIGTSTP)
	mode := *before
	mode.Lflag &^= unix.ECHO | unix.ICANON | unix.ISIG
	// A read returns after a tenth of a second without input.
	mode.Cc[unix.VMIN], mode.Cc[unix.VTIME] = 0, 1
	if err := unix.IoctlSetTermios(t.fd, ioctlSetMode, &mode); err != nil {
		signal.Stop(t.signals)
		return err
	}
	t.before = before
	return nil
}

func (t *tty) leave(discard bool) error {
	request := uint(ioctlSetMode)
	if discard {
		request = ioctlSetModeDiscard
	}
	err := retry(func() error { return unix.IoctlSetTermios(t.fd, request, t.before) })
	signal.Stop(t.signals)
	return err
}

// resend sends the signals of keys to every process in the foreground, as the
// terminal would have, and those that were held back to this one.
func (t *tty) resend(input []byte) bool {
	interrupted := false
	send := func(pid int, s syscall.Signal) {
		interrupted = interrupted || s == unix.SIGINT
		_ = unix.Kill(pid, s)
		// signal.Stop does not give SIGTSTP its default action back, so it
		// stops the others but not this process.
		if s == unix.SIGTSTP {
			_ = unix.Kill(unix.Getpid(), unix.SIGSTOP)
		}
	}
	for key, s := range map[int]syscall.Signal{
		unix.VINTR: unix.SIGINT, unix.VQUIT: unix.SIGQUIT, unix.VSUSP: unix.SIGTSTP,
	} {
		// A key that is turned off is 0 on Linux and 255 on macOS.
		if c := t.before.Cc[key]; c != 0 && c != 255 && bytes.IndexByte(input, c) >= 0 {
			send(0, s)
		}
	}
	for {
		select {
		case s := <-t.signals:
			send(unix.Getpid(), s.(syscall.Signal))
		default:
			return interrupted
		}
	}
}

func (t *tty) read(p []byte) (n int, err error) {
	err = retry(func() error {
		n, err = unix.Read(t.fd, p)
		return err
	})
	return max(n, 0), err
}

func (t *tty) Write(p []byte) (n int, err error) {
	for n < len(p) && err == nil {
		var wrote int
		err = retry(func() error {
			wrote, err = unix.Write(t.fd, p[n:])
			return err
		})
		n += max(wrote, 0)
	}
	return n, err
}

func (t *tty) cellSize() (width, height int) {
	size, err := unix.IoctlGetWinsize(t.fd, unix.TIOCGWINSZ)
	if err != nil || size.Col == 0 || size.Row == 0 {
		return 0, 0
	}
	return int(size.Xpixel / size.Col), int(size.Ypixel / size.Row)
}

// retry repeats a system call that a signal interrupted.
func retry(call func() error) error {
	for {
		if err := call(); !errors.Is(err, unix.EINTR) {
			return err
		}
	}
}
