package stats

import (
	"fmt"
	"strings"
)

const (
	// labelColumn is the room for the names of the stats in a section.
	labelColumn = 18 * charWidth
	// valueChars is how many characters of a value fit on a line beside them.
	valueChars = 66
	rowHeight  = 18
	// rowIndent is where the rows of a list begin, and rowNameChars how much of
	// a name they show.
	rowIndent    = cardPad + 2*charWidth
	rowNameChars = 36
	rowValueX    = rowIndent + 260

	sparkHeight = 14
	sparkGap    = 1
)

// piece is a part of a line in one colour. class holds its CSS class.
type piece struct{ class, text string }

// spans writes pieces at x on the current line, one space between them. class
// holds CSS classes of the whole line.
func (c *card) spans(class string, x float64, pieces []piece) {
	parts := make([]string, len(pieces))
	for i, p := range pieces {
		parts[i] = fmt.Sprintf(`<tspan class="%s">%s</tspan>`, p.class, escape(p.text))
	}
	c.p(`<text class="%s" x="%.1f" y="%.1f">%s</text>`, class, x, c.y, strings.Join(parts, " "))
}

func (c *card) mid(class string, x float64, s string) {
	c.p(`<text class="%s" x="%.1f" y="%.1f" text-anchor="middle">%s</text>`, class, x, c.y, escape(s))
}

// wrap breaks pieces between words into lines of at most width characters. A
// longer word is cut.
func wrap(pieces []piece, width int) [][]piece {
	var lines [][]piece
	var line []piece
	used := 0
	for _, p := range pieces {
		for _, word := range strings.Fields(p.text) {
			word = shorten(word, width)
			n := len([]rune(word))
			if used > 0 && used+1+n > width {
				lines, line, used = append(lines, line), nil, 0
			}
			if used > 0 {
				used++
			}
			used += n
			line = addWord(line, p.class, word)
		}
	}
	if len(line) > 0 {
		lines = append(lines, line)
	}
	return lines
}

// addWord adds a word to a line, to its last piece when the colour is the same.
func addWord(line []piece, class, word string) []piece {
	if n := len(line); n > 0 && line[n-1].class == class {
		line[n-1].text += " " + word
		return line
	}
	return append(line, piece{class, word})
}

// heading starts a section.
func (c *card) heading(title, note string) {
	c.y += 36
	c.text("b text", cardPad, title)
	if note != "" {
		c.text("s muted", cardPad+float64(len(title)+2)*charWidth, note)
	}
}

// field draws one stat of a section: its name and what it is, on as many lines
// as that takes.
func (c *card) field(label string, value ...piece) {
	c.y += 21
	c.text(classSub, cardPad, label)
	for i, line := range wrap(value, valueChars) {
		if i > 0 {
			c.y += rowHeight
		}
		c.spans("", cardPad+labelColumn, line)
	}
}

// listRow is one thing of a list: its name and what there is of it.
type listRow struct {
	name  string
	value []piece
}

// list draws a stat with a row for each thing, or says that there is none.
func (c *card) list(label, none string, rows []listRow) {
	if len(rows) == 0 {
		c.field(label, piece{classMuted, none})
		return
	}
	c.field(label)
	for _, r := range rows[:min(fullList, len(rows))] {
		c.y += rowHeight
		c.text("s sub", rowIndent, shorten(r.name, rowNameChars))
		c.spans("s", rowValueX, r.value)
	}
	if n := len(rows) - fullList; n > 0 {
		c.y += rowHeight
		c.text("s muted", rowIndent, fmt.Sprintf("and %d more", n))
	}
}

// spark draws a small column for each value beside the name of a stat, none for
// 0, and says after them what they are.
func (c *card) spark(label string, values []int, step float64, note string) {
	c.y += 21
	c.text(classSub, cardPad, label)
	highest := 1
	for _, n := range values {
		highest = max(highest, n)
	}
	const left = cardPad + labelColumn
	for i, n := range values {
		if n == 0 {
			continue
		}
		h := max(2, float64(n)/float64(highest)*sparkHeight)
		c.bar(classMain, left+float64(i)*step, c.y+2-h, step-sparkGap, h)
	}
	c.text("s muted", left+float64(len(values))*step+charWidth, note)
}
