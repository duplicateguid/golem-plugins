package stats

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"udit.ca/golem-stats/internal/palette"
)

// sheetEnv names the file that TestBadgeSheet writes for people to look at.
const sheetEnv = "BADGE_SHEET"

// everyAchievement includes those that need the findings of a scan.
func everyAchievement(t *testing.T) []Achievement {
	t.Helper()
	all := CollectAchievements(nil, fixedFindings(1), time.UTC, true)
	if len(all) != 23 {
		t.Fatalf("%d achievements, want 23", len(all))
	}
	return all
}

func TestEveryAchievementHasItsOwnGlyph(t *testing.T) {
	notes, err := os.ReadFile("../../ATTRIBUTIONS.md")
	if err != nil {
		t.Fatal(err)
	}
	all := everyAchievement(t)
	icons, symbols := map[string]string{}, map[string]string{}
	for _, a := range all {
		g, ok := glyphs[a.ID]
		if !ok || g.shapes == "" || g.icon == "" || g.symbol == "" {
			t.Errorf("%s has no complete glyph: %+v", a.ID, g)
			continue
		}
		if other, taken := icons[g.icon]; taken {
			t.Errorf("%s and %s share the icon %s", a.ID, other, g.icon)
		}
		if other, taken := symbols[g.symbol]; taken {
			t.Errorf("%s and %s share the symbol %s", a.ID, other, g.symbol)
		}
		icons[g.icon], symbols[g.symbol] = a.ID, a.ID
		if a.Symbol() != g.symbol || len([]rune(g.symbol)) != 1 || ansi.StringWidth(g.symbol) != 1 {
			t.Errorf("%s: symbol %q is not one column wide", a.ID, a.Symbol())
		}
		if !strings.Contains(string(notes), "`"+g.icon+"`") {
			t.Errorf("ATTRIBUTIONS.md does not name %s", g.icon)
		}
	}
	if len(glyphs) != len(all) {
		t.Errorf("%d glyphs for %d achievements", len(glyphs), len(all))
	}
}

func TestUnknownAchievementStillHasABadge(t *testing.T) {
	a := Achievement{ID: "new", Name: `<"&`}
	if a.Symbol() != unknownSymbol {
		t.Errorf("symbol %q", a.Symbol())
	}
	checkSVG(t, Badge(a))
}

// badgeAttrs are the attributes a badge may have, by element. None of them can
// run anything or refer to anything.
var badgeAttrs = map[string][]string{
	"svg":    {"xmlns", "width", "height", "viewBox", "role", "aria-label"},
	"g":      {"transform", "fill", "stroke", "stroke-width", "stroke-linecap", "stroke-linejoin"},
	"path":   {"d", "fill", "stroke", "stroke-width", "stroke-linejoin"},
	"rect":   {"x", "y", "width", "height", "rx", "ry"},
	"circle": {"cx", "cy", "r", "fill"},
	"line":   {"x1", "x2", "y1", "y2"},
}

func checkSVG(t *testing.T, svg string) {
	t.Helper()
	d := xml.NewDecoder(strings.NewReader(svg))
	for first := true; ; {
		token, err := d.Token()
		if errors.Is(err, io.EOF) {
			return
		}
		if err != nil {
			t.Fatalf("not well-formed: %v\n%s", err, svg)
		}
		switch e := token.(type) {
		case xml.StartElement:
			if first && e.Name.Local != "svg" {
				t.Errorf("starts with %s", e.Name.Local)
			}
			first = false
			checkElement(t, e)
		case xml.ProcInst, xml.Directive, xml.Comment:
			t.Errorf("unexpected %T in %s", e, svg)
		}
	}
}

func checkElement(t *testing.T, e xml.StartElement) {
	t.Helper()
	allowed, ok := badgeAttrs[e.Name.Local]
	if !ok {
		t.Errorf("element %s is not allowed", e.Name.Local)
	}
	for _, attr := range e.Attr {
		if !slices.Contains(allowed, attr.Name.Local) {
			t.Errorf("attribute %s of %s is not allowed", attr.Name.Local, e.Name.Local)
		}
		if attr.Name.Local != "xmlns" && (strings.Contains(attr.Value, "url(") || strings.Contains(attr.Value, "://")) {
			t.Errorf("%s of %s refers to something: %s", attr.Name.Local, e.Name.Local, attr.Value)
		}
	}
}

func TestBadgesAreSelfContained(t *testing.T) {
	for _, a := range everyAchievement(t) {
		seen := map[string]bool{}
		for _, state := range a.States() {
			svg := Badge(state)
			checkSVG(t, svg)
			if !strings.Contains(svg, `width="64" height="64" viewBox="0 0 64 64"`) {
				t.Errorf("%s is not 64 by 64: %s", a.ID, svg)
			}
			if seen[svg] {
				t.Errorf("%s looks the same in two states", a.ID)
			}
			seen[svg] = true
		}
	}
}

func TestBadgeShowsItsState(t *testing.T) {
	tiers := []string{TierBronze, TierSilver, TierGold}
	pip := regexp.MustCompile(`cy="51"`)
	for _, tc := range []struct {
		name  string
		a     Achievement
		tier  string
		label string
		metal metal
		pips  int
		role  palette.Role
	}{
		{"not earned", Achievement{Progress: 0.9}, "", "A, not earned", unearned, 0, palette.Muted},
		{"earned", Achievement{Progress: 1}, TierGold, "A, earned", metals[TierGold], 0, palette.Gold},
		{"no tier yet", Achievement{Tiers: tiers}, "", "A, not earned", unearned, 0, palette.Muted},
		{"bronze", Achievement{Tiers: tiers, Tier: TierBronze}, TierBronze, "A, bronze", metals[TierBronze], 1, palette.Bronze},
		{"silver", Achievement{Tiers: tiers, Tier: TierSilver}, TierSilver, "A, silver", metals[TierSilver], 2, palette.Silver},
		{"gold", Achievement{Tiers: tiers, Tier: TierGold, Progress: 1}, TierGold, "A, gold", metals[TierGold], 3, palette.Gold},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.a.ID, tc.a.Name = IDTenInARow, "A"
			svg := Badge(tc.a)
			if tc.a.BadgeTier() != tc.tier || TierRole(tc.tier) != tc.role {
				t.Errorf("tier %q in %v", tc.a.BadgeTier(), TierRole(tc.tier))
			}
			if !strings.Contains(svg, `aria-label="`+tc.label+`"`) {
				t.Errorf("no label %q in %s", tc.label, svg)
			}
			if !strings.Contains(svg, fmt.Sprintf(`fill="%s" stroke="%s"`, tc.metal.fill, tc.metal.edge)) {
				t.Errorf("no frame of %+v in %s", tc.metal, svg)
			}
			if got := len(pip.FindAllString(svg, -1)); got != tc.pips {
				t.Errorf("%d pips, want %d", got, tc.pips)
			}
		})
	}
}

func TestStates(t *testing.T) {
	for _, tc := range []struct {
		name  string
		tiers []string
		want  []string
	}{
		{"without tiers", nil, []string{"", TierGold}},
		{"two tiers", []string{TierBronze, TierSilver}, []string{"", TierBronze, TierSilver}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := Achievement{ID: IDQuickFix, Tiers: tc.tiers, Progress: 0.4, Now: "x"}
			var got []string
			for i, s := range a.States() {
				got = append(got, s.BadgeTier())
				if s.ID != a.ID || s.Now != "" || s.Earned() != (i > 0) {
					t.Errorf("state %d: %+v", i, s)
				}
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
			if a.Now != "x" || a.Progress != 0.4 {
				t.Errorf("the achievement changed: %+v", a)
			}
		})
	}
}

// badgeSheet draws every badge in every state on a light and on a dark page.
func badgeSheet(all []Achievement) string {
	const (
		row, col, size, nameW, top = 76, 76, 64.0, 170, 64
		half                       = nameW + 4*col + 48
	)
	height := top + len(all)*row + 16
	var c card
	c.p(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" font-family="sans-serif" font-size="14">`,
		2*half, height, 2*half, height)
	for side, page := range []struct{ bg, text string }{{palette.Surface.Light, palette.Text.Light}, {palette.Surface.Dark, palette.Text.Dark}} {
		x0 := side * half
		c.p(`<rect x="%d" width="%d" height="%d" fill="%s"/>`, x0, half, height, page.bg)
		// The count says why the sheet has more than a card or gol stats: it
		// holds every achievement there is.
		c.p(`<text x="%d" y="36" font-size="11" fill="%s">all %d achievements</text>`, x0+16, page.text, len(all))
		for i, title := range []string{"not earned", "first / earned", "second", "third"} {
			c.p(`<text x="%d" y="36" font-size="11" fill="%s">%s</text>`, x0+nameW+i*col, page.text, title)
		}
		for i, a := range all {
			y := top + i*row
			c.p(`<text x="%d" y="%d" fill="%s">%s  %s</text>`, x0+16, y+36, page.text, a.Symbol(), escape(a.Name))
			for j, state := range a.States() {
				c.p("%s", BadgeAt(state, float64(x0+nameW+j*col), float64(y), size))
			}
		}
	}
	return c.String() + "</svg>\n"
}

func TestBadgeSheet(t *testing.T) {
	path := os.Getenv(sheetEnv)
	if path == "" {
		path = filepath.Join(t.TempDir(), "badges.svg")
	}
	sheet := badgeSheet(everyAchievement(t))
	if err := xml.Unmarshal([]byte(sheet), new(struct{})); err != nil {
		t.Fatalf("not well-formed: %v", err)
	}
	if regexp.MustCompile(`\s(id|class|style)=`).MatchString(sheet) {
		t.Error("an embedded badge can clash with the picture around it")
	}
	if err := os.WriteFile(path, []byte(sheet), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCatalogue(t *testing.T) {
	ids := func(all []Achievement) []string {
		out := make([]string, len(all))
		for i, a := range all {
			out[i] = a.ID
			if a.Earned() || a.Tier != "" {
				t.Errorf("%s has reached something: %+v", a.ID, a)
			}
		}
		return out
	}
	got := ids(Catalogue())
	want := everyAchievement(t)
	if len(got) != len(want) {
		t.Fatalf("%d achievements, want %d", len(got), len(want))
	}
	for i, a := range want {
		if got[i] != a.ID {
			t.Errorf("achievement %d is %s, want %s", i, got[i], a.ID)
		}
	}
}
