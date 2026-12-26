package stats

import (
	"fmt"
	"strings"

	"udit.ca/golem-stats/internal/palette"
)

const (
	// badgeBox is the side of the square that a badge is drawn in.
	badgeBox = 64
	// glyphBox is the side of the square that the shapes of a glyph are drawn in.
	glyphBox  = 24
	glyphSize = 30
	// pipRoom is how far the glyph moves up for the pips of an achievement with
	// tiers.
	pipRoom = 3

	// badgeFrame is a hexagon that stands on a corner, like a cut stone.
	badgeFrame = "M32 3L57 17.5L57 46.5L32 61L7 46.5L7 17.5Z"

	// frameLine and glyphLine are the widths of the lines, each in the units of
	// what it draws.
	frameLine = 3
	glyphLine = 2
	// glyphScale is how much larger a glyph is drawn than its own square.
	glyphScale = float64(glyphSize) / glyphBox

	pipTop    = 51
	pipRadius = 1.9
	pipGap    = 6.0

	// unknownSymbol is the symbol of an achievement without a glyph.
	unknownSymbol = "★"
)

// metal holds the colours of a badge. They have to read on a light and on a
// dark page, because a badge cannot tell on which it is.
type metal struct{ fill, edge, glyph string }

var (
	metals = map[string]metal{
		TierBronze: {fill: "#CF8250", edge: "#8A4B22", glyph: "#331704"},
		TierSilver: {fill: "#CBD1DE", edge: "#7A839A", glyph: "#262B3A"},
		TierGold:   {fill: "#FFC94D", edge: "#B07A08", glyph: "#453000"},
	}
	unearned = metal{fill: "none", edge: "#7F859B", glyph: "#7F859B"}
)

// BadgeTier is the tier whose colour an achievement is drawn in: the one it
// reached, gold when it was earned and has no tiers, and empty when it was not
// earned.
func (a Achievement) BadgeTier() string {
	if a.Tier == "" && a.Earned() {
		return TierGold
	}
	return a.Tier
}

// TierRole is the colour of a tier in the terminal, for what BadgeTier returns.
func TierRole(tier string) palette.Role {
	switch tier {
	case TierBronze:
		return palette.Bronze
	case TierSilver:
		return palette.Silver
	case TierGold:
		return palette.Gold
	default:
		return palette.Muted
	}
}

// States returns a as it is before it was earned and at each of its tiers,
// lowest first, or earned when it has no tiers. Each has a badge of its own.
// Now is empty, because it only tells about a as it is.
func (a Achievement) States() []Achievement {
	a.Now, a.Tier, a.Progress = "", "", 0
	out := []Achievement{a}
	a.Progress = 1
	if len(a.Tiers) == 0 {
		return append(out, a)
	}
	for _, tier := range a.Tiers {
		a.Tier = tier
		out = append(out, a)
	}
	return out
}

// Symbol stands for the badge of a in a terminal. It is one column wide.
func (a Achievement) Symbol() string {
	if g, ok := glyphs[a.ID]; ok {
		return g.symbol
	}
	return unknownSymbol
}

// Badge draws a as a complete SVG picture of 64 by 64 for the state a is in. It
// has fixed colours and refers to nothing outside itself.
func Badge(a Achievement) string {
	state := a.BadgeTier()
	switch {
	case state == "":
		state = "not earned"
	case a.Tier == "":
		state = "earned"
	}
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" role="img" aria-label="%s">`,
		badgeBox, badgeBox, badgeBox, badgeBox, escape(a.Name+", "+state)) +
		badgeShapes(a) + "</svg>\n"
}

// BadgeAt draws the badge of a as a group for use inside another SVG picture,
// size wide and high with its top left corner at x and y. It has no ids,
// classes or styles, so it can be there more than once.
func BadgeAt(a Achievement, x, y, size float64) string {
	return fmt.Sprintf(`<g transform="translate(%.2f %.2f) scale(%.4f)">`, x, y, size/badgeBox) + badgeShapes(a) + "</g>"
}

func badgeShapes(a Achievement) string {
	m, ok := metals[a.BadgeTier()]
	if !ok {
		m = unearned
	}
	left := (badgeBox - glyphSize) / 2
	top := left
	if len(a.Tiers) > 0 {
		top -= pipRoom
	}
	var b strings.Builder
	_, _ = fmt.Fprintf(&b, `<path d="%s" fill="%s" stroke="%s" stroke-width="%d" stroke-linejoin="round"/>`,
		badgeFrame, m.fill, m.edge, frameLine)
	_, _ = fmt.Fprintf(&b, `<g transform="translate(%d %d) scale(%.4g)" fill="none" stroke="%s" stroke-width="%d" stroke-linecap="round" stroke-linejoin="round">%s</g>`,
		left, top, glyphScale, m.glyph, glyphLine, glyphs[a.ID].shapes)
	b.WriteString(pips(a.tierRank(), m.glyph))
	return b.String()
}

// pips draws n dots below the glyph, one for each tier reached, so that tiers
// can be told apart without seeing their colours.
func pips(n int, fill string) string {
	var b strings.Builder
	for i := range n {
		x := badgeBox/2 + pipGap*(float64(i)-float64(n-1)/2)
		_, _ = fmt.Fprintf(&b, `<circle cx="%.1f" cy="%d" r="%.1f" fill="%s"/>`, x, pipTop, pipRadius, fill)
	}
	return b.String()
}
