package stats

import (
	"bytes"
	stdimage "image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// pngEnv names the directory that TestBadgePictures writes into for people to
// look at.
const pngEnv = "BADGE_PNGS"

func badgePicture(t *testing.T, a Achievement, w, h int) stdimage.Image {
	t.Helper()
	raw, err := BadgePNG(a, w, h)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if got := img.Bounds(); got != stdimage.Rect(0, 0, w, h) {
		t.Errorf("%s is %v, want %d by %d", a.ID, got, w, h)
	}
	return img
}

func hexColor(t *testing.T, s string) color.NRGBA {
	t.Helper()
	c := color.NRGBA{A: 0xFF}
	for i, v := range []*uint8{&c.R, &c.G, &c.B} {
		for _, d := range s[1+2*i : 3+2*i] {
			n := bytes.IndexByte([]byte("0123456789ABCDEF"), byte(d))
			if n < 0 {
				t.Fatalf("%q is not a colour", s)
			}
			*v = *v<<4 | uint8(n)
		}
	}
	return c
}

// coloured counts the pixels of a colour in a row or column that starts at x and y.
func coloured(img stdimage.Image, x, y, dx, dy, n int, want color.NRGBA) int {
	found := 0
	for i := range n {
		if color.NRGBAModel.Convert(img.At(x+i*dx, y+i*dy)) == want {
			found++
		}
	}
	return found
}

// Every achievement has a picture in every state, and no two are the same.
func TestBadgePictures(t *testing.T) {
	dir := os.Getenv(pngEnv)
	for _, a := range everyAchievement(t) {
		seen := map[string]bool{}
		for i, state := range a.States() {
			raw, err := BadgePNG(state, 128, 128)
			if err != nil {
				t.Fatal(err)
			}
			if seen[string(raw)] {
				t.Errorf("%s looks the same in two states", a.ID)
			}
			seen[string(raw)] = true
			if dir == "" {
				continue
			}
			name := a.ID + "-" + string(rune('0'+i)) + ".png"
			if err := os.WriteFile(filepath.Join(dir, name), raw, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// The lines have the width that the SVG gives them, at every size: 3 of 64 for
// the frame, and 2 of 24 in a square of 30 for the glyph.
func TestLinesOfPicturesAreScaled(t *testing.T) {
	m := metals[TierGold]
	a := Achievement{ID: IDDailyDriver, Progress: 1} // its glyph has a line across
	for _, side := range []int{64, 128, 256} {
		img := badgePicture(t, a, side, side)
		unit := side / badgeBox
		// Half of the pixels at both edges of a line may be blended.
		if got, want := coloured(img, 0, side/2, 1, 0, side/4, hexColor(t, m.edge)), 3*unit; got < want-2 || got > want {
			t.Errorf("at %d the frame is %d pixels wide, want %d", side, got, want)
		}
		// The line at 9 of 24, away from every other line of the glyph.
		x, y := side/2, (17+9*30/24)*unit
		if got, want := coloured(img, x, y-4*unit, 0, 1, 8*unit, hexColor(t, m.glyph)), 5*unit/2; got < want-2 || got > want {
			t.Errorf("at %d a line of the glyph is %d pixels wide, want %d", side, got, want)
		}
	}
}

func TestPictureIsCentred(t *testing.T) {
	a := Achievement{ID: IDQuickFix, Progress: 1}
	img := badgePicture(t, a, 100, 64)
	square := badgePicture(t, a, 64, 64)
	for y := range 64 {
		for x := range 100 {
			want := color.NRGBA{}
			if in := x - 18; in >= 0 && in < 64 {
				want = color.NRGBAModel.Convert(square.At(in, y)).(color.NRGBA)
			}
			if got := color.NRGBAModel.Convert(img.At(x, y)); got != want {
				t.Fatalf("pixel %d,%d is %v, want %v", x, y, got, want)
			}
		}
	}
}

func TestPictureWithoutPixels(t *testing.T) {
	for _, size := range [][2]int{{0, 10}, {10, 0}, {-1, 10}} {
		if _, err := BadgePNG(Achievement{ID: IDQuickFix}, size[0], size[1]); err == nil {
			t.Errorf("no error for %v", size)
		}
	}
}
