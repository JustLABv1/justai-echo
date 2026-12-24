package justui

import (
	"image"
	"image/color"
	"math"
)

// The orb of JustAI's web app (services/frontend/components/panelui/thinking-orbs): a swarm of dots that
// takes a body for each state and moves between them. Only the bodies a voice device needs are here.

const (
	orbPoints = 460
	orbMorph  = 0.95 // seconds from one body to the next
	golden    = math.Pi * (3 - 2.23606797749979)
	tau       = 2 * math.Pi
)

type orbPoint struct{ x, y, z, ink, size float64 }

func clamp(v, low, high float64) float64 { return min(high, max(low, v)) }

func smooth(v float64) float64 {
	x := clamp(v, 0, 1)
	return x * x * (3 - 2*x)
}

// orbHash is a fixed number from 0 to 1 for each dot, so nothing about the swarm is random.
func orbHash(i int) float64 {
	x := math.Sin(float64(i)*127.1+11.7) * 43758.5453
	return x - math.Floor(x)
}

func turned(x, y, z, turn, tip, ink, size float64) orbPoint {
	sinT, cosT := math.Sincos(turn)
	x1, z1 := x*cosT+z*sinT, -x*sinT+z*cosT
	sinP, cosP := math.Sincos(tip)
	return orbPoint{x1, y*cosP - z1*sinP, y*sinP + z1*cosP, ink, size}
}

func onSphere(i, n int) (x, y, z float64) {
	y = 1 - 2*(float64(i)+0.5)/float64(n)
	r := math.Sqrt(max(0, 1-y*y))
	s, c := math.Sincos(float64(i) * golden)
	return c * r, y, s * r
}

func orbIdle(i, n int, t, _ float64) orbPoint {
	r := math.Sqrt((float64(i)+0.5)/float64(n)) * 0.96
	s, c := math.Sincos(float64(i)*golden + t*0.16)
	swell := math.Sin(r*5.2 - t*1.5)
	return turned(c*r, swell*0.1, s*r, 0, -1.02, 0.42+swell*0.26, 0.95+swell*0.2)
}

func orbThinking(i, n int, t, _ float64) orbPoint {
	x, y, z := onSphere(i, n)
	lift := (math.Sin(x*2.7+t*1.7) + math.Sin(y*3.1-t*1.35+1.2) + math.Sin(z*2.3+t*1.1+x*1.6)) * 0.5
	r := 0.8 + lift*0.13
	return turned(x*r, y*r, z*r, t*0.55, 0.32, 0.5+lift*0.32, 1+lift*0.3)
}

// orbSpeaking is the thinking body, quicker and as large as the voice is loud.
func orbSpeaking(i, n int, t, level float64) orbPoint {
	p := orbThinking(i, n, t*1.5, 0)
	k := 0.92 + level*0.2
	p.x, p.y, p.z = p.x*k, p.y*k, p.z*k
	p.ink += level * 0.25
	return p
}

func orbListening(i, n int, t, level float64) orbPoint {
	const rings = 9
	ring := i % rings
	perRing := max(1, (n+rings-1)/rings)
	along := float64(i/rings) / float64(perRing)
	k := float64(ring) / (rings - 1)
	shape := math.Sin(math.Pi * (0.12 + k*0.76))
	beat := 0.5 + 0.5*math.Sin(t*7.3+float64(ring)*1.9)*math.Cos(t*4.1-float64(ring)*0.8)
	loud := level * (0.35 + 0.65*beat)
	r := shape * (0.4 + 0.52*loud)
	way := 1.0
	if ring%2 == 1 {
		way = -1
	}
	s, c := math.Sincos(along*tau + t*(0.5+float64(ring)*0.05)*way)
	return turned(s*r, 0.78-k*1.56, c*r, 0, 0.42, 0.35+loud*0.65, 0.9+loud*0.5)
}

func orbError(i, n int, t, _ float64) orbPoint {
	shake := math.Sin(t*26) * 0.09 * math.Exp(-t*3.2)
	if i%4 == 0 {
		const wide = 3
		rows := ((n+3)/4 + wide - 1) / wide
		row, col := i/4/wide, i/4%wide
		u := float64(row) / float64(max(1, rows-1))
		across := float64(col-1) / 1.5
		x, y := across*0.12, 0.36+(u-0.8)/0.2*0.16
		if u < 0.8 {
			x, y = across*(0.15-u/0.8*0.045), -0.56+u/0.8*0.74
		}
		return orbPoint{x + shake, y, 0.4, 1, 1.05}
	}
	x, y, z := onSphere(i, n)
	d := 0.84 + math.Sin(t*1.3+orbHash(i)*tau)*0.1
	return turned(x*d+shake*0.5, y*d, z*d, t*0.18, 0.3, 0.28, 0.85)
}

var orbBodies = map[Mood]func(i, n int, t, level float64) orbPoint{
	Resting: orbIdle, Asleep: orbIdle, Listening: orbListening, Thinking: orbThinking, Speaking: orbSpeaking, Confused: orbError,
}

// orb is the swarm between frames.
type orb struct {
	mood         Mood
	since        float64
	moving       bool
	points, from [orbPoints]orbPoint
	drawn        bool
}

func (o *orb) step(mood Mood, now, level float64) {
	if !o.drawn {
		o.mood, o.since, o.drawn = mood, now-2, true
	}
	if mood != o.mood {
		o.from, o.mood, o.since, o.moving = o.points, mood, now, true
	}
	t, body := now-o.since, orbBodies[mood]
	for i := range o.points {
		o.points[i] = body(i, orbPoints, t, level)
	}
	if !o.moving || t >= orbMorph {
		o.moving = false
		return
	}
	for i := range o.points {
		delay := orbHash(i+3) * 0.32
		e := smooth((t/orbMorph - delay) / (1 - delay))
		way := math.Sin(e * math.Pi)
		turn := way * 0.55
		if orbHash(i+71) <= 0.5 {
			turn = -turn
		}
		a, b := o.from[i], o.points[i]
		mix := func(p, q float64) float64 { return p + (q-p)*e }
		s, c := math.Sincos(turn)
		x, z, out := mix(a.x, b.x), mix(a.z, b.z), 1+way*0.1
		o.points[i] = orbPoint{(x*c + z*s) * out, mix(a.y, b.y) * out, (-x*s + z*c) * out, mix(a.ink, b.ink), mix(a.size, b.size)}
	}
}

// draw puts the swarm on dst, which is black under it, size pixels across around (cx, cy).
// draw returns the part of dst it drew on.
func (o *orb) draw(dst *image.RGBA, cx, cy, size float64) (on image.Rectangle) {
	radius, fade := size/2*0.95, 1.0
	if o.mood == Asleep {
		fade = 0.4
	}
	for _, p := range o.points {
		near := 0.55 + 0.45*(p.z+1)/2
		ink := clamp(p.ink*near*1.25+0.12, 0, 1) * fade
		c := orbInk(clamp((p.y+p.x*0.6+1.4)/2.8, 0, 1))
		if o.mood == Confused {
			c = color.RGBA{255, 82, 72, 255}
		}
		x, y, r := cx+p.x*radius, cy+p.y*radius, max(0.6, size*0.0088*p.size*near)
		dot(dst, x, y, r, c, ink)
		on = on.Union(image.Rect(int(x-r)-2, int(y-r)-2, int(x+r)+3, int(y+r)+3))
	}
	return on.Intersect(dst.Rect)
}

// orbInk runs from JustAI's violet at the top to its light blue at the foot.
func orbInk(k float64) color.RGBA { return hsl(262-72*k, 0.95, 0.68) }

func hsl(h, s, l float64) color.RGBA {
	a := s * min(l, 1-l)
	f := func(n float64) uint8 {
		k := math.Mod(n+h/30, 12)
		return uint8(math.Round(255 * (l - a*max(-1, min(k-3, 9-k, 1)))))
	}
	return color.RGBA{f(0), f(8), f(4), 255}
}

// dot is a round dot with soft edges.
func dot(dst *image.RGBA, cx, cy, r float64, c color.RGBA, alpha float64) {
	b := image.Rect(int(cx-r-1), int(cy-r-1), int(cx+r+2), int(cy+r+2)).Intersect(dst.Rect)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			cover := clamp(r+0.5-math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy), 0, 1) * alpha
			if cover > 0 {
				blend(dst.Pix[dst.PixOffset(x, y):], c, cover)
			}
		}
	}
}

func blend(p []uint8, c color.RGBA, a float64) {
	k := uint32(a*256 + 0.5)
	p[0] = uint8((uint32(p[0])*(256-k) + uint32(c.R)*k) >> 8)
	p[1] = uint8((uint32(p[1])*(256-k) + uint32(c.G)*k) >> 8)
	p[2] = uint8((uint32(p[2])*(256-k) + uint32(c.B)*k) >> 8)
	p[3] = 255
}
