package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"sync"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

// The look follows the HUD mock-up: its rings, dash patterns, opacities and core are given below in the
// mock-up's own units (a 480 by 480 box, centre 240), and drawn at sc of that, centred on cx, cy: high
// in the frame, so that the phase's heading (LISTENING, PROCESSING, RESPONSE) fits under them, in
// spaced capitals over a fading line, as in the mock-up.
//
// Budget: 35 frames of 288x288 at four bytes a pixel is 11.6 MB, inside the device's 12 MB.
const Size = 288

const (
	cx = Size / 2.0 // the rings' centre
	cy = 124.0
	sc = 0.63 // mock-up units to pixels: the outermost ring, 186 breathing to 192, just fits above cy

	headBase = 264 // the heading's baseline, and its line under it
	headLine = 276

	ringFrames  = 12 // the rings' loop, for listening and replying: 2 seconds at 6 a second
	ringFPS     = 6
	thinkFrames = 12 // the scanning loop: 1 second at 12 a second
	thinkFPS    = 12
	hearSteps   = 4 // voice levels while listening
	talkSteps   = 6 // voice levels while replying
)

// The colours the frames are being drawn in (Build sets them from its Theme): accent for the rings,
// the glow and the headings, core for the heart of the reply's core, fail for the failed frame.
var accent, core, fail color.NRGBA

// Frame is one named picture of the pack.
type Frame struct {
	Name string
	Img  *image.RGBA
}

// Look is every frame and the pack that names them.
type Look struct {
	Frames []Frame
	Pack   addonapi.TurnPack
}

// Build draws the whole look in Cyan, as the program ships it.
func Build() Look { return BuildIn(Cyan) }

// buildMu keeps two drawings from changing the colours under each other.
var buildMu sync.Mutex

// BuildIn draws the whole look in a theme's colours.
//
// Listening and replying share the turning rings (the time frames); what differs is drawn over them
// by the voice's loudness: the core and voice bars while listening, the core core and its ripples
// while answering.
func BuildIn(t Theme) Look {
	buildMu.Lock()
	defer buildMu.Unlock()
	accent, core, fail = t.Accent, t.Core, t.Fail
	var l Look
	add := func(name string, img *image.RGBA) string {
		l.Frames = append(l.Frames, Frame{name, img})
		return name
	}
	var rings, think, hear, talk []string
	for i := range ringFrames {
		rings = append(rings, add(fmt.Sprintf("rings_%02d", i), drawRings(float64(i)/ringFrames, accent)))
	}
	for i := range thinkFrames {
		think = append(think, add(fmt.Sprintf("think_%02d", i), drawThinking(float64(i)/thinkFrames)))
	}
	for i := range hearSteps {
		hear = append(hear, add(fmt.Sprintf("hear_%d", i), drawHearing(i)))
	}
	for i := range talkSteps {
		talk = append(talk, add(fmt.Sprintf("talk_%d", i), drawTalking(float64(i)/(talkSteps-1))))
	}
	failed := add("failed", drawFailed())

	l.Pack = addonapi.TurnPack{
		Place: addonapi.TurnBeside,
		Phases: map[string]addonapi.TurnPhase{
			addonapi.TurnListening: {Frames: rings, FPS: ringFPS, Loud: hear},
			addonapi.TurnThinking:  {Frames: think, FPS: thinkFPS},
			addonapi.TurnReplying:  {Frames: rings, FPS: ringFPS, Loud: talk},
			addonapi.TurnFailed:    {Frames: []string{failed}, FPS: 1},
		},
	}
	return l
}

// PNG encodes a frame.
func PNG(img *image.RGBA) []byte {
	var b bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&b, img); err != nil {
		panic(err) // encoding an in-memory RGBA cannot fail
	}
	return b.Bytes()
}

// ---- the pictures, in mock-up units ---------------------------------------------------------

// backdrop is the mock-up's panel behind the rings: a soft accent glow from the centre and a faint
// grid, both fading out before the frame's edge so no square shows on the Show's background.
func backdrop(img *image.RGBA) {
	for y := range Size {
		for x := range Size {
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			d := math.Hypot(dx, dy) / sc // mock-up units from the centre
			if d > 192 {
				continue
			}
			fade := 1 - d/192
			a := 0.16 * fade * fade // the glow: #38e1ff22 at the centre
			ux, uy := (float64(x)+0.5-cx)/sc, (float64(y)+0.5-cy)/sc
			if gx, gy := math.Mod(ux+16+3200, 32), math.Mod(uy+16+3200, 32); gx < 0.9 || gy < 0.9 {
				a += 0.11 * math.Min(1, fade*1.6) // the grid: 0.6 px lines at 18%
			}
			over(img, x, y, alpha(accent, a))
		}
	}
}

// drawRings is the turning HUD, t (0..1) through its loop, from the mock-up's listening screen: the
// breathing outer ring, the dotted ring turning one way and the long-and-short dashed ring the other.
// Each turns by whole repeats of its pattern a loop, so the loop has no jump.
func drawRings(t float64, col color.NRGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, Size, Size))
	if col == accent {
		backdrop(img)
	}
	breathe := 0.5 - 0.5*math.Cos(2*math.Pi*t)
	ring(img, 186*(0.97+0.06*breathe), 1, alpha(col, 0.5*(0.35+0.55*breathe))) // opacity .35-.9 of a .5 stroke
	dashedPx(img, 164, 2, []float64{2, 9}, 6, t, alpha(col, 0.8))
	dashedPx(img, 140, 6, []float64{120, 40, 20, 40}, -1, t, alpha(col, 0.55))
	return img
}

// drawHearing is drawn over the rings while listening, at voice level step (0 quiet): the core, the
// long-dashed inner ring and the voice bars.
func drawHearing(step int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, Size, Size))
	level := float64(step) / (hearSteps - 1)
	dashedPx(img, 116, 1.5, []float64{300, 60}, 0, 0, alpha(accent, 0.9))
	disc(img, 92, alpha(accent, 0.06))
	ring(img, 92, 1, alpha(accent, 0.9))
	heights := []float64{18, 34, 52, 70, 88, 104, 116, 104, 88, 70, 52, 34, 18}
	// A little unevenness, the same at each level, so the bars read as a voice and not a shape.
	jitter := []float64{0.9, 1.1, 0.85, 1.05, 0.95, 1.1, 1, 0.9, 1.08, 0.92, 1.1, 0.95, 1}
	for i, h := range heights {
		k := 0.25 + 0.75*level
		if step > 0 {
			k *= jitter[(i+step*3)%len(jitter)]
		}
		h = math.Min(h*k, 116)
		x := 240 - 75 + float64(i)*12
		pill(img, x, 240-h/2, 6, h, accent)
	}
	heading(img, "LISTENING", accent, true)
	return img
}

// drawTalking is drawn over the rings while replying, at voice level 0..1: the mock-up's core (its
// halo, its glow and its white heart) swelling with the voice, and two ripples going out from it.
func drawTalking(level float64) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, Size, Size))
	for k, at := range []float64{level, level * 0.55} {
		if at <= 0.05 {
			continue
		}
		r := 96 + (186-96)*at
		ring(img, r, 2, alpha(accent, 0.9*(1-at)+0.15*float64(1-k)))
	}
	s := 0.92 + 0.14*level
	disc(img, 96*s, alpha(accent, 0.14))
	ring(img, 96*s, 2, accent)
	disc(img, 58*s, alpha(accent, 0.35))
	disc(img, 22*s, core)
	heading(img, "RESPONSE", accent, false)
	return img
}

// drawThinking is the mock-up's processing screen, t (0..1) through its loop: the slow dotted outer
// ring, the bright scanning arc with its head, the counter-turning dashed ring, the inner arc and the
// cluster of hexagons pulsing in turn.
func drawThinking(t float64) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, Size, Size))
	backdrop(img)
	dashedPx(img, 186, 1, []float64{1, 5}, 11, t, alpha(accent, 0.6))
	head := 360 * t
	arcCap(img, 164, 5, head-90, head, accent)
	dot(img, 164, head, 6, accent)
	dashedPx(img, 138, 3, []float64{60, 30}, -2, t, alpha(accent, 0.6))
	arcCap(img, 112, 2, -360*t-90, -360*t, alpha(accent, 0.9))
	disc(img, 92, alpha(accent, 0.08))
	ring(img, 92, 1, accent)
	centres := [][2]float64{{0, 0}, {0, -30}, {26, -15}, {26, 15}, {0, 30}, {-26, 15}, {-26, -15}}
	for i, p := range centres {
		ph := t - float64(i)*0.17/1.2
		a := 0.2 + 0.8*(0.5-0.5*math.Cos(2*math.Pi*ph))
		hexagon(img, 240+p[0], 240+p[1], 13, alpha(accent, a))
	}
	heading(img, "PROCESSING", accent, false)
	return img
}

// drawFailed is the rings at rest in the fail colour (red, or white on the Red theme), with an empty core.
func drawFailed() *image.RGBA {
	img := drawRings(0.25, fail)
	disc(img, 92, alpha(fail, 0.08))
	ring(img, 92, 1, alpha(fail, 0.9))
	heading(img, "NO ANSWER", fail, false)
	return img
}

// ---- the heading ----------------------------------------------------------------------------

var headFace = func() font.Face {
	f, err := opentype.Parse(gomedium.TTF)
	if err != nil {
		panic(err)
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 15, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		panic(err)
	}
	return face
}()

// heading writes the phase's name under the rings in spaced capitals, centred, with a line under it
// that fades out at both ends, and (live) the mock-up's small dot before the word.
func heading(img *image.RGBA, text string, col color.NRGBA, live bool) {
	const spacing = 4.0
	width := -spacing
	for _, r := range text {
		adv, _ := headFace.GlyphAdvance(r)
		width += float64(adv)/64 + spacing
	}
	x := math.Round((Size - width) / 2)
	if live {
		x += 7
		z := vector.NewRasterizer(Size, Size)
		circlePath(z, x-12, headBase-5.5, 3.5)
		fill(img, z, col)
	}
	d := font.Drawer{Dst: img, Src: image.NewUniform(alpha(col, 0.95)), Face: headFace}
	for _, r := range text {
		d.Dot = fixed.Point26_6{X: fixed.Int26_6(x * 64), Y: fixed.I(headBase)}
		d.DrawString(string(r))
		adv, _ := headFace.GlyphAdvance(r)
		x += float64(adv)/64 + spacing
	}
	const half = 84
	for i := -half; i < half; i++ {
		u := (float64(i) + 0.5) / half
		over(img, Size/2+i, headLine, alpha(col, 0.7*(1-u*u)*(1-u*u)))
	}
}

// ---- drawing helpers, in mock-up units --------------------------------------------------------

func alpha(col color.NRGBA, a float64) color.NRGBA {
	col.A = uint8(math.Round(math.Max(0, math.Min(1, a)) * float64(col.A)))
	return col
}

// over blends one pixel.
func over(img *image.RGBA, x, y int, col color.NRGBA) {
	a := uint32(col.A)
	i := img.PixOffset(x, y)
	p := img.Pix[i : i+4 : i+4]
	inv := 255 - a
	p[0] = uint8((uint32(col.R)*a + uint32(p[0])*inv) / 255)
	p[1] = uint8((uint32(col.G)*a + uint32(p[1])*inv) / 255)
	p[2] = uint8((uint32(col.B)*a + uint32(p[2])*inv) / 255)
	p[3] = uint8(a + uint32(p[3])*inv/255)
}

func fill(img *image.RGBA, z *vector.Rasterizer, col color.NRGBA) {
	z.Draw(img, img.Bounds(), image.NewUniform(col), image.Point{})
}

// pt is a point at radius r (mock-up units) and deg degrees, 0 at the top, clockwise.
func pt(r, deg float64) (float32, float32) {
	a := (deg - 90) * math.Pi / 180
	return float32(cx + r*sc*math.Cos(a)), float32(cy + r*sc*math.Sin(a))
}

// px is a mock-up point in pixels.
func px(x, y float64) (float32, float32) {
	return float32(cx + (x-240)*sc), float32(cy + (y-240)*sc)
}

// band fills the ring between r0 and r1 from a0 to a1 degrees.
func band(img *image.RGBA, r0, r1, a0, a1 float64, col color.NRGBA) {
	z := vector.NewRasterizer(Size, Size)
	steps := int(math.Max(4, math.Abs(a1-a0)/1.5))
	for i := 0; i <= steps; i++ {
		x, y := pt(r1, a0+(a1-a0)*float64(i)/float64(steps))
		if i == 0 {
			z.MoveTo(x, y)
		} else {
			z.LineTo(x, y)
		}
	}
	for i := steps; i >= 0; i-- {
		x, y := pt(math.Max(0, r0), a0+(a1-a0)*float64(i)/float64(steps))
		z.LineTo(x, y)
	}
	z.ClosePath()
	fill(img, z, col)
}

// ring strokes a whole circle of radius r, w wide.
func ring(img *image.RGBA, r, w float64, col color.NRGBA) { band(img, r-w/2, r+w/2, 0, 360, col) }

func disc(img *image.RGBA, r float64, col color.NRGBA) { band(img, 0, r, 0, 360, col) }

// dashedPx strokes a ring in an SVG-style dash pattern given in mock-up pixels along the ring,
// stretched a little so a whole number of repeats goes round. It turns by turns repeats over a loop,
// t of the way through it (negative turns go the other way).
func dashedPx(img *image.RGBA, r, w float64, pattern []float64, turns, t float64, col color.NRGBA) {
	periodPx := 0.0
	for _, p := range pattern {
		periodPx += p
	}
	n := math.Max(1, math.Round(2*math.Pi*r/periodPx))
	period := 360 / n
	degPerPx := period / periodPx
	rot := turns * period * t
	for k := range int(n) {
		a := rot + float64(k)*period
		for i, p := range pattern {
			if i%2 == 0 {
				band(img, r-w/2, r+w/2, a, a+p*degPerPx, col)
			}
			a += p * degPerPx
		}
	}
}

// arcCap strokes an arc from a0 to a1 degrees with round ends.
func arcCap(img *image.RGBA, r, w, a0, a1 float64, col color.NRGBA) {
	band(img, r-w/2, r+w/2, a0, a1, col)
	for _, a := range []float64{a0, a1} {
		x, y := pt(r, a)
		z := vector.NewRasterizer(Size, Size)
		circlePath(z, float64(x), float64(y), w/2*sc)
		fill(img, z, col)
	}
}

func dot(img *image.RGBA, r, deg, size float64, col color.NRGBA) {
	x, y := pt(r, deg)
	z := vector.NewRasterizer(Size, Size)
	circlePath(z, float64(x), float64(y), size*sc)
	fill(img, z, col)
}

func circlePath(z *vector.Rasterizer, x, y, r float64) {
	for i := 0; i <= 48; i++ {
		a := 2 * math.Pi * float64(i) / 48
		px, py := float32(x+r*math.Cos(a)), float32(y+r*math.Sin(a))
		if i == 0 {
			z.MoveTo(px, py)
		} else {
			z.LineTo(px, py)
		}
	}
	z.ClosePath()
}

func hexagon(img *image.RGBA, x, y, r float64, col color.NRGBA) {
	z := vector.NewRasterizer(Size, Size)
	for k := range 6 {
		a := math.Pi/3*float64(k) + math.Pi/6
		X, Y := px(x+r*math.Cos(a), y+r*math.Sin(a))
		if k == 0 {
			z.MoveTo(X, Y)
		} else {
			z.LineTo(X, Y)
		}
	}
	z.ClosePath()
	fill(img, z, col)
}

// pill fills a w by h bar at mock-up x, y with fully rounded ends, as the mock-up's rx 3 bars.
func pill(img *image.RGBA, x, y, w, h float64, col color.NRGBA) {
	r := math.Min(w, h) / 2
	z := vector.NewRasterizer(Size, Size)
	move := func(X, Y float64) { a, b := px(X, Y); z.MoveTo(a, b) }
	line := func(X, Y float64) { a, b := px(X, Y); z.LineTo(a, b) }
	quad := func(X1, Y1, X, Y float64) { a, b := px(X1, Y1); d, e := px(X, Y); z.QuadTo(a, b, d, e) }
	move(x+r, y)
	line(x+w-r, y)
	quad(x+w, y, x+w, y+r)
	line(x+w, y+h-r)
	quad(x+w, y+h, x+w-r, y+h)
	line(x+r, y+h)
	quad(x, y+h, x, y+h-r)
	line(x, y+r)
	quad(x, y, x+r, y)
	z.ClosePath()
	fill(img, z, col)
}
