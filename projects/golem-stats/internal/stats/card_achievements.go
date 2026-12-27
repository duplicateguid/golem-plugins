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

// notInCI are the achievements that the runs of CI can never earn, so the card
// leaves them out and does not show them at nothing forever. A CI run is saved
// under one command, which is not build, test or deploy, and names neither the
// gol that ran nor the images that were built.
var notInCI = []string{IDFullHouse, IDUpToDate, IDFullyCovered}

// cardAchievements are those of the run history, and those of the scans when
// there are any, without those that are notInCI. The card shows no dates.
func cardAchievements(runs []Run, scans []Scan, loc *time.Location) []Achievement {
	all := Achievements(runs, loc)
	if len(scans) > 0 {
		all = rateAchievements(runs, scans, loc, false)
	}
	return slices.DeleteFunc(all, func(a Achievement) bool { return slices.Contains(notInCI, a.ID) })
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
