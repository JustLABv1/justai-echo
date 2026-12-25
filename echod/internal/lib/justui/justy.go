package justui

import (
	"bytes"
	"embed"
	"image"
	"image/draw"
	_ "image/png"
	"math"
	"sync"
	"time"
)

// Justy, JustAI's mascot, drawn as the web app draws him (services/frontend/components/mascot.module.css):
// the same gradients, shadows, moods and movements, worked out here because the device has no browser. What
// does not change within a mood is worked out once (justyLayers); a frame only puts the layers together.
//
// Lengths are the style sheet's cqw: hundredths of his width. He is 93 of them tall.

const (
	justyW, justyH = 100.0, 93.0
	justyRoom      = 45.0 // how far the glow reaches past him, on every side
)

//go:embed assets/outfits/*.png
var outfitFiles embed.FS

type rgba struct{ r, g, b, a float64 } // premultiplied, 0 to 1

func hexColor(v uint32, alpha float64) rgba {
	f := func(s uint) float64 { return float64(v>>s&0xff) / 255 * alpha }
	return rgba{f(16), f(8), f(0), alpha}
}

func (c rgba) times(k float64) rgba { return rgba{c.r * k, c.g * k, c.b * k, c.a * k} }

func (c rgba) over(under rgba) rgba {
	k := 1 - c.a
	return rgba{c.r + under.r*k, c.g + under.g*k, c.b + under.b*k, c.a + under.a*k}
}

type stop struct {
	at float64
	c  rgba
}

func gradient(t float64, stops ...stop) rgba {
	if t <= stops[0].at {
		return stops[0].c
	}
	for i := 1; i < len(stops); i++ {
		if a, b := stops[i-1], stops[i]; t < b.at {
			k := (t - a.at) / (b.at - a.at)
			return a.c.times(1 - k).plus(b.c.times(k))
		}
	}
	return stops[len(stops)-1].c
}

func (c rgba) plus(d rgba) rgba { return rgba{c.r + d.r, c.g + d.g, c.b + d.b, c.a + d.a} }

// linear is a CSS linear-gradient's place at (x, y) of a w by h box, for its angle in degrees.
func linear(x, y, w, h, angle float64) float64 {
	s, c := math.Sincos(angle * math.Pi / 180)
	return ((x-w/2)*s-(y-h/2)*c)/(math.Abs(w*s)+math.Abs(h*c)) + 0.5
}

func ellipseAt(x, y, cx, cy, rx, ry float64) float64 { return math.Hypot((x-cx)/rx, (y-cy)/ry) }

// farthest is ellipseAt for a radial-gradient that reaches the farthest corner, as CSS has it by default.
func farthest(x, y, w, h, cx, cy float64) float64 {
	return ellipseAt(x, y, cx, cy, max(cx, w-cx)*math.Sqrt2, max(cy, h-cy)*math.Sqrt2)
}

// inside is how far (x, y) is inside his outline: border-radius 47% 53% 52% 48% / 57% 56% 44% 43%.
func inside(x, y float64) float64 {
	left, top := x < 47, y < 0.565*justyH
	rx, ry, cx := 52.0, 0.44*justyH, 48.0
	switch {
	case top && left:
		rx, ry, cx = 47, 0.57*justyH, 47
	case top:
		rx, ry, cx = 53, 0.56*justyH, 47
	case x < 48:
		rx, ry = 48, 0.43*justyH
	}
	cy := ry
	if !top {
		cy = justyH - ry
	}
	dx, dy := (x-cx)/rx, (y-cy)/ry
	f := math.Hypot(dx, dy)
	if f < 1e-6 {
		return min(rx, ry)
	}
	return (1 - f) * f / math.Hypot(dx/rx, dy/ry)
}

func insetShadow(x, y, ox, oy, blur float64, c rgba) rgba {
	return c.times(0.5 * math.Erfc(inside(x-ox, y-oy)/(blur/2)/math.Sqrt2))
}

// tint is a mood's filter: hue-rotate, or for sleeping a little less color.
type tint [9]float64

func hueRotate(degrees float64) tint {
	s, c := math.Sincos(degrees * math.Pi / 180)
	return tint{
		0.213 + c*0.787 - s*0.213, 0.715 - c*0.715 - s*0.715, 0.072 - c*0.072 + s*0.928,
		0.213 - c*0.213 + s*0.143, 0.715 + c*0.285 + s*0.140, 0.072 - c*0.072 - s*0.283,
		0.213 - c*0.213 - s*0.787, 0.715 - c*0.715 + s*0.715, 0.072 + c*0.928 + s*0.072,
	}
}

func saturate(k float64) tint {
	return tint{
		0.213 + 0.787*k, 0.715 - 0.715*k, 0.072 - 0.072*k,
		0.213 - 0.213*k, 0.715 + 0.285*k, 0.072 - 0.072*k,
		0.213 - 0.213*k, 0.715 - 0.715*k, 0.072 + 0.928*k,
	}
}

func (t tint) of(c rgba) rgba {
	f := func(i int) float64 { return clamp(t[i]*c.r+t[i+1]*c.g+t[i+2]*c.b, 0, c.a) }
	return rgba{f(0), f(3), f(6), c.a}
}

func moodTint(m Mood) tint {
	switch m {
	case Thinking:
		return hueRotate(25)
	case Listening:
		return hueRotate(-48)
	case Speaking:
		return hueRotate(-18)
	case Confused:
		return hueRotate(145)
	case Loved:
		return hueRotate(40)
	case Asleep:
		return saturate(0.6)
	}
	return hueRotate(0)
}

func put(m *image.RGBA, x, y int, c rgba) {
	p := m.Pix[m.PixOffset(x, y):]
	f := func(v float64) uint8 { return uint8(clamp(v, 0, 1)*255 + 0.5) }
	p[0], p[1], p[2], p[3] = f(c.r), f(c.g), f(c.b), f(c.a)
}

// justyLayers is him in one mood at one size, px pixels wide.
type justyLayers struct {
	glow  *image.RGBA // on black, with justyRoom around him
	glass *image.RGBA // his body
	core  *image.RGBA // the light in it, which pulses
	gloss *image.RGBA // what lies over both, already within his outline
	shape *image.RGBA // his outline, its alpha
}

func newLayers(mood Mood, px int) *justyLayers {
	filter, k := moodTint(mood), justyW/float64(px)
	tall := int(math.Ceil(justyH / k))
	room := int(justyRoom / k)
	box := func() *image.RGBA { return image.NewRGBA(image.Rect(0, 0, px, tall)) }
	l := &justyLayers{glow: image.NewRGBA(image.Rect(0, 0, px+2*room, tall+2*room)), glass: box(), core: box(), gloss: box(), shape: box()}

	rows(l.glow.Rect.Dy(), func(py int) {
		// The glow's own box, 45% larger than he is on each side of his width and his height.
		w, h := justyW*1.9, justyH*1.9
		y := (float64(py-room)+0.5)*k + justyH*0.45
		for x0 := range l.glow.Rect.Dx() {
			x := (float64(x0-room)+0.5)*k + justyW*0.45
			c := gradient(ellipseAt(x, y, 0.36*w, 0.63*h, 0.56*w, 0.55*h), stop{0, hexColor(0x19dfff, 0x45/255.)}, stop{0.52, rgba{}}).
				over(gradient(ellipseAt(x, y, 0.65*w, 0.40*h, 0.56*w, 0.56*h), stop{0, hexColor(0x6955ff, 0.4)}, stop{0.58, rgba{}}))
			c = filter.of(c)
			if mood == Asleep {
				c = c.times(0.55)
			}
			// A hair of noise, or so faint a light shows its steps on black.
			n := (orbHash(py*l.glow.Rect.Dx()+x0) - 0.5) / 255
			if c.a > 0 {
				c.r, c.g, c.b = c.r+n, c.g+n, c.b+n
			}
			c.a = 1
			put(l.glow, x0, py, c)
		}
	})
	rows(tall, func(py int) {
		y := (float64(py) + 0.5) * k
		for px := range px {
			x := (float64(px) + 0.5) * k
			put(l.glass, px, py, filter.of(gradient(linear(x, y, justyW, justyH, 145),
				stop{0, hexColor(0x818aff, 1)}, stop{0.48, hexColor(0x3224cd, 1)}, stop{1, hexColor(0x735afa, 1)})))
			if inside(x, y) > 6 {
				l.glass.Pix[l.glass.PixOffset(px, py)+3] = deep
			}
			put(l.core, px, py, filter.of(
				gradient(ellipseAt(x, y, 39, 0.85*justyH, 42, 0.23*justyH), stop{0, hexColor(0xacffff, 1)}, stop{0.6, hexColor(0x12dfff, 0.6)}, stop{1, rgba{}}).
					over(gradient(farthest(x, y, justyW, justyH, 90, 0.8*justyH), stop{0, hexColor(0xffcffa, 1)}, stop{0.27, hexColor(0x935aff, 1)}, stop{0.55, rgba{}})).
					over(gradient(farthest(x, y, justyW, justyH, 25, 0.35*justyH), stop{0, hexColor(0x275eff, 1)}, stop{0.58, rgba{}}))))
			cover := clamp(inside(x, y)/k+0.5, 0, 1)
			if cover == 0 {
				continue
			}
			gloss := insetShadow(x, y, 0, 1.15, 1.72, hexColor(0xffffff, 1)).
				over(insetShadow(x, y, 1.15, -1.72, 3.45, hexColor(0xffffff, 0.6))).
				over(insetShadow(x, y, -4.6, -6.32, 9.77, hexColor(0xe6eaff, 0xbb/255.))).
				over(insetShadow(x, y, 2.3, 5.17, 8.05, hexColor(0xbfcfff, 0xaa/255.))).
				over(gradient(ellipseAt(x, y, 37, 0.09*justyH, 32, 0.13*justyH), stop{0, hexColor(0xffffff, 0.6)}, stop{1, rgba{}})).
				over(gradient(linear(x, y, justyW, justyH, 125), stop{0, hexColor(0xffffff, 1/3.)}, stop{0.28, rgba{}}))
			put(l.gloss, px, py, filter.of(gloss))
			put(l.shape, px, py, rgba{cover, cover, cover, cover})
		}
	})
	return l
}

// rows does f for each of n rows, on a few cores.
func rows(n int, f func(y int)) {
	const hands = 4
	var wg sync.WaitGroup
	for h := range hands {
		wg.Go(func() {
			for y := n * h / hands; y < n*(h+1)/hands; y++ {
				f(y)
			}
		})
	}
	wg.Wait()
}

// justy is him between frames.
type justy struct {
	size   int
	layers map[Mood]*justyLayers
	outfit string
	on     Wears
	wears  *image.RGBA
	// wearsAt is where in it there is anything.
	wearsAt image.Rectangle
}

// pose is where a movement has him in this frame, in cqw and radians.
type pose struct {
	x, y, turn        float64
	coreX, coreY      float64
	coreSize, coreInk float64
	eyes              [2]eye
	lookX, lookY      float64
	blush             float64 // how red his cheeks are
	mouth             float64 // how wide it is open; shut, he has none
	dim               float64 // how much of his eyes is behind glasses
}

type eye struct {
	wide, tall, turn, sin, cos float64
	arc                        bool // shut with joy, a bow
}

// between runs 0 to 1 and back over a period, easing in and out.
func between(t, period float64) float64 { return 0.5 - 0.5*math.Cos(tau*t/period) }

func poseOf(mood Mood, t, level float64) pose {
	began, blinks, drift, beat := t, math.Mod(t, 5)/5, 5.0, 8.0
	if r, ok := rhythms[mood]; ok {
		at := math.Mod(t, r.cycle)
		blinks, drift, beat, t = 0, r.move, r.move, min(at, r.move)
		if at > r.move && r.blink > 0 {
			blinks = 0.44 + (at-r.blink)/blinkFor*0.04
		}
	}
	up := between(t, drift)
	p := pose{y: -0.06 * justyH * up, turn: 3 * up, eyes: [2]eye{{wide: 1, tall: 1}, {wide: 1, tall: 1}}}
	pulse := between(t, beat)
	p.coreSize, p.coreInk = 1+0.16*pulse, 0.62+0.38*pulse
	blink := 1.0
	if at := blinks; at > 0.44 && at < 0.48 {
		blink = 0.06 + 0.94*math.Abs(at-0.46)/0.02
	}
	switch mood {
	case Listening:
		p.turn -= 10
	case Thinking:
		k := between(t, 3.8)
		p.coreX, p.coreY, p.coreInk, p.coreSize = (-0.09+0.18*k)*justyW, (0.02-0.10*k)*justyH, 0.78+0.22*k, 1.28
		p.lookX, p.lookY = glance(math.Mod(t, 5) / 5)
	case Confused:
		p.eyes = [2]eye{{wide: 1, tall: 0.65, turn: 22}, {wide: 1, tall: 0.65, turn: -22}}
	case Nodding, Shaking:
		p.answering(mood, began)
	default:
		p.atHome(mood, began)
	}
	if mood == Listening || mood == Speaking {
		p.coreSize, p.coreInk = 0.98+level*0.32, 0.62+level*0.38
	}
	if mood == Speaking {
		p.eyes[0].tall, p.eyes[1].tall = 0.62+level*0.72, 0.62+level*0.72
	}
	for i := range p.eyes {
		p.eyes[i].tall *= blink
		p.eyes[i].sin, p.eyes[i].cos = math.Sincos(p.eyes[i].turn * math.Pi / 180)
	}
	p.turn *= math.Pi / 180
	return p
}

// glance is where he looks while he thinks: up to one side, then the other.
func glance(at float64) (x, y float64) {
	type look struct{ at, x, y float64 }
	looks := []look{{0, 0, 0}, {0.12, 0, 0}, {0.22, 5.17, -4.6}, {0.45, 5.17, -4.6}, {0.54, -3.45, -3.45}, {0.76, -3.45, -3.45}, {0.88, 0, 0}, {1, 0, 0}}
	for i := 1; i < len(looks); i++ {
		if a, b := looks[i-1], looks[i]; at <= b.at {
			k := smooth((at - a.at) / (b.at - a.at))
			return a.x + (b.x-a.x)*k, a.y + (b.y-a.y)*k
		}
	}
	return 0, 0
}

func (j *justy) draw(dst *image.RGBA, mood Mood, day time.Time, cx, cy float64, size int, t, level float64, wears Wears, eyesTo point) (on image.Rectangle) {
	if j.size != size {
		j.size, j.layers, j.outfit, j.wears = size, map[Mood]*justyLayers{}, "", nil
	}
	l := j.layers[mood.colors()]
	if l == nil {
		l = newLayers(mood.colors(), size)
		j.layers[mood.colors()] = l
	}
	if o := outfitFor(day); o != j.outfit || wears != j.on {
		j.outfit, j.on, j.wears = o, wears, dress(o, wears, size)
		if j.wears != nil {
			j.wearsAt = covered(j.wears)
		}
	}
	p, k := poseOf(mood, t, level), justyW/float64(size)
	p.lookX, p.lookY = p.lookX+eyesTo.x, p.lookY+eyesTo.y
	if wears.Shades && !wears.Umbrella {
		p.dim = 0.72
	}

	// The glow stays where he is without his turning; it is too soft to tell. It is light: it is added to
	// what is there, so words in it stay readable.
	middleX, middleY := cx+p.x/k, cy+p.y/k
	glow := l.glow.Rect.Add(image.Pt(int(middleX)-l.glow.Rect.Dx()/2, int(middleY)-l.glow.Rect.Dy()/2))
	lit := glow.Intersect(dst.Rect)
	rows(lit.Dy(), func(row int) {
		y := lit.Min.Y + row
		from := l.glow.Pix[(y-glow.Min.Y)*l.glow.Stride+(lit.Min.X-glow.Min.X)*4:]
		to := dst.Pix[dst.PixOffset(lit.Min.X, y):]
		from, to = from[:lit.Dx()*4], to[:lit.Dx()*4]
		for i, v := range from {
			if v != 0 && i&3 != 3 {
				to[i] = uint8(min(255, uint32(to[i])+uint32(v)))
			}
		}
	})

	reach := int(float64(size) * 0.72)
	top := int(float64(size) * 0.62)
	if j.wears != nil {
		top = reach + size/4
	}
	area := image.Rect(int(middleX)-reach, int(middleY)-top, int(middleX)+reach, int(middleY)+int(float64(size)*0.62)).Intersect(dst.Rect)
	sin, cos := math.Sincos(p.turn)
	const one = 1 << 16 // places in his own box are 16.16 fixed point, in its pixels
	stepX, stepY := int(cos*one), int(-sin*one)
	coreStep := one / p.coreSize
	halfW, halfH := float64(size)/2, justyH/k/2
	ink := uint32(clamp(p.coreInk, 0, 1) * 256)
	w, h := l.glass.Rect.Dx(), l.glass.Rect.Dy()
	eyes := p.eyeBox(k)
	rows(area.Dy(), func(row int) {
		py := area.Min.Y + row
		dx, dy := float64(area.Min.X)+0.5-middleX, float64(py)+0.5-middleY
		x, y := int((dx*cos+dy*sin+halfW)*one), int((-dx*sin+dy*cos+halfH)*one)
		coreX := int((dx*cos + dy*sin - p.coreX/k) * coreStep)
		coreY := int((-dx*sin + dy*cos - p.coreY/k) * coreStep)
		coreX, coreY = coreX+int(halfW*one), coreY+int(halfH*one)
		coreStepX, coreStepY := int(cos*coreStep), int(-sin*coreStep)
		line := dst.Pix[dst.PixOffset(area.Min.X, py):][:area.Dx()*4]
		for i := 0; i < len(line); i, x, y, coreX, coreY = i+4, x+stepX, y+stepY, coreX+coreStepX, coreY+coreStepY {
			out := line[i : i+4 : i+4]
			xi, yi := x>>16, y>>16
			if xi >= -1 && yi >= -1 && xi <= w && yi <= h {
				at := min(max(yi, 0), h-1)*l.glass.Stride + min(max(xi, 0), w-1)*4
				glass := l.glass.Pix[at : at+4 : at+4]
				// Well inside him everything is soft enough to take the nearest pixel; at his rim it is not.
				var gloss [4]uint32
				shape := uint32(255)
				if glass[3] == deep {
					g := l.gloss.Pix[at : at+4 : at+4]
					gloss = [4]uint32{uint32(g[0]), uint32(g[1]), uint32(g[2]), uint32(g[3])}
				} else {
					gloss = sample(l.gloss, x, y)
					shape = sample(l.shape, x, y)[3]
				}
				if shape > 0 {
					var core [4]uint32
					if cx, cy := coreX>>16, coreY>>16; cx >= 0 && cy >= 0 && cx < w && cy < h {
						c := l.core.Pix[cy*l.core.Stride+cx*4:]
						c = c[:4:4]
						core = [4]uint32{uint32(c[0]) * ink, uint32(c[1]) * ink, uint32(c[2]) * ink, uint32(c[3]) * ink >> 8}
					}
					through, clear := 256-core[3], 256-gloss[3]
					for c := range 3 {
						v := min(255, gloss[c]+((uint32(glass[c])*through+core[c])>>8*clear)>>8)
						if shape < 255 {
							v = (v*shape + uint32(out[c])*(255-shape)) / 255
						}
						out[c] = uint8(v)
					}
				}
			}
			if j.wears != nil {
				ox, oy := x+size<<15, y+size<<15
				if image.Pt(ox>>16, oy>>16).In(j.wearsAt) {
					if o := sample(j.wears, ox, oy); o[3] > 0 {
						for c := range 3 {
							out[c] = uint8(min(255, o[c]+uint32(out[c])*(255-o[3])/255))
						}
					}
				}
			}
			if xi >= eyes.Min.X && xi < eyes.Max.X && yi >= eyes.Min.Y && yi < eyes.Max.Y {
				p.eyesAt(out, float64(x)/one*k, float64(y)/one*k, k)
			}
		}
	})
	if p.blush > 0 {
		for _, side := range []float64{-1, 1} {
			x, y := side*21/k, 9/k
			cheek(dst, middleX+x*cos-y*sin, middleY+x*sin+y*cos, 7.5/k, 4.5/k, 0.75*p.blush)
		}
	}
	if p.mouth > 0 {
		x, y := p.lookX/k, (21+p.lookY)/k
		mouth(dst, middleX+x*cos-y*sin, middleY+x*sin+y*cos, (3.2+1.6*p.mouth)/k, 7.5*p.mouth/k)
	}
	return lit.Union(area).Union(drawMarks(dst, inTheAir(mood, t), cx, cy, k))
}

func mouth(dst *image.RGBA, cx, cy, rx, ry float64) {
	r := image.Rect(int(cx-rx)-1, int(cy-ry)-1, int(cx+rx)+2, int(cy+ry)+2).Intersect(dst.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			d := (ellipseAt(float64(x)+0.5, float64(y)+0.5, cx, cy, rx, max(ry, 1)) - 1) * min(rx, max(ry, 1))
			if a := clamp(0.5-d, 0, 1); a > 0 {
				blend(dst.Pix[dst.PixOffset(x, y):], inMouth, a)
			}
		}
	}
}

func cheek(dst *image.RGBA, cx, cy, rx, ry, ink float64) {
	r := image.Rect(int(cx-rx), int(cy-ry), int(cx+rx)+1, int(cy+ry)+1).Intersect(dst.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if d := ellipseAt(float64(x)+0.5, float64(y)+0.5, cx, cy, rx, ry); d < 1 {
				blend(dst.Pix[dst.PixOffset(x, y):], pink, ink*smooth((1-d)*1.8))
			}
		}
	}
}

// deep marks, in the glass's alpha, what is far enough inside him to have nothing sharp in it.
const deep = 1

const (
	eyeWide, eyeTall, eyeGap = 7.5, 0.19 * justyH, 12.0
	eyeGlow                  = 6.0 // how far the light around his eyes is still seen
)

// eyeBox is the part of his box his eyes and their light are in, in its pixels.
func (p *pose) eyeBox(k float64) image.Rectangle {
	x, y := justyW/2+p.lookX, 0.485*justyH+p.lookY
	return image.Rect(int((x-eyeGap/2-eyeWide*1.5-eyeGlow)/k), int((y-eyeTall*0.7-eyeGlow)/k),
		int((x+eyeGap/2+eyeWide*1.5+eyeGlow)/k), int((y+eyeTall*0.7+eyeGlow)/k))
}

// falloff is how strong a shadow is at d of its deviations outside its shape.
var falloff = func() (t [129]float64) {
	for i := range t {
		t[i] = 0.5 * math.Erfc((float64(i)/16-4)/math.Sqrt2)
	}
	return
}()

func shadowAt(d float64) float64 { return falloff[int(clamp(d+4, 0, 8)*16)] }

// eyesAt puts what his eyes and the light around them are at (x, y) over out.
func (p *pose) eyesAt(out []uint8, x, y, k float64) {
	if p.dim > 0 {
		was := [3]uint8{out[0], out[1], out[2]}
		defer func() {
			for c := range was {
				out[c] = uint8(float64(out[c])*(1-p.dim) + float64(was[c])*p.dim)
			}
		}()
	}
	middle := 0.485*justyH + p.lookY
	for i := range p.eyes {
		e := &p.eyes[i]
		cx := justyW/2 + p.lookX + (eyeWide+eyeGap)/2*float64(2*i-1)
		dx, dy := x-cx, y-middle
		if math.Abs(dx) > eyeWide/2+eyeGlow {
			continue
		}
		if e.turn != 0 {
			dx, dy = dx*e.cos+dy*e.sin, -dx*e.sin+dy*e.cos
		}
		if e.arc {
			// The upper half of a ring, its ends round.
			const reach, thick = 5.6, 1.45
			d := math.Abs(math.Hypot(dx, dy-2.4)-reach) - thick
			if dy > 2.4 {
				d = math.Hypot(math.Abs(dx)-reach, dy-2.4) - thick
			}
			if a := clamp(0.5-d/k, 0, 1); a > 0 {
				for c := range 3 {
					out[c] = uint8(float64(out[c])*(1-a) + 255*a)
				}
			}
			continue
		}
		w, h := eyeWide/2*e.wide, max(eyeTall/2*e.tall, 0.5)
		r := min(w, h)
		away := func(dy float64) float64 {
			qx, qy := math.Abs(dx)-w+r, math.Abs(dy)-h+r
			if qx > 0 && qy > 0 {
				return math.Sqrt(qx*qx+qy*qy) - r
			}
			return max(qx, qy) - r
		}
		d := away(dy)
		if d > eyeGlow {
			continue
		}
		if d < -k {
			out[0], out[1], out[2] = 255, 255, 255
			continue
		}
		// 0 0.57cqw 2.87cqw #172290 under 0 0 4.6cqw #fff7, the eye itself over both.
		lay := func(r, g, b, a float64) {
			if a > 0.004 {
				out[0] = uint8(float64(out[0])*(1-a) + r*a)
				out[1] = uint8(float64(out[1])*(1-a) + g*a)
				out[2] = uint8(float64(out[2])*(1-a) + b*a)
			}
		}
		lay(0x17, 0x22, 0x90, shadowAt(away(dy-0.57)/1.435))
		lay(255, 255, 255, 0.467*shadowAt(d/2.3))
		lay(255, 255, 255, clamp(0.5-d/k, 0, 1))
	}
}

// sample is m at (x, y), in 16.16 fixed point, between its four nearest pixels; nothing outside it.
func sample(m *image.RGBA, x, y int) (c [4]uint32) {
	fx, fy := x>>8-128, y>>8-128
	x0, y0 := fx>>8, fy>>8
	w, h := m.Rect.Dx(), m.Rect.Dy()
	if x0 < -1 || y0 < -1 || x0 >= w || y0 >= h {
		return
	}
	u, v := uint32(fx&255), uint32(fy&255)
	add := func(x, y int, k uint32) {
		if x < 0 || y < 0 || x >= w || y >= h || k == 0 {
			return
		}
		p := m.Pix[y*m.Stride+x*4:]
		p = p[:4:4]
		if p[3] == 0 {
			return
		}
		c[0] += uint32(p[0]) * k
		c[1] += uint32(p[1]) * k
		c[2] += uint32(p[2]) * k
		c[3] += uint32(p[3]) * k
	}
	add(x0, y0, (256-u)*(256-v))
	add(x0+1, y0, u*(256-v))
	add(x0, y0+1, (256-u)*v)
	add(x0+1, y0+1, u*v)
	for i := range c {
		c[i] >>= 16
	}
	return
}

// covered is the part of m that is not transparent.
func covered(m *image.RGBA) image.Rectangle {
	var r image.Rectangle
	for y := range m.Rect.Dy() {
		for x := range m.Rect.Dx() {
			if m.Pix[y*m.Stride+x*4+3] > 0 {
				r = r.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return r.Inset(-1)
}

// loadOutfit is an outfit at his size, with half his width of room on every side; nil for none.
func loadOutfit(name string, size int) *image.RGBA {
	b, err := outfitFiles.ReadFile("assets/outfits/" + name + ".png")
	if err != nil {
		return nil
	}
	src, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	full := image.NewRGBA(src.Bounds())
	draw.Draw(full, full.Rect, src, src.Bounds().Min, draw.Src)
	return shrink(full, image.Rect(0, 0, size*2, size*2*full.Rect.Dy()/full.Rect.Dx()))
}

// easter is Easter Sunday (Meeus, Jones and Butcher).
func easter(year int) time.Time {
	a, b, c := year%19, year/100, year%100
	d := (19*a + b - b/4 - (b-(b+8)/25+1)/3 + 15) % 30
	e := (32 + 2*(b%4) + 2*(c/4) - d - c%4 + 700) % 7
	m := (a + 11*d + 22*e) / 451
	n := d + e - 7*m + 114
	return time.Date(year, time.Month(n/31), n%31+1, 0, 0, 0, 0, time.UTC)
}

// outfitFor is what he wears on a day, as in the web app: holidays first, else something for the season.
func outfitFor(t time.Time) string {
	year, month, day := t.Date()
	switch {
	case month == time.December && day == 31, month == time.January && day == 1:
		return "party"
	case month == time.December && day <= 26:
		return "santa"
	case month == time.October && day >= 24:
		return "witch"
	}
	days := int(time.Date(year, month, day, 0, 0, 0, 0, time.UTC).Sub(easter(year)).Hours() / 24)
	if days >= -7 && days <= 1 {
		return "bunny"
	}
	switch month {
	case time.March, time.April, time.May:
		return "flowers"
	case time.June, time.July, time.August:
		return "strawhat"
	case time.September, time.October, time.November:
		return "scarf"
	}
	return "beanie"
}
