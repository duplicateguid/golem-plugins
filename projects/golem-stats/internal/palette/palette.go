// Package palette holds the colours of Golem's own output, by what they mean.
// They are those of internal/palette in the golem repository.
package palette

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

// Role is what a colour means.
type Role struct{ Dark, Light string }

// The roles this plugin uses, for a dark and for a light terminal.
var (
	Brand   = Role{Dark: "#9D90FF", Light: "#5A46E0"}
	Accent  = Role{Dark: "#FF6AC1", Light: "#B5207A"}
	Info    = Role{Dark: "#4FC3F7", Light: "#056896"}
	Success = Role{Dark: "#5EEA8F", Light: "#0D7034"}
	Update  = Role{Dark: "#FFC857", Light: "#875400"}
	Danger  = Role{Dark: "#FF7089", Light: "#C21E3A"}
	Muted   = Role{Dark: "#9EA3B6", Light: "#5C6070"}
	Text    = Role{Dark: "#E4E6F0", Light: "#1B1C26"}
	SubText = Role{Dark: "#B8BCCC", Light: "#3F4352"}
	Surface = Role{Dark: "#1A1B26", Light: "#FFFFFF"}
	Tint    = Role{Dark: "#32304D", Light: "#EBE9FB"}
)

// The tiers of the achievements, which golem itself does not have.
var (
	Bronze = Role{Dark: "#D98E5F", Light: "#96491A"}
	Silver = Role{Dark: "#D3D9E8", Light: "#56657F"}
	Gold   = Role{Dark: "#FFC857", Light: "#875400"}
)

// Color is the colour of r on a dark or a light background.
func (r Role) Color(dark bool) color.Color {
	if dark {
		return lipgloss.Color(r.Dark)
	}
	return lipgloss.Color(r.Light)
}
