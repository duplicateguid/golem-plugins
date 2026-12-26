package stats

import (
	"fmt"
	"slices"
	"time"
)

const (
	// gridColumns badges stand in a row of the short card.
	gridColumns = 6
	gridCell    = float64(cardWidth-2*cardPad) / gridColumns
	gridBadge   = 44
	gridChars   = 16

	listColumns = 2
	listBadge   = 40
	listRowH    = 58
	listTextX   = listBadge + 10
	goalWidth   = 56
	aboutChars  = 40
	nowChars    = 30
)

// cardAchievements are those of the run history, and those of the scans when
// there are any.
func cardAchievements(runs []Run, scans []Scan, loc *time.Location) []Achievement {
	if len(scans) == 0 {
		return Achievements(runs, loc)
	}
	return CollectAchievements(runs, scans, loc, false)
}

func (c *card) achievementHeading(all []Achievement) {
	earned := 0
	for _, a := range all {
		if a.Earned() {
			earned++
		}
	}
	c.heading("Achievements", fmt.Sprintf("%d of %d earned, all time", earned, len(all)))
}

// standing is the tier reached, or how far the way there is.
func standing(a Achievement) string {
	switch {
	case a.Tier != "":
		return a.Tier
	case a.Earned():
		return "earned"
	default:
		return fmt.Sprintf("%d%%", int(a.Progress*100))
	}
}

// achievementGrid draws every achievement as its badge, with its name and where
// it stands below.
func (c *card) achievementGrid(all []Achievement) {
	c.achievementHeading(all)
	c.y += 14
	for row := range slices.Chunk(all, gridColumns) {
		top := c.y
		for i, a := range row {
			mid := cardPad + (float64(i)+0.5)*gridCell
			c.p("%s", BadgeAt(a, mid-gridBadge/2, top, gridBadge))
			c.y = top + gridBadge + 14
			c.mid("s text", mid, shorten(a.Name, gridChars))
			c.y += 14
			c.mid("s muted", mid, standing(a))
		}
		c.y += 12
	}
	c.y -= 12
}

// next says what an achievement is for, or which tier comes next.
func next(a Achievement) string {
	switch i := slices.Index(a.Tiers, a.Tier) + 1; {
	case a.Tier == "":
		return a.About
	case i < len(a.Tiers):
		return "next: " + a.Tiers[i]
	default:
		return "every tier earned"
	}
}

// achievementList draws every achievement as gol stats tells it, beside its
// badge: the tier, what is next, how far that is and where things are now.
func (c *card) achievementList(all []Achievement) {
	c.achievementHeading(all)
	c.y += 14
	for row := range slices.Chunk(all, listColumns) {
		top := c.y
		for i, a := range row {
			c.achievementEntry(a, cardPad+float64(i*(columnW+columnGap)), top)
		}
		c.y = top + listRowH
	}
	c.y -= listRowH - listBadge
}

func (c *card) achievementEntry(a Achievement, x, top float64) {
	c.p("%s", BadgeAt(a, x, top+3, listBadge))
	c.y = top + 12
	c.text("b text", x+listTextX, a.Name)
	c.right("s sub", x+columnW, a.Tier)
	c.y += 16
	c.text("s sub", x+listTextX, shorten(next(a), aboutChars))
	c.y += 16
	c.bar(classTrack, x+listTextX, c.y-7, goalWidth, 5)
	if a.Progress > 0 {
		c.bar(classWarn, x+listTextX, c.y-7, max(5, goalWidth*a.Progress), 5)
	}
	c.text("s muted", x+listTextX+goalWidth+charWidth, shorten(a.Now, nowChars))
}
