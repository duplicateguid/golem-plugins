package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// helperEnv makes TestConsoleHelper run a command as the plugin would.
const helperEnv = "GOLEM_STATS_TEST_CONSOLE"

// newPTY returns the side of the terminal and the path of the side of the
// command.
func newPTY(t *testing.T) (*os.File, string) {
	t.Helper()
	fd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	if err != nil {
		t.Skipf("no pseudo terminals here: %v", err)
	}
	terminal := os.NewFile(uintptr(fd), "ptmx")
	t.Cleanup(func() { _ = terminal.Close() })
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		t.Fatal(err)
	}
	n, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	if err != nil {
		t.Fatal(err)
	}
	if err := unix.IoctlSetWinsize(fd, unix.TIOCSWINSZ, &unix.Winsize{Row: 50, Col: 100, Xpixel: 900, Ypixel: 1000}); err != nil {
		t.Fatal(err)
	}
	return terminal, fmt.Sprintf("/dev/pts/%d", n)
}

func openTestTTY(t *testing.T, path string) *tty {
	t.Helper()
	c, err := openTTY(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func modeOf(t *testing.T, c *tty) unix.Termios {
	t.Helper()
	mode, err := unix.IoctlGetTermios(c.fd, ioctlGetMode)
	if err != nil {
		t.Fatal(err)
	}
	return *mode
}

// readUntil reads what the command writes until it has the text. A command that
// ended reads as an error.
func readUntil(t *testing.T, terminal *os.File, text string) string {
	t.Helper()
	if err := terminal.SetReadDeadline(time.Now().Add(20 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var got []byte
	buf := make([]byte, 4096)
	for !bytes.Contains(got, []byte(text)) {
		n, err := terminal.Read(buf)
		got = append(got, buf[:n]...)
		if err != nil {
			t.Fatalf("no %q in %q: %v", text, got, err)
		}
	}
	return string(got)
}

// unread returns what is left for the shell, which reads without waiting.
func unread(t *testing.T, c *tty) string {
	t.Helper()
	mode := modeOf(t, c)
	mode.Lflag &^= unix.ICANON
	mode.Cc[unix.VMIN], mode.Cc[unix.VTIME] = 0, 1
	if err := unix.IoctlSetTermios(c.fd, unix.TCSETS, &mode); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 256)
	n, err := c.read(buf)
	if err != nil {
		t.Fatal(err)
	}
	return string(buf[:n])
}

func TestTTY(t *testing.T) {
	for _, tt := range []struct {
		name, reply string
		want        answer
	}{
		{"kitty", replyKitty, answer{true, true}},
		{"no images", replyPlain, answer{replied: true}},
		{"silent", "", answer{}},
		{"half a reply", replyKitty[:12], answer{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			terminal, path := newPTY(t)
			c := openTestTTY(t, path)
			before := modeOf(t, c)
			// The reply waits before it is asked for, so nothing depends on timing.
			setRaw(t, c, before)
			if _, err := io.WriteString(terminal, tt.reply); err != nil {
				t.Fatal(err)
			}
			raw := modeOf(t, c)
			got, err := ask(c, time.Now)
			if err != nil || got != tt.want {
				t.Errorf("ask = %+v, %v, want %+v", got, err, tt.want)
			}
			if after := modeOf(t, c); after != raw {
				t.Errorf("mode = %+v, want %+v", after, raw)
			}
			if left := unread(t, c); left != "" {
				t.Errorf("%q is left for the shell", left)
			}
			readUntil(t, terminal, kittyQuery)
			if w, h := c.cellSize(); w != 9 || h != 20 {
				t.Errorf("a cell is %d by %d", w, h)
			}
		})
	}
}

// setRaw lets a reply through that comes before enter, which a terminal in its
// usual mode would hold back until the end of a line.
func setRaw(t *testing.T, c *tty, mode unix.Termios) {
	t.Helper()
	mode.Lflag &^= unix.ICANON | unix.ECHO
	if err := unix.IoctlSetTermios(c.fd, unix.TCSETS, &mode); err != nil {
		t.Fatal(err)
	}
}

func TestTTYErrors(t *testing.T) {
	if _, err := openTTY(t.TempDir()); err == nil {
		t.Error("opened a directory as a terminal")
	}
	c := openTestTTY(t, os.DevNull)
	if _, err := ask(c, time.Now); !errors.Is(err, unix.ENOTTY) {
		t.Errorf("asked %s: %v", os.DevNull, err)
	}
	if w, h := c.cellSize(); w != 0 || h != 0 {
		t.Errorf("%s has cells of %d by %d", os.DevNull, w, h)
	}
	if _, err := (&tty{fd: -1}).Write([]byte("x")); !errors.Is(err, unix.EBADF) {
		t.Errorf("wrote to a closed terminal: %v", err)
	}
}

// Signals that come while the terminal is asked end the command afterwards.
func TestSignalsAreHeldBack(t *testing.T) {
	_, path := newPTY(t)
	c := openTestTTY(t, path)
	if err := c.enter(); err != nil {
		t.Fatal(err)
	}
	if err := c.leave(true); err != nil {
		t.Fatal(err)
	}
	if c.resend([]byte("ls")) {
		t.Error("interrupted without a signal")
	}
}

// TestConsoleHelper is not a test: TestCommandInTerminal starts it as a command
// that has a terminal of its own.
func TestConsoleHelper(t *testing.T) {
	if os.Getenv(helperEnv) == "" {
		t.Skip("only runs as a command of TestCommandInTerminal")
	}
	os.Args = []string{"golem-stats", cmdAchievements}
	code := Execute(devVersion)
	fmt.Println("status", code)
	os.Exit(code)
}

// The whole command, with stdin from elsewhere and a terminal that replies as
// recorded.
func TestCommandInTerminal(t *testing.T) {
	const ctrlC, ctrlBackslash, ctrlZ = "\x03", "\x1c", "\x1a"
	for _, tt := range []struct {
		name  string
		reply string
		// signal is sent to the command before the reply.
		signal syscall.Signal
		// want is in the output of a command that ends by itself.
		want string
		code int
		// killed is the signal that ends the command.
		killed syscall.Signal
		// stops tells that the command is stopped before it goes on.
		stops bool
	}{
		{name: "kitty", reply: replyKitty, want: "\x1b_Ga=T"},
		{name: "no images", reply: replyPlain, want: "≡"},
		{name: "silent", want: "≡"},
		{name: "Ctrl+C", reply: ctrlC + replyKitty, want: "status 1", code: exitFailed},
		{name: "Ctrl+C in a silent one", reply: ctrlC, want: "status 1", code: exitFailed},
		// Go ends a program with this status when it gets SIGQUIT.
		{name: "quit key", reply: ctrlBackslash + replyKitty, code: 2},
		{name: "Ctrl+Z", reply: ctrlZ + replyKitty, want: "\x1b_Ga=T", stops: true},
		{name: "stopped", signal: unix.SIGTSTP, reply: replyKitty, want: "\x1b_Ga=T", stops: true},
		{name: "terminated", signal: unix.SIGTERM, reply: replyKitty, killed: unix.SIGTERM},
	} {
		t.Run(tt.name, func(t *testing.T) {
			terminal, path := newPTY(t)
			c := openTestTTY(t, path)
			before := modeOf(t, c)
			side := os.NewFile(uintptr(mustDup(t, c.fd)), path)
			defer func() { _ = side.Close() }()

			cmd := exec.Command(os.Args[0], "-test.run=^TestConsoleHelper$")
			cmd.Env = []string{
				helperEnv + "=1", "TERM=xterm-256color", "HOME=" + t.TempDir(), "GOLEM_CONFIG_DIR=" + t.TempDir(),
				"GOTRACEBACK=none",
			}
			cmd.Dir = t.TempDir()
			cmd.Stdout, cmd.Stderr = side, side
			cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 1}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			waited := false
			defer func() {
				if !waited {
					_ = cmd.Process.Kill()
					_ = cmd.Wait()
				}
			}()
			readUntil(t, terminal, kittyQuery)
			if tt.signal != 0 {
				if err := cmd.Process.Signal(tt.signal); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := io.WriteString(terminal, tt.reply); err != nil {
				t.Fatal(err)
			}
			if tt.stops {
				waitStopped(t, cmd.Process.Pid)
				if stopped := modeOf(t, c); stopped != before {
					t.Errorf("mode while stopped = %+v, want %+v", stopped, before)
				}
				if err := cmd.Process.Signal(unix.SIGCONT); err != nil {
					t.Fatal(err)
				}
			}
			if tt.want != "" {
				out := readUntil(t, terminal, fmt.Sprintf("status %d", tt.code))
				if !strings.Contains(out, tt.want) {
					t.Errorf("no %q in %q", tt.want, out)
				}
				if strings.Contains(out, "ERROR") {
					t.Errorf("an error is shown: %q", out)
				}
			}
			// Whatever is still written has to be read, or the command waits.
			go func() { _, _ = io.Copy(io.Discard, terminal) }()
			_ = cmd.Wait()
			waited = true
			status := cmd.ProcessState.Sys().(syscall.WaitStatus)
			if tt.killed != 0 && status.Signal() != tt.killed || tt.killed == 0 && status.ExitStatus() != tt.code {
				t.Errorf("ended with %v, want signal %d or status %d", cmd.ProcessState, tt.killed, tt.code)
			}
			if after := modeOf(t, c); after != before {
				t.Errorf("mode = %+v, want %+v", after, before)
			}
			if left := unread(t, c); left != "" {
				t.Errorf("%q is left for the shell", left)
			}
		})
	}
}

// waitStopped waits for the command to be stopped, as a shell would see it.
func waitStopped(t *testing.T, pid int) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		var status unix.WaitStatus
		got, err := unix.Wait4(pid, &status, unix.WUNTRACED|unix.WNOHANG, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got == pid {
			if !status.Stopped() {
				t.Fatalf("the command ended instead of stopping: %v", status)
			}
			return
		}
	}
	t.Fatal("the command did not stop")
}

func mustDup(t *testing.T, fd int) int {
	t.Helper()
	dup, err := unix.FcntlInt(uintptr(fd), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	return dup
}
