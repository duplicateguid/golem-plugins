package stats

import (
	"encoding/xml"
	"fmt"
	"strings"
	"time"

	"udit.ca/golem-stats/internal/palette"
)

const (
	cardWidth = 720
	cardPad   = 24
	cardDays  = 30
	cardBars  = 40
	// cardList and fullList are how long the lists of jobs are.
	cardList = 3
	fullList = 5

	statWidth  = (cardWidth - 2*cardPad) / 4
	barsHeight = 56
	barGap     = 4.0
	columnGap  = 32
	columnW    = (cardWidth - 2*cardPad - columnGap) / 2
	// charWidth is about how wide a character of the 13 pixel font is.
	charWidth    = 7.9
	maxNameChars = 21
)

// Classes that are used in more than one place.
const (
	classMain   = "info"
	classPR     = "brand"
	classFailed = "bad"
	classText   = "text"
	classSub    = "sub"
	classMuted  = "muted"
	classOK     = "ok"
	classAccent = "accent"
	classWarn   = "warn"
	classTrack  = "track"
)

// cardRoles are the colours of the card. Each is a CSS class.
var cardRoles = []struct {
	class string
	role  palette.Role
}{
	{"bg", palette.Surface},
	{classPR, palette.Brand},
	{classAccent, palette.Accent},
	{classText, palette.Text},
	{classSub, palette.SubText},
	{classMuted, palette.Muted},
	{classOK, palette.Success},
	{classMain, palette.Info},
	{classWarn, palette.Update},
	{classFailed, palette.Danger},
	{classTrack, palette.Tint},
}

// card is an SVG picture that is written from top to bottom.
type card struct {
	strings.Builder
	y float64
}

func (c *card) p(format string, args ...any) { _, _ = fmt.Fprintf(c, format+"\n", args...) }

// text writes s at x on the current line. class holds CSS classes.
func (c *card) text(class string, x float64, s string) {
	c.p(`<text class="%s" x="%.1f" y="%.1f">%s</text>`, class, x, c.y, escape(s))
}

func (c *card) right(class string, x float64, s string) {
	c.p(`<text class="%s" x="%.1f" y="%.1f" text-anchor="end">%s</text>`, class, x, c.y, escape(s))
}

func (c *card) bar(class string, x, y, w, h float64) {
	c.p(`<rect class="%s" x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="1.5"/>`, class, x, y, w, h)
}

// Card draws the CI runs and security scans of a repository as an SVG picture
// for its README, in the look of gol stats. runs and scans are the whole saved
// history, ordered oldest first. The colours follow the light or dark mode of
// whoever looks at it.
//
// content is what stats.ci.card asks for. Both draw the totals, the latest runs
// and every achievement, and a security row when there are scans. CardFull
// also draws every security, reliability and time stat, lists more jobs and
// tells more of each achievement. Days and times of day are those of the
// location of now.
func Card(runs []Run, scans []Scan, content CICard, now time.Time) string {
	recent := Since(runs, now.AddDate(0, 0, -cardDays))
	s := Summarize(recent)
	repo := ""
	if len(runs) > 0 {
		repo = strings.TrimPrefix(runs[len(runs)-1].Repo, "github.com/")
	}
	values := cardStats(recent, s)
	full := content == CardFull
	var security SecuritySummary
	if len(scans) > 0 {
		security = SummarizeSecurity(scans, runs, now.AddDate(0, 0, -cardDays), now)
	}

	var body card
	body.logo()
	body.header(repo)
	body.stats(values)
	if len(scans) > 0 {
		body.securityRow(security)
	}
	body.builds(OfCommand(runs, ciCommand))
	if full {
		body.jobs(s, fullList)
		if len(scans) > 0 {
			body.securitySection(security)
		}
		body.reliabilitySection(runs, recent, now)
		body.achievementList(cardAchievements(runs, scans, now.Location()))
	} else {
		body.jobs(s, cardList)
		body.achievementGrid(cardAchievements(runs, scans, now.Location()))
	}
	height := int(body.y) + cardPad - 4

	var c card
	c.p(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" role="img" aria-label="%s">`,
		cardWidth, height, cardWidth, height,
		escape(fmt.Sprintf("Builds of %s in the last %d days: %s builds, %s passed, typically %s on main", repo, cardDays, values[0].value, values[1].value, values[2].value)))
	c.p(`<style>text{font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,"Liberation Mono",monospace;font-size:13px}`+
		`.v{font-size:22px;font-weight:700}.b{font-weight:700}.s{font-size:11.5px}%s@media(prefers-color-scheme:dark){%s}</style>`,
		cardColors(func(v palette.Role) string { return v.Light }), cardColors(func(v palette.Role) string { return v.Dark }))
	c.p(`<rect class="bg edge" x=".5" y=".5" width="%d" height="%d" rx="8"/>`, cardWidth-1, height-1)
	return c.String() + body.String() + "</svg>\n"
}

func (c *card) header(repo string) {
	c.y = 34
	c.text("b ok", cardPad, "❯")
	c.text("b text", cardPad+2*charWidth, "gol stats")
	c.y += 30
	c.text("b brand", cardPad, shorten(repo, 60))
	c.right("muted", cardWidth-cardPad, fmt.Sprintf("last %d days", cardDays))
}

type cardStat struct{ value, label, class string }

func cardStats(runs []Run, s Summary) []cardStat {
	rate, usual := "–", "–"
	if s.Passed+s.Failed > 0 {
		rate = fmt.Sprintf("%d%%", int(s.PassRate()*100))
	}
	// A pull request does not publish, so its runs are shorter.
	if t := typical(triggeredBy(runs, TriggerMain)); t > 0 {
		usual = FormatSeconds(t)
	}
	return []cardStat{
		{fmt.Sprint(s.Runs), "builds", "text"},
		{rate, "passed", "ok"},
		{usual, "typical on main", classMain},
		{FormatSeconds(s.Seconds), "spent building", "accent"},
	}
}

func triggeredBy(runs []Run, trigger string) []Run {
	var out []Run
	for _, r := range runs {
		if r.Trigger == trigger {
			out = append(out, r)
		}
	}
	return out
}

func (c *card) stats(all []cardStat) {
	c.y += 38
	for i, s := range all {
		c.text("v "+s.class, float64(cardPad+i*statWidth), s.value)
	}
	c.y += 20
	for i, s := range all {
		c.text("s muted", float64(cardPad+i*statWidth), s.label)
	}
}

// builds draws the latest runs, as high as they were long. A failed run has a
// dot below it too, so that colour is not the only sign.
func (c *card) builds(runs []Run) {
	runs = runs[max(0, len(runs)-cardBars):]
	c.y += 36
	c.text("b text", cardPad, "Build time")
	c.text("muted", cardPad+11*charWidth, fmt.Sprintf("latest %d", len(runs)))
	c.y += 14 + barsHeight
	longest := 0.0
	for _, r := range runs {
		longest = max(longest, r.Seconds)
	}
	const step = float64(cardWidth-2*cardPad+barGap) / cardBars
	for i, r := range runs {
		h := 3.0
		if longest > 0 {
			h = max(h, r.Seconds/longest*barsHeight)
		}
		x := cardPad + float64(i)*step
		class := classMain
		if r.Trigger == TriggerPR {
			class = classPR
		}
		if r.Result == Failed {
			class = classFailed
			c.p(`<circle class="bad" cx="%.1f" cy="%.1f" r="2"/>`, x+(step-barGap)/2, c.y+7)
		}
		c.bar(class, x, c.y-h, step-barGap, h)
	}
	c.y += 28
	x := float64(cardPad)
	for _, l := range []struct{ class, label string }{{classMain, "main"}, {classPR, "pull request"}, {classFailed, "failed"}} {
		c.bar(l.class, x, c.y-8, 8, 8)
		c.text("s muted", x+14, l.label)
		x += 14 + float64(len(l.label)+3)*charWidth*0.9
	}
}

// jobs lists the n slowest jobs next to the n that fail most.
func (c *card) jobs(s Summary, n int) {
	names := make([]string, 0, len(s.Slowest)+len(s.FailsMost))
	for _, w := range append(append([]Work{}, s.Slowest...), s.FailsMost...) {
		names = append(names, w.Name)
	}
	short := jobNames(names)
	const right = cardPad + columnW + columnGap
	c.y += 34
	c.text("b text", cardPad, "Slowest")
	c.text("b text", right, "Fails most")
	top := c.y
	for _, w := range s.Slowest[:min(n, len(s.Slowest))] {
		c.row(cardPad, short[w.Name], w.Typical/s.Slowest[0].Typical, "accent", FormatSeconds(w.Typical))
	}
	bottom := c.y
	c.y = top
	for _, w := range s.FailsMost[:min(n, len(s.FailsMost))] {
		c.row(right, short[w.Name], float64(w.Failed)/float64(s.FailsMost[0].Failed), classFailed, fmt.Sprintf("%d×", w.Failed))
	}
	if len(s.FailsMost) == 0 {
		c.y += 22
		c.text("ok", right, "✓ nothing failed")
	}
	c.y = max(c.y, bottom)
}

func (c *card) row(x float64, name string, part float64, class, value string) {
	const barX, barW, barH = 172, 84, 5
	c.y += 22
	c.text("sub", x, shorten(name, maxNameChars))
	c.bar("track", x+barX, c.y-7, barW, barH)
	c.bar(class, x+barX, c.y-7, max(barH, barW*part), barH)
	c.right("muted", x+columnW, value)
}

// jobNames shortens the names of jobs in reusable workflows, such as
// "build_golem / build", to the half that tells them apart.
func jobNames(names []string) map[string]string {
	seen := map[string]bool{}
	callers, jobs := map[string]int{}, map[string]int{}
	for _, n := range names {
		if caller, j, ok := cutJob(n); ok && !seen[n] {
			callers[caller]++
			jobs[j]++
		}
		seen[n] = true
	}
	out := map[string]string{}
	for n := range seen {
		out[n] = n
		if caller, j, ok := cutJob(n); ok {
			switch {
			case callers[caller] == 1 && !seen[caller]:
				out[n] = caller
			case jobs[j] == 1 && !seen[j]:
				out[n] = j
			}
		}
	}
	return out
}

func cutJob(name string) (caller, job string, ok bool) {
	i := strings.LastIndex(name, " / ")
	if i < 0 {
		return "", name, false
	}
	return name[:i], name[i+3:], true
}

func cardColors(pick func(palette.Role) string) string {
	var b strings.Builder
	for _, c := range cardRoles {
		_, _ = fmt.Fprintf(&b, ".%s{fill:%s}", c.class, pick(c.role))
	}
	for _, p := range logoParts {
		_, _ = fmt.Fprintf(&b, ".%s{fill:%s}", p.class, pick(p.role))
	}
	_, _ = fmt.Fprintf(&b, ".edge{stroke:%s}", pick(palette.Tint))
	return b.String()
}

func escape(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// shorten cuts s to n characters, keeping its start.
func shorten(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
