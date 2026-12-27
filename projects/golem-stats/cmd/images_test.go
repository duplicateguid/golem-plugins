package cmd

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image/png"
	"io"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"udit.ca/golem-stats/internal/ident"
	"udit.ca/golem-stats/internal/stats"
)

// What terminals reply to kittyQuery.
const (
	replyKitty = "\x1b_Gi=31;OK\x1b\\\x1b[?62;c"
	replyPlain = "\x1b[?64;1;2;6;9;15;18;21;22c" // xterm
	replyError = "\x1b_Gi=31;ENOTSUPPORTED:no images\x1b\\\x1b[?62;c"
)

// fakeConsole is a terminal that sends its replies one read at a time.
type fakeConsole struct {
	replies  []string
	cellW    int
	cellH    int
	enterErr error
	readErr  error
	writeErr error
	leaveErr error

	asked               string
	entered, left       int
	discarded, isClosed bool
}

func (f *fakeConsole) enter() error {
	if f.enterErr == nil {
		f.entered++
	}
	return f.enterErr
}

func (f *fakeConsole) leave(discard bool) error {
	f.left++
	f.discarded = discard
	return f.leaveErr
}

func (f *fakeConsole) Write(p []byte) (int, error) {
	f.asked += string(p)
	return len(p), f.writeErr
}

func (f *fakeConsole) read(p []byte) (int, error) {
	if len(f.replies) == 0 {
		return 0, f.readErr
	}
	n := copy(p, f.replies[0])
	f.replies = f.replies[1:]
	return n, nil
}

func (f *fakeConsole) resend(input []byte) bool { return bytes.IndexByte(input, 3) >= 0 }

func (f *fakeConsole) cellSize() (int, int) { return f.cellW, f.cellH }

func (f *fakeConsole) Close() error { f.isClosed = true; return nil }

// tick is a clock that moves on by half a second each time it is read.
func tick() func() time.Time {
	now := testNow
	return func() time.Time {
		now = now.Add(time.Second / 2)
		return now
	}
}

func TestAsk(t *testing.T) {
	broken := errors.New("broken")
	tests := []struct {
		name      string
		console   fakeConsole
		want      answer
		discarded bool
		err       error
		unread    int
	}{
		{name: "kitty", console: fakeConsole{replies: []string{replyKitty}}, want: answer{true, true}},
		{name: "kitty in pieces", console: fakeConsole{replies: []string{replyKitty[:5], replyKitty[5:14], replyKitty[14:]}}, want: answer{true, true}},
		{name: "no images", console: fakeConsole{replies: []string{replyPlain}}, want: answer{replied: true}},
		{name: "images are refused", console: fakeConsole{replies: []string{replyError}}, want: answer{replied: true}},
		{name: "keys around the reply", console: fakeConsole{replies: []string{"ls" + replyKitty + "\n"}}, want: answer{true, true}},
		{name: "silent", discarded: true},
		{name: "half a reply", console: fakeConsole{replies: []string{replyKitty[:12]}}, discarded: true},
		{
			name: "reads the reply after Ctrl+C", console: fakeConsole{replies: []string{"\x03", replyKitty, "next"}},
			err: context.Canceled, unread: 1,
		},
		{name: "Ctrl+C in a silent one", console: fakeConsole{replies: []string{"\x03"}}, discarded: true, err: context.Canceled},
		{name: "read fails", console: fakeConsole{readErr: broken}, discarded: true, err: broken},
		{name: "write fails", console: fakeConsole{writeErr: broken}, discarded: true, err: broken},
		{name: "mode is not restored", console: fakeConsole{replies: []string{replyKitty}, leaveErr: broken}, want: answer{true, true}, err: broken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ask(&tt.console, tick())
			if got != tt.want || !errors.Is(err, tt.err) || (err == nil) != (tt.err == nil) {
				t.Errorf("ask = %+v, %v, want %+v, %v", got, err, tt.want, tt.err)
			}
			c := tt.console
			if c.entered != 1 || c.left != 1 || c.discarded != tt.discarded {
				t.Errorf("entered %d and left %d times, discarded %v", c.entered, c.left, c.discarded)
			}
			if len(c.replies) != tt.unread || c.asked != kittyQuery {
				t.Errorf("unread %q, asked %q", c.replies, c.asked)
			}
		})
	}
	c := fakeConsole{enterErr: broken}
	if _, err := ask(&c, tick()); !errors.Is(err, broken) || c.left != 0 || c.asked != "" {
		t.Errorf("asked although the mode was not set: %v, %+v", err, c)
	}
}

var (
	kittyDrawn = regexp.MustCompile(`\x1b_Ga=T,f=100,q=2,C=1,c=4,r=2,m=[01];`)
	itermDrawn = regexp.MustCompile(`\x1b\]1337;File=inline=1;size=\d+;width=4;height=2;preserveAspectRatio=1:`)
)

func TestImages(t *testing.T) {
	const (
		symbols = "symbols"
		kitty   = "kitty"
		iterm   = "iterm"
	)
	xterm := map[string]string{envTerm: "xterm-256color"}
	with := func(pairs ...string) map[string]string {
		env := map[string]string{envTerm: xterm[envTerm]}
		for i := 0; i < len(pairs); i += 2 {
			env[pairs[i]] = pairs[i+1]
		}
		return env
	}
	tests := []struct {
		name  string
		flag  string
		env   map[string]string
		piped bool
		// reply is what the terminal says; without one it cannot be opened.
		reply string
		want  string
		asks  bool
	}{
		{name: "kitty", env: with(envTerm, "xterm-kitty"), reply: replyKitty, want: kitty, asks: true},
		{name: "no images", env: xterm, reply: replyPlain, want: symbols, asks: true},
		{name: "silent", env: with(envTermProgram, "iTerm.app"), reply: "x", want: symbols, asks: true},
		{name: "iTerm2", env: with(envTermProgram, "iTerm.app"), reply: replyPlain, want: iterm, asks: true},
		{name: "iTerm2 over SSH", env: with(envLCTerminal, "iTerm2"), reply: replyPlain, want: iterm, asks: true},
		{name: "WezTerm without kitty", env: with(envTermProgram, "WezTerm"), reply: replyPlain, want: iterm, asks: true},
		{name: "WezTerm with kitty", env: with(envTermProgram, "WezTerm"), reply: replyKitty, want: kitty, asks: true},
		{name: "started from iTerm2", env: with(envTermProgram, "ghostty", envLCTerminal, "iTerm2"), reply: replyPlain, want: symbols, asks: true},
		{name: "cannot be opened", env: xterm, want: symbols},
		{name: "not a terminal", env: xterm, piped: true, reply: replyKitty, want: symbols},
		{name: "no TERM", reply: replyKitty, want: symbols},
		{name: "dumb", env: with(envTerm, "dumb"), reply: replyKitty, want: symbols},
		{name: "tmux", env: with("TMUX", "/tmp/tmux"), reply: replyKitty, want: symbols},
		{name: "tmux over SSH", env: with(envTerm, "tmux-256color"), reply: replyKitty, want: symbols},
		{name: "screen", env: with("STY", "1.pts"), reply: replyKitty, want: symbols},
		{name: "screen over SSH", env: with(envTerm, "screen.xterm-256color"), reply: replyKitty, want: symbols},
		{name: "CI", env: with("CI", "true"), reply: replyKitty, want: symbols},
		{name: "VS Code", env: with(envTermProgram, "vscode"), reply: replyKitty, want: symbols},
		{name: "JetBrains", env: with("TERMINAL_EMULATOR", "JetBrains-JediTerm"), reply: replyKitty, want: symbols},
		{name: "never", flag: imagesNever, env: xterm, reply: replyKitty, want: symbols},
		{name: "always", flag: imagesAlways, env: with("TMUX", "x"), piped: true, reply: replyPlain, want: kitty},
		{name: "always without a terminal", flag: imagesAlways, want: kitty},
		{name: "always in iTerm2", flag: imagesAlways, env: with(envTermProgram, "iTerm.app"), want: iterm},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newFixture(t)
			getenv := fx.app.getenv
			fx.app.getenv = func(name string) string {
				if v, ok := tt.env[name]; ok {
					return v
				}
				return getenv(name)
			}
			fx.app.toTerminal = func() bool { return !tt.piped }
			c := &fakeConsole{replies: []string{tt.reply}}
			if tt.reply == "x" {
				c.readErr = io.ErrUnexpectedEOF // does not wait for the timeout
			}
			if tt.reply != "" {
				fx.app.openConsole = func() (console, error) { return c, nil }
			}
			args := []string{cmdAchievements}
			if tt.flag != "" {
				args = append(args, "--images", tt.flag)
			}
			root := newRootCmd(fx.app)
			var out bytes.Buffer
			root.SetOut(&out)
			root.SetArgs(args)
			if err := root.Execute(); err != nil {
				t.Fatal(err)
			}
			count := map[string]int{
				kitty: len(kittyDrawn.FindAllString(out.String(), -1)),
				iterm: len(itermDrawn.FindAllString(out.String(), -1)),
			}
			drawn := strings.Count(ansi.Strip(out.String()), "\n") / badgeRows
			for name, n := range count {
				if want := name == tt.want; (n == drawn) != want || !want && n != 0 {
					t.Errorf("%d %s images for %d badges, want %s", n, name, drawn, tt.want)
				}
			}
			symbol := stats.Achievement{ID: stats.IDTenInARow}.Symbol()
			if got := strings.Contains(out.String(), symbol); got != (tt.want == symbols) {
				t.Errorf("symbols = %v, want %s", got, tt.want)
			}
			if asked := c.asked != ""; asked != tt.asks {
				t.Errorf("asked = %v, want %v", asked, tt.asks)
			}
			if c.entered != c.left || c.asked != "" && !c.isClosed {
				t.Errorf("the terminal is not as it was: %+v", c)
			}
		})
	}
}

func TestImagesInterrupted(t *testing.T) {
	fx := newFixture(t)
	fx.app.getenv = func(name string) string {
		return map[string]string{envTerm: "xterm", ident.EnvConfigDir: fx.configDir}[name]
	}
	fx.app.toTerminal = func() bool { return true }
	fx.app.openConsole = func() (console, error) { return &fakeConsole{replies: []string{"\x03" + replyKitty}}, nil }
	out, err := fx.run(cmdAchievements)
	if !errors.Is(err, context.Canceled) || strings.Contains(out, "Achievements") {
		t.Errorf("not interrupted: %v\n%s", err, out)
	}
}

func TestImagesUsage(t *testing.T) {
	for _, args := range [][]string{{"--images", "maybe"}, {"--images="}, {"--images", "maybe", "--icons", "x"}} {
		_, err := newFixture(t).run(append([]string{cmdAchievements}, args...)...)
		if !errors.Is(err, errUsage) || !strings.Contains(err.Error(), "auto, always or never") {
			t.Errorf("%v: %v", args, err)
		}
	}
}

// A command that fails for its flags or data does not ask the terminal.
func TestImagesNotAsked(t *testing.T) {
	for _, tt := range []struct {
		name, configDir string
		args            []string
	}{
		{"days", "unused", []string{"--days", "-1"}},
		{"no config directory", "", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fx := newFixture(t)
			fx.app.getenv = func(name string) string {
				return map[string]string{envTerm: "xterm", ident.EnvConfigDir: tt.configDir}[name]
			}
			fx.app.toTerminal = func() bool { return true }
			fx.app.openConsole = func() (console, error) {
				t.Error("the terminal was opened")
				return &fakeConsole{}, nil
			}
			if _, err := fx.run(append([]string{cmdAchievements}, tt.args...)...); err == nil {
				t.Error("no error")
			}
		})
	}
}

// The images hold the badges, in pieces that a terminal accepts.
func TestImageSequences(t *testing.T) {
	a := stats.Achievement{ID: stats.IDTenInARow, Name: "Ten", Progress: 1}
	for _, tt := range []struct {
		name         string
		images       *badgeImages
		w, h, pieces int
	}{
		{"kitty", newBadgeImages(false, 9, 20), 36, 40, 1},
		{"kitty in pieces", newBadgeImages(false, 60, 5000), 240, 200, 2},
		{"unknown size", newBadgeImages(false, 0, 0), 40, 40, 1},
		{"iTerm2", newBadgeImages(true, 9, 20), 72, 80, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			raw, err := stats.BadgePNG(a, tt.images.width, tt.images.height)
			if err != nil {
				t.Fatal(err)
			}
			sequence := tt.images.encode(raw)
			data := ""
			if _, after, ok := strings.Cut(sequence, "\x1b]1337;"); ok {
				_, data, _ = strings.Cut(strings.TrimSuffix(after, "\a"), ":")
			} else {
				pieces := strings.Split(strings.TrimSuffix(sequence, stringEnd), stringEnd)
				if len(pieces) < tt.pieces {
					t.Errorf("%d pieces, want %d", len(pieces), tt.pieces)
				}
				for i, piece := range pieces {
					keys, part, _ := strings.Cut(piece, ";")
					data += part
					last := i == len(pieces)-1
					if len(part) > kittyChunk || !last && len(part)%4 != 0 || strings.HasSuffix(keys, "m=0") != last {
						t.Errorf("piece %d has the keys %q and %d bytes", i, keys, len(part))
					}
				}
			}
			decoded, err := base64.StdEncoding.DecodeString(data)
			if err != nil || !bytes.Equal(decoded, raw) {
				t.Fatalf("the image is not the badge: %v", err)
			}
			size, err := png.DecodeConfig(bytes.NewReader(decoded))
			if err != nil || size.Width != tt.w || size.Height != tt.h {
				t.Errorf("%d by %d pixels, want %d by %d (%v)", size.Width, size.Height, tt.w, tt.h, err)
			}
		})
	}
}

// The text is the same with images, in two lines beside each of them.
func TestAchievementImage(t *testing.T) {
	a := stats.Achievement{
		ID: stats.IDTenInARow, Name: "Ten", Now: "12 in a row", Progress: 0.5,
		Tiers: []string{stats.TierBronze, stats.TierSilver}, Tier: stats.TierBronze, EarnedAt: testNow,
	}
	v := &view{width: pipedWidth, dark: true, badges: newBadgeImages(false, 0, 0), now: testNow, loc: time.UTC}
	v.achievement(a)
	lines := strings.Split(ansi.Strip(v.String()), "\n")
	if len(lines) != badgeRows+1 {
		t.Fatalf("lines = %q", lines)
	}
	for i, want := range []string{"✓      Ten ", "       next: silver, earned 1 Mar"} {
		if !strings.HasPrefix(lines[i], want) {
			t.Errorf("line %d = %q, want %q first", i, lines[i], want)
		}
	}
	if !strings.HasSuffix(lines[0], "12 in a row") {
		t.Errorf("no progress in %q", lines[0])
	}
	s := v.images[0].sequence
	if !strings.HasPrefix(s, "\x1b7\x1b[2A\x1b[2C\x1b_G") || !strings.HasSuffix(s, "\x1b\\\x1b8") {
		t.Errorf("the cursor does not go up to the badge and back: %q ... %q", s[:20], s[len(s)-6:])
	}

	v = &view{width: pipedWidth, badges: &badgeImages{}, now: testNow, loc: time.UTC}
	v.achievement(a)
	if len(v.images) != 0 || !strings.Contains(v.String(), a.Symbol()) {
		t.Errorf("no symbol for a badge that cannot be drawn: %q", v.String())
	}
}
