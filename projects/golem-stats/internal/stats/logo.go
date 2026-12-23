package stats

import "github.com/duplicateguid/golem/projects/golem-stats/internal/palette"

const (
	// logoBox is the side of the square that logoParts are drawn in.
	logoBox  = 64
	logoSize = 36
	logoTop  = 12
)

// logoParts are the stones, the eyes and the sign on the forehead of Golem's
// logo, simplified so that it still reads at logoSize. Each has a CSS class.
var logoParts = []struct {
	class string
	role  palette.Role
	paths []string
}{
	{"stone", palette.Role{Dark: "#C3C7D6", Light: "#6B7084"}, []string{
		"M24 2L40 2L38.5 21L32 28L25.5 21Z",
		"M21 3L13.5 9L10.5 23L22 20.5L23 17Z",
		"M10.3 25.5L22.5 22.8L30.8 30.5L30.8 35L24 31.5L10.5 30Z",
		"M30.6 37L33.4 37L36.5 46L32 48.3L27.5 46Z",
		"M10.5 33L13 36L20 41.3L27.3 40.3L24.5 46.5L20.5 49L19 54L11.2 45.5Z",
	}},
	{"shade", palette.Role{Dark: "#8A90A6", Light: "#4A4E61"}, []string{
		"M43 3L50.5 9L53.5 23L42 20.5L41 17Z",
		"M53.7 25.5L41.5 22.8L33.2 30.5L33.2 35L40 31.5L53.5 30Z",
		"M53.5 33L51 36L44 41.3L36.7 40.3L39.5 46.5L43.5 49L45 54L52.8 45.5Z",
		"M20.8 55.5L22.6 50.6L41.4 50.6L43.2 55.5L40 62L24 62Z",
	}},
	{"cold", palette.Role{Dark: "#4FC3F7", Light: "#0284BE"}, []string{
		"M14.5 33L23.5 34L28 37.5L20 38.5Z",
	}},
	{"glow", palette.Role{Dark: "#FF9F43", Light: "#D9730D"}, []string{
		"M49.5 33L40.5 34L36 37.5L44 38.5Z",
		"M32 7L35.2 13L32 19L28.8 13Z",
	}},
}

// logo draws Golem's face in the top right corner, above the period.
func (c *card) logo() {
	// The face is narrower than its box, so the box sticks out to the right for
	// the face to end where the text does.
	const faceRight = 53.7
	const scale = float64(logoSize) / logoBox
	c.p(`<g transform="translate(%.2f %d) scale(%.4f)">`, cardWidth-cardPad-faceRight*scale, logoTop, scale)
	for _, part := range logoParts {
		for _, d := range part.paths {
			c.p(`<path class="%s" d="%s"/>`, part.class, d)
		}
	}
	c.p("</g>")
}
