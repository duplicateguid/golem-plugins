package stats

import (
	"bytes"
	"fmt"
	stdimage "image"
	"image/png"
	"strings"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
)

// BadgePNG draws the badge of a as a PNG of width by height pixels: as large as
// it fits, in the middle, on a transparent background.
func BadgePNG(a Achievement, width, height int) ([]byte, error) {
	side := min(width, height)
	if side <= 0 {
		return nil, fmt.Errorf("a badge cannot be %d by %d pixels", width, height)
	}
	icon, err := oksvg.ReadIconStream(strings.NewReader(Badge(a)), oksvg.StrictErrorMode)
	if err != nil {
		return nil, fmt.Errorf("failed to read the badge of %s: %w", a.ID, err)
	}
	icon.SetTarget(float64(width-side)/2, float64(height-side)/2, float64(side), float64(side))
	scaleLines(icon, float64(side)/badgeBox)

	img := stdimage.NewRGBA(stdimage.Rect(0, 0, width, height))
	icon.Draw(rasterx.NewDasher(width, height, rasterx.NewScannerGV(width, height, img, img.Bounds())), 1)
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, fmt.Errorf("failed to write the badge of %s: %w", a.ID, err)
	}
	return out.Bytes(), nil
}

// scaleLines makes the lines of a badge as wide as its SVG has them. oksvg
// scales the shapes but not the width of their lines, neither by the size of the
// picture nor by the transform of a group. The frame comes first in a badge, and
// all that follows is in the group of the glyph, or has no lines.
func scaleLines(icon *oksvg.SvgIcon, scale float64) {
	for i := range icon.SVGPaths {
		icon.SVGPaths[i].LineWidth *= scale
		if i > 0 {
			icon.SVGPaths[i].LineWidth *= glyphScale
		}
	}
}
