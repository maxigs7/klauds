package tray

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

// IconStyle is how the tray icon is drawn on one platform.
type IconStyle struct {
	Size int         // pixels per side
	Pad  float64     // grid units of empty margin around the 24-unit mark
	Ink  color.NRGBA // the mark's color; macOS template icons only use its alpha
}

var (
	// MacTemplate fills the status bar's height (Wails sizes it to the bar), drawn at 2x with KlaudsBar's 18pt mark
	// in the 22pt bar.
	MacTemplate = IconStyle{Size: 44, Pad: 24 * (22.0/18 - 1) / 2, Ink: color.NRGBA{A: 255}}
	// Light is for light taskbars and panels.
	Light = IconStyle{Size: 64, Ink: color.NRGBA{R: 0x26, G: 0x21, B: 0x5C, A: 255}}
	// Dark is for dark taskbars and panels.
	Dark = IconStyle{Size: 64, Ink: color.NRGBA{R: 255, G: 255, B: 255, A: 255}}
)

// The mark, KlaudsBar's BotMark: a bot head with an antenna on a 24-unit grid, y up. The head fills from the
// bottom with usage; the eyes stay cut out of the fill and solid above it, so the face reads at any level.
var (
	head       = rrect{x: 3.5, y: 4, w: 17, h: 12, r: 4}
	eyes       = [2]rrect{{x: 8, y: 8.5, w: 2.2, h: 4, r: 1.1}, {x: 13.8, y: 8.5, w: 2.2, h: 4, r: 1.1}}
	antennaTop = 20.4 - 1
	tip        = circle{x: 12, y: 20.4, r: 1.6}
)

const (
	grid    = 24.0
	stroke  = 1.4
	samples = 4 // per axis, per pixel
)

// Icon draws the mark with the head filled to usage percent (nil or <= 0: empty) as a PNG.
func Icon(usage *float64, s IconStyle) []byte {
	level := head.y
	if usage != nil {
		level += head.h * math.Min(math.Max(*usage, 0), 100) / 100
	}

	img := image.NewNRGBA(image.Rect(0, 0, s.Size, s.Size))
	span := grid + 2*s.Pad
	unit := span / float64(s.Size)

	for py := range s.Size {
		for px := range s.Size {
			hits := 0

			for sy := range samples {
				for sx := range samples {
					// Sample point in grid units, y up.
					x := (float64(px)+(float64(sx)+0.5)/samples)*unit - s.Pad
					y := grid - ((float64(py)+(float64(sy)+0.5)/samples)*unit - s.Pad)

					if ink(x, y, level) {
						hits++
					}
				}
			}

			if hits > 0 {
				c := s.Ink
				c.A = uint8(int(c.A) * hits / (samples * samples)) // #nosec G115 -- hits <= samples*samples: at most c.A
				img.SetNRGBA(px, py, c)
			}
		}
	}

	var buf bytes.Buffer

	_ = png.Encode(&buf, img) // encoding an in-memory NRGBA cannot fail

	return buf.Bytes()
}

// ink reports whether the grid point (x, y) is drawn when the head is filled up to level.
func ink(x, y, level float64) bool {
	d := head.dist(x, y)
	if math.Abs(d) <= stroke/2 {
		return true // outline
	}

	inEye := eyes[0].dist(x, y) <= 0 || eyes[1].dist(x, y) <= 0

	switch {
	case d < 0 && y < level:
		return !inEye // fill, eyes cut out
	case inEye:
		return true // eyes above the fill
	case segmentDist(x, y, 12, head.y+head.h, 12, antennaTop) <= stroke/2:
		return true
	default:
		return math.Hypot(x-tip.x, y-tip.y) <= tip.r
	}
}

type rrect struct{ x, y, w, h, r float64 }

// dist is the signed distance from (px, py) to the rounded rectangle: negative inside.
func (b rrect) dist(px, py float64) float64 {
	hx, hy := b.w/2, b.h/2
	qx := math.Abs(px-(b.x+hx)) - hx + b.r
	qy := math.Abs(py-(b.y+hy)) - hy + b.r

	return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - b.r
}

type circle struct{ x, y, r float64 }

func segmentDist(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	t := math.Max(0, math.Min(1, ((px-ax)*dx+(py-ay)*dy)/(dx*dx+dy*dy)))

	return math.Hypot(px-(ax+t*dx), py-(ay+t*dy))
}
