package site

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math/bits"
)

// The icons are drawn here, in Go, instead of being kept as binary files:
// the favicon's shapes are the single source, and every size is derived from
// them. All arithmetic is done in integers, so the same bytes come out on
// every machine.

// Positions are in eighths of a pixel, and each pixel is sampled at 4×4
// points; coverage is the number of sample points inside a shape.
const (
	subUnits  = 8
	samples   = 4
	sampleMax = samples * samples
)

type point struct{ x, y int }

// The colours of the mark: a carbon tile, a white letter and one signal dot.
// brandStart is the colour of the tile, which fills every corner of an
// opaque icon.
var (
	brandStart = color.NRGBA{R: 0x14, G: 0x15, B: 0x17, A: 0xff}
	signal     = color.NRGBA{R: 0xc8, G: 0x43, B: 0x26, A: 0xff}
	white      = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
)

// mask records, per pixel, which of its sample points a shape covers.
type mask struct {
	w, h int
	bits []uint16
}

func newMask(w, h int) *mask {
	return &mask{w: w, h: h, bits: make([]uint16, w*h)}
}

func (m *mask) coverage(x, y int) int {
	return bits.OnesCount16(m.bits[y*m.w+x])
}

// fill marks every sample point inside the box for which inside is true.
// The box is given in eighths of a pixel.
func (m *mask) fill(minX, minY, maxX, maxY int, inside func(x, y int) bool) {
	for py := max(minY/subUnits, 0); py <= min(maxY/subUnits, m.h-1); py++ {
		for px := max(minX/subUnits, 0); px <= min(maxX/subUnits, m.w-1); px++ {
			var covered uint16
			for s := range sampleMax {
				// Sample points sit at the odd eighths: 1, 3, 5 and 7.
				x := px*subUnits + 2*(s%samples) + 1
				y := py*subUnits + 2*(s/samples) + 1
				if inside(x, y) {
					covered |= 1 << s
				}
			}
			m.bits[py*m.w+px] |= covered
		}
	}
}

// stroke draws the line from a to b with round ends, radius units wide on
// each side.
func (m *mask) stroke(a, b point, radius int) {
	dx, dy := b.x-a.x, b.y-a.y
	length2 := dx*dx + dy*dy
	r2 := radius * radius
	m.fill(min(a.x, b.x)-radius, min(a.y, b.y)-radius, max(a.x, b.x)+radius, max(a.y, b.y)+radius, func(x, y int) bool {
		px, py := x-a.x, y-a.y
		along := px*dx + py*dy
		switch {
		case along <= 0:
			return px*px+py*py <= r2
		case along >= length2:
			qx, qy := x-b.x, y-b.y
			return qx*qx+qy*qy <= r2
		default:
			// The squared distance to the line, without dividing.
			return (px*px+py*py)*length2-along*along <= r2*length2
		}
	})
}

func (m *mask) polyline(points []point, radius int) {
	if len(points) == 1 {
		m.stroke(points[0], points[0], radius)
	}
	for i := 1; i < len(points); i++ {
		m.stroke(points[i-1], points[i], radius)
	}
}

// roundedRect covers a square of the given size with its top left corner at
// (left, top) and its corners rounded by radius, all in pixels.
func (m *mask) roundedRect(left, top, size, radius int) {
	x0, y0, x1, y1 := left*subUnits, top*subUnits, (left+size)*subUnits, (top+size)*subUnits
	r := radius * subUnits
	m.fill(x0, y0, x1, y1, func(x, y int) bool {
		if x < x0 || x > x1 || y < y0 || y > y1 {
			return false
		}
		// How far the point reaches into the square around a corner.
		cx := max(x0+r-x, x-(x1-r), 0)
		cy := max(y0+r-y, y-(y1-r), 0)
		return cx == 0 || cy == 0 || cx*cx+cy*cy <= r*r
	})
}

// blend lays colour c over dst with a weight of num out of den.
func blend(dst, c color.NRGBA, num, den int) color.NRGBA {
	mix := func(a, b uint8) uint8 {
		return uint8((int(a)*(den-num) + int(b)*num + den/2) / den)
	}
	return color.NRGBA{R: mix(dst.R, c.R), G: mix(dst.G, c.G), B: mix(dst.B, c.B), A: dst.A}
}

// The mark is the favicon's path "M38 26V72H66" with a stroke 12 wide, on a
// square of 100 units, and the favicon's signal dot: a circle of radius 7
// centred on (66, 34).
var (
	markPath = []point{{38, 26}, {38, 72}, {66, 72}}
	markDot  = point{66, 34}
)

const (
	markBox    = 100
	markStroke = 12
	markDotR   = 7
)

// drawMark strokes the mark into m, scaled so that its 100-unit square is
// size pixels wide, with its top left corner at (left, top) pixels.
func drawMark(m *mask, left, top, size int) {
	scaled := make([]point, len(markPath))
	for i, p := range markPath {
		scaled[i] = point{left*subUnits + p.x*size*subUnits/markBox, top*subUnits + p.y*size*subUnits/markBox}
	}
	m.polyline(scaled, markStroke*size*subUnits/markBox/2)
}

// drawDot fills the signal dot into m, placed and scaled as drawMark places
// the letter.
func drawDot(m *mask, left, top, size int) {
	centre := point{left*subUnits + markDot.x*size*subUnits/markBox, top*subUnits + markDot.y*size*subUnits/markBox}
	m.stroke(centre, centre, markDotR*size*subUnits/markBox)
}

// iconPNG draws a square icon. The mark fills markPercent of the width;
// cornerPercent rounds the corners of the background and leaves what is
// outside transparent.
func iconPNG(size, markPercent, cornerPercent int) []byte {
	shape := newMask(size, size)
	shape.roundedRect(0, 0, size, size*cornerPercent/100)
	mark, dot := newMask(size, size), newMask(size, size)
	inner := size * markPercent / 100
	drawMark(mark, (size-inner)/2, (size-inner)/2, inner)
	drawDot(dot, (size-inner)/2, (size-inner)/2, inner)

	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			c := blend(blend(brandStart, signal, dot.coverage(x, y), sampleMax), white, mark.coverage(x, y), sampleMax)
			c.A = uint8(shape.coverage(x, y) * 0xff / sampleMax)
			if c.A == 0 {
				c = color.NRGBA{}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return encodePNG(img)
}

// glyph is one letter of the word mark, drawn as round-ended strokes on a
// grid where a capital is 800 units tall (eighths of a design unit).
type glyph struct {
	advance int
	strokes [][]point
}

// wordmarkGlyphs holds the letters of "LibreUtils". The curves were
// flattened to line segments ahead of time, so that drawing them needs no
// trigonometry at build time.
var wordmarkGlyphs = map[rune]glyph{
	'L': {advance: 400, strokes: [][]point{
		{{0, 0}, {0, 800}, {400, 800}},
	}},
	'i': {advance: 0, strokes: [][]point{
		{{0, 272}, {0, 800}},
		{{0, 40}, {0, 48}},
	}},
	'b': {advance: 528, strokes: [][]point{
		{{0, 0}, {0, 800}},
		{{528, 536}, {523, 483}, {507, 432}, {481, 385}, {446, 345}, {404, 312}, {356, 288}, {304, 275}, {251, 272}, {198, 280}, {148, 299}, {102, 327}, {64, 364}, {33, 408}, {12, 457}, {1, 509}, {1, 563}, {12, 615}, {33, 664}, {64, 708}, {102, 745}, {148, 773}, {198, 792}, {251, 800}, {304, 797}, {356, 784}, {404, 760}, {446, 727}, {481, 687}, {507, 640}, {523, 589}, {528, 536}},
	}},
	'r': {advance: 320, strokes: [][]point{
		{{0, 272}, {0, 800}},
		{{0, 512}, {4, 466}, {17, 422}, {39, 381}, {67, 345}, {102, 315}, {142, 293}, {186, 278}, {232, 272}, {278, 275}, {322, 286}, {364, 306}, {401, 334}},
	}},
	'e': {advance: 528, strokes: [][]point{
		{{0, 536}, {528, 536}},
		{{528, 536}, {522, 482}, {506, 430}, {479, 383}, {444, 343}, {400, 310}, {351, 287}, {299, 274}, {245, 273}, {191, 282}, {141, 302}, {96, 332}, {58, 371}, {29, 417}, {9, 467}, {0, 521}, {3, 575}, {16, 627}, {40, 676}, {73, 719}, {115, 754}, {162, 780}, {214, 795}, {268, 800}, {322, 794}, {373, 776}, {420, 749}, {460, 713}},
	}},
	'U': {advance: 576, strokes: [][]point{
		{{0, 0}, {0, 512}, {6, 568}, {22, 622}, {49, 672}, {84, 716}, {128, 751}, {178, 778}, {232, 794}, {288, 800}, {344, 794}, {398, 778}, {448, 751}, {492, 716}, {527, 672}, {554, 622}, {570, 568}, {576, 512}, {576, 0}},
	}},
	't': {advance: 352, strokes: [][]point{
		{{112, 48}, {112, 624}, {115, 658}, {125, 691}, {142, 722}, {164, 748}, {190, 770}, {221, 787}, {254, 797}, {288, 800}, {352, 800}},
		{{0, 272}, {320, 272}},
	}},
	'l': {advance: 0, strokes: [][]point{
		{{0, 0}, {0, 800}},
	}},
	's': {advance: 400, strokes: [][]point{
		{{308, 328}, {290, 308}, {269, 291}, {245, 280}, {218, 273}, {191, 272}, {165, 277}, {140, 287}, {117, 301}, {98, 320}, {83, 343}, {73, 368}, {68, 395}, {69, 422}, {76, 448}, {87, 472}, {103, 494}, {124, 512}, {147, 525}, {173, 533}, {200, 536}, {227, 539}, {253, 547}, {276, 560}, {297, 578}, {313, 600}, {324, 624}, {331, 650}, {332, 677}, {327, 704}, {317, 729}, {302, 752}, {283, 771}, {260, 785}, {235, 795}, {209, 800}, {182, 799}, {155, 792}, {131, 781}, {110, 764}, {92, 744}},
	}},
}

const (
	wordmark       = Name
	glyphHeight    = 800 // the height of a capital, in glyph units
	glyphGap       = 208 // the room between two letters
	glyphThickness = 112 // the width of a stroke
)

// wordmarkWidth is the width of the word mark in glyph units.
func wordmarkWidth() int {
	width := 0
	for i, letter := range wordmark {
		if i > 0 {
			width += glyphGap
		}
		width += wordmarkGlyphs[letter].advance
	}
	return width
}

// drawWordmark strokes the word mark into m with capitals of the given
// height in pixels, starting at (left, top) pixels.
func drawWordmark(m *mask, left, top, height int) {
	scale := func(units int) int { return units * height * subUnits / glyphHeight }
	pen := 0
	for _, letter := range wordmark {
		g := wordmarkGlyphs[letter]
		for _, stroke := range g.strokes {
			scaled := make([]point, len(stroke))
			for i, p := range stroke {
				scaled[i] = point{left*subUnits + scale(pen+p.x), top*subUnits + scale(p.y)}
			}
			m.polyline(scaled, scale(glyphThickness)/2)
		}
		pen += g.advance + glyphGap
	}
}

const (
	ogWidth  = 1200
	ogHeight = 630
)

// ogImagePNG draws the picture shown when a page is shared: the icon and the
// name, white on the carbon of the tile.
func ogImagePNG() []byte {
	const (
		tileSize  = 200
		capHeight = 120
		gap       = 52
	)
	wordWidth := wordmarkWidth() * capHeight / glyphHeight
	left := (ogWidth - (tileSize + gap + wordWidth)) / 2
	tileTop := (ogHeight - tileSize) / 2

	// The icon is a lighter tile with the mark on it, so that the mark does
	// not read as one more letter of the name.
	tile := newMask(ogWidth, ogHeight)
	tile.roundedRect(left, tileTop, tileSize, tileSize*14/100)
	shapes, dot := newMask(ogWidth, ogHeight), newMask(ogWidth, ogHeight)
	drawMark(shapes, left, tileTop, tileSize)
	drawDot(dot, left, tileTop, tileSize)
	drawWordmark(shapes, left+tileSize+gap, (ogHeight-capHeight)/2, capHeight)

	img := image.NewNRGBA(image.Rect(0, 0, ogWidth, ogHeight))
	for y := range ogHeight {
		for x := range ogWidth {
			c := blend(brandStart, white, tile.coverage(x, y), sampleMax*12)
			c = blend(c, signal, dot.coverage(x, y), sampleMax)
			img.SetNRGBA(x, y, blend(c, white, shapes.coverage(x, y), sampleMax))
		}
	}
	return encodePNG(img)
}

func encodePNG(img image.Image) []byte {
	var buf bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestCompression}
	if err := encoder.Encode(&buf, img); err != nil {
		panic("site: encoding an icon failed: " + err.Error())
	}
	return buf.Bytes()
}
