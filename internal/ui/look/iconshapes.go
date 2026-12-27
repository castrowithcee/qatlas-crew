package look

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"slices"
	"strconv"
	"strings"
)

// The own pictures are lines on a grid of 16 units, as the kit's outlines: pictureSize pixels, strokes of 1.4 units.
const (
	pictureSize = 64
	halfStroke  = 0.7
)

type point struct{ x, y float64 }

// shape is straight strokes and strokes along circles.
type shape struct {
	lines [][2]point
	rings []point // centers, of radius ringRadius
}

const ringRadius = 1.6

func branchShape() shape {
	s := shape{
		lines: [][2]point{{{4.5, 5}, {4.5, 11}}},
		rings: []point{{4.5, 3.4}, {4.5, 12.6}, {11.5, 4.9}},
	}
	// The bend to the second branch is a cubic curve.
	curve := [4]point{{4.5, 9.5}, {9.5, 9.5}, {11.5, 9}, {11.5, 6.5}}
	last := curve[0]
	for i := 1; i <= 12; i++ {
		t := float64(i) / 12
		u := 1 - t
		at := func(get func(point) float64) float64 {
			return u*u*u*get(curve[0]) + 3*u*u*t*get(curve[1]) + 3*u*t*t*get(curve[2]) + t*t*t*get(curve[3])
		}
		next := point{at(func(p point) float64 { return p.x }), at(func(p point) float64 { return p.y })}
		s.lines, last = append(s.lines, [2]point{last, next}), next
	}
	return s
}

// boxShape is a window with a line from a to b through it.
func boxShape(a, b point) shape {
	lt, rt, rb, lb := point{1.5, 2.5}, point{14.5, 2.5}, point{14.5, 13.5}, point{1.5, 13.5}
	return shape{lines: [][2]point{{lt, rt}, {rt, rb}, {rb, lb}, {lb, lt}, {a, b}}}
}

// strokes are polylines, each written as points "x,y" with a blank between.
func strokes(paths ...string) shape {
	var s shape
	for _, path := range paths {
		var last point
		for i, pair := range strings.Fields(path) {
			x, y, _ := strings.Cut(pair, ",")
			next := point{number(x), number(y)}
			if i > 0 {
				s.lines = append(s.lines, [2]point{last, next})
			}
			last = next
		}
	}
	return s
}

func number(text string) float64 {
	n, _ := strconv.ParseFloat(text, 64) // the paths are built in
	return n
}

// windowShape is the outline of a window with strokes in it.
func windowShape(paths ...string) shape {
	return strokes(append([]string{"1.5,2.5 14.5,2.5 14.5,13.5 1.5,13.5 1.5,2.5"}, paths...)...)
}

// arc adds the part of a circle around c from one angle to another, in degrees, clockwise on the screen.
func (s shape) arc(c point, radius, from, to float64) shape {
	at := func(deg float64) point {
		return point{c.x + radius*math.Cos(deg*math.Pi/180), c.y + radius*math.Sin(deg*math.Pi/180)}
	}
	const steps = 24
	for i := range steps {
		s.lines = append(s.lines, [2]point{at(from + (to-from)*float64(i)/steps), at(from + (to-from)*float64(i+1)/steps)})
	}
	return s
}

func undoShape() shape {
	return strokes("5.5,3 2.5,6 5.5,9", "2.5,6 9.5,6", "9.5,13.5 6,13.5").arc(point{9.5, 9.75}, 3.75, -90, 90)
}

func refreshShape() shape {
	return strokes("13,2 13,5 10,5").arc(point{8, 8}, 5, 0, 314)
}

// mirrored turns s from left to right.
func (s shape) mirrored() shape {
	out := shape{lines: slices.Clone(s.lines)}
	for i := range out.lines {
		for j := range out.lines[i] {
			out.lines[i][j].x = 16 - out.lines[i][j].x
		}
	}
	return out
}

// distance is that of p to the nearest stroke.
func (s shape) distance(p point) float64 {
	d := math.Inf(1)
	for _, l := range s.lines {
		dx, dy := l[1].x-l[0].x, l[1].y-l[0].y
		t := 0.0
		if n := dx*dx + dy*dy; n > 0 {
			t = math.Max(0, math.Min(1, ((p.x-l[0].x)*dx+(p.y-l[0].y)*dy)/n))
		}
		d = math.Min(d, math.Hypot(p.x-l[0].x-t*dx, p.y-l[0].y-t*dy))
	}
	for _, c := range s.rings {
		d = math.Min(d, math.Abs(math.Hypot(p.x-c.x, p.y-c.y)-ringRadius))
	}
	return d
}

// drawPicture renders s as a PNG whose opacity is the shape, which takes the color of its text.
func drawPicture(s shape) []byte {
	const unit = float64(pictureSize) / 16
	img := image.NewNRGBA(image.Rect(0, 0, pictureSize, pictureSize))
	for y := range pictureSize {
		for x := range pictureSize {
			d := s.distance(point{(float64(x) + 0.5) / unit, (float64(y) + 0.5) / unit})
			alpha := math.Max(0, math.Min(1, (halfStroke-d)*unit+0.5))
			img.SetNRGBA(x, y, color.NRGBA{A: uint8(alpha * 255)})
		}
	}
	var out bytes.Buffer
	_ = png.Encode(&out, img) // a buffer takes every write
	return out.Bytes()
}
