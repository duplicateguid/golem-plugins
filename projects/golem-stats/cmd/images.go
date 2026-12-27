package cmd

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"udit.ca/golem-stats/internal/palette"
	"udit.ca/golem-stats/internal/stats"
)

// The values of --images.
const (
	imagesAuto   = "auto"
	imagesAlways = "always"
	imagesNever  = "never"
)

// checkImages rejects a value that --images does not have.
func checkImages(value string) error {
	if slices.Contains([]string{imagesAuto, imagesAlways, imagesNever}, value) {
		return nil
	}
	return exitError{fmt.Errorf("--images must be auto, always or never, not %q", value), errUsage}
}

const (
	envTerm        = "TERM"
	envTermProgram = "TERM_PROGRAM"
	// envLCTerminal is set by iTerm2, and reaches the other side of SSH.
	envLCTerminal = "LC_TERMINAL"
)

const (
	// badgeColumns and badgeRows are the size of a badge in the terminal, about
	// a square, since a cell is about twice as high as wide.
	badgeColumns = 4
	badgeRows    = 2
	// badgeIndent is where a badge starts, after the mark of an earned one.
	badgeIndent = 2
	// cellWidth and cellHeight are the pixels of a cell where the terminal does
	// not tell.
	cellWidth  = 10
	cellHeight = 20
	// maxCell limits what a terminal may say, so that no picture gets huge.
	maxCell = 100
	// itermDensity makes up for iTerm2 giving the size of a cell in points,
	// which are two pixels wide and high on most Macs.
	itermDensity = 2
)

const (
	escape    = "\x1b"
	stringEnd = escape + `\`
	// kittyQuery asks whether an image of one pixel could be drawn, without
	// drawing it, and then for the device attributes. A terminal without the
	// kitty protocol answers only the second, so nothing has to be waited out.
	// What follows wipes what a terminal may have printed of the question.
	kittyQuery = escape + "7" + escape + "_Gi=31,s=1,v=1,a=q,t=d,f=24;AAAA" + stringEnd + escape + "[c" +
		escape + "8" + escape + "[K"
	// kittyChunk is the most data that one kitty sequence may carry.
	kittyChunk = 4096
	// queryTimeout is how long a terminal has to answer. Only one that never
	// answers takes this long.
	queryTimeout = 2 * time.Second
)

var (
	kittyReply      = regexp.MustCompile(`\x1b_Gi=31;OK\x1b\\`)
	attributesReply = regexp.MustCompile(`\x1b\[\?[0-9;]*c`)
)

// console is the terminal that a question is put to.
type console interface {
	io.Writer
	// enter makes what the terminal sends readable at once and unseen, the keys
	// that send a signal included.
	enter() error
	// leave undoes enter. With discard it drops what was not read.
	leave(discard bool) error
	// read waits a moment for input. No input is not an error.
	read(p []byte) (int, error)
	// resend sends the signals of the keys in input, which enter held back. It
	// reports whether the command was interrupted.
	resend(input []byte) bool
	// cellSize is the size of a character in pixels, or zero.
	cellSize() (width, height int)
	Close() error
}

// answer is what a terminal said about itself.
type answer struct {
	// replied tells that it answered at all.
	replied bool
	// kitty tells that it draws images sent with the kitty protocol.
	kitty bool
}

// ask finds out whether the terminal draws images. It returns once the last
// reply was read, so that none is left for the shell, also after Ctrl+C.
func ask(c console, now func() time.Time) (a answer, err error) {
	if err := c.enter(); err != nil {
		return answer{}, err
	}
	var input []byte
	input, a, err = converse(c, now)
	err = errors.Join(err, c.leave(!a.replied))
	if c.resend(input) {
		return answer{}, context.Canceled
	}
	return a, err
}

// converse sends the question and reads until the reply to its last part.
func converse(c console, now func() time.Time) (input []byte, a answer, err error) {
	if _, err := io.WriteString(c, kittyQuery); err != nil {
		return nil, answer{}, err
	}
	buf := make([]byte, 256)
	for end := now().Add(queryTimeout); now().Before(end); {
		n, err := c.read(buf)
		if err != nil {
			return input, answer{}, err
		}
		input = append(input, buf[:n]...)
		if attributesReply.Match(input) {
			return input, answer{replied: true, kitty: kittyReply.Match(input)}, nil
		}
	}
	return input, answer{}, nil
}

// refusesImages reports whether the environment names something that draws no
// images, or that comes between the command and a terminal that does.
func refusesImages(getenv func(string) string) bool {
	term := getenv(envTerm)
	if slices.Contains([]string{"", "dumb", "linux"}, term) ||
		strings.HasPrefix(term, "tmux") || strings.HasPrefix(term, "screen") {
		return true
	}
	if slices.Contains([]string{"vscode", "zed", "Apple_Terminal"}, getenv(envTermProgram)) {
		return true
	}
	return slices.ContainsFunc([]string{
		"CI", "TMUX", "STY", "ZELLIJ",
		"TERMINAL_EMULATOR", // JetBrains
		"ZED_TERM", "NVIM", "VIM_TERMINAL", "INSIDE_EMACS",
	}, func(name string) bool { return getenv(name) != "" })
}

// drawsITerm reports whether the terminal is known by name to draw images sent
// with the protocol of iTerm2, which has no question for it.
func drawsITerm(getenv func(string) string) bool {
	switch getenv(envTermProgram) {
	case "iTerm.app", "WezTerm":
		return true
	case "":
		return getenv(envLCTerminal) == "iTerm2"
	default:
		return false
	}
}

// badgeImages draws badges as images.
type badgeImages struct {
	// encode wraps a PNG in the escape sequence that draws it.
	encode func(png []byte) string
	// width and height are the size of a badge in pixels.
	width, height int
}

func newBadgeImages(iterm bool, cellW, cellH int) *badgeImages {
	if cellW <= 0 || cellH <= 0 {
		cellW, cellH = cellWidth, cellHeight
	}
	b := &badgeImages{
		encode: kittyImage,
		width:  badgeColumns * min(cellW, maxCell),
		height: badgeRows * min(cellH, maxCell),
	}
	if iterm {
		b.encode = itermImage
		b.width *= itermDensity
		b.height *= itermDensity
	}
	return b
}

// badgeImages is how --images has the badges drawn, or nil for symbols. The only
// error is that the command was interrupted.
func (a *app) badgeImages(mode string) (*badgeImages, error) {
	switch {
	case mode == imagesNever:
		return nil, nil
	case mode == imagesAuto && (!a.toTerminal() || refusesImages(a.getenv)):
		return nil, nil
	}
	c, err := a.openConsole()
	if err != nil {
		if mode == imagesAlways {
			return newBadgeImages(drawsITerm(a.getenv), 0, 0), nil
		}
		return nil, nil
	}
	defer func() { _ = c.Close() }()
	iterm := drawsITerm(a.getenv)
	if mode == imagesAuto {
		said, err := ask(c, time.Now)
		switch {
		case errors.Is(err, context.Canceled):
			return nil, err
		case err != nil || !said.kitty && (!said.replied || !iterm):
			return nil, nil
		}
		iterm = !said.kitty
	}
	w, h := c.cellSize()
	return newBadgeImages(iterm, w, h), nil
}

// kittyImage draws a PNG with the protocol of kitty. It asks for no reply and
// leaves the cursor where it is.
func kittyImage(png []byte) string {
	data := base64.StdEncoding.EncodeToString(png)
	keys := fmt.Sprintf("a=T,f=100,q=2,C=1,c=%d,r=%d,", badgeColumns, badgeRows)
	var b strings.Builder
	for more := 1; more == 1; keys = "q=2," {
		chunk := data[:min(kittyChunk, len(data))]
		data = data[len(chunk):]
		if data == "" {
			more = 0
		}
		_, _ = fmt.Fprintf(&b, "%s_G%sm=%d;%s%s", escape, keys, more, chunk, stringEnd)
	}
	return b.String()
}

// itermImage draws a PNG with the protocol of iTerm2.
func itermImage(png []byte) string {
	return fmt.Sprintf("%s]1337;File=inline=1;size=%d;width=%d;height=%d;preserveAspectRatio=1:%s\a",
		escape, len(png), badgeColumns, badgeRows, base64.StdEncoding.EncodeToString(png))
}

// placedImage is an escape sequence that belongs at an offset in a report.
type placedImage struct {
	at       int
	sequence string
}

// achievementImage draws an achievement beside its badge, which takes two lines.
// The text comes first and the badge is then drawn from where it ends, because
// an image at the bottom of a terminal would scroll it. It reports whether it
// could.
func (v *view) achievementImage(a stats.Achievement) bool {
	png, err := stats.BadgePNG(a, v.badges.width, v.badges.height)
	if err != nil {
		return false
	}
	room := strings.Repeat(" ", badgeColumns+1)
	v.line(v.paint(palette.Success, padRight(achievementMark(a), badgeIndent)) + room +
		v.achievementTitle(a) + v.achievementProgress(a))
	v.line(strings.Repeat(" ", badgeIndent) + room + v.paint(palette.Muted, v.nextTier(a)))
	v.images = append(v.images, placedImage{v.Len(), fmt.Sprintf("%s7%s[%dA%s[%dC%s%s8",
		escape, escape, badgeRows, escape, badgeIndent, v.badges.encode(png), escape)})
	return true
}

// print writes the report without the blank line that sets a section off in gol
// stats. Images skip lipgloss, which drops every escape sequence when the output
// is not a terminal.
func (v *view) print(out io.Writer) {
	text, from := v.String(), 0
	from = len(text) - len(strings.TrimLeft(text, "\n"))
	for _, image := range v.images {
		_, _ = lipgloss.Fprint(out, text[from:image.at])
		_, _ = io.WriteString(out, image.sequence)
		from = image.at
	}
	_, _ = lipgloss.Fprint(out, text[from:])
}
