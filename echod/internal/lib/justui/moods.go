package justui

import (
	"image"
	"image/color"
	"math"
	"time"
)

// home is whether a mood is one of those with nobody talking to him, on the page with the clock.
func (m Mood) home() bool {
	switch m {
	case Listening, Thinking, Speaking, Confused, Nodding, Shaking:
		return false
	}
	return true
}

// orb is the mood the orb shows for m: it has no face to be tired or glad with.
func (m Mood) orb() Mood {
	if m == Asleep || !m.home() {
		return m
	}
	return Resting
}

// colors is the mood whose colors he has in m. Worked out once, they take 2 MB, so moods share them.
func (m Mood) colors() Mood {
	switch m {
	case Loved, Dancing:
		return Loved
	case Peeking, Worried, Stormy, Yawning:
		return Asleep
	case Listening, Thinking, Speaking, Confused, Asleep:
		return m
	}
	return Resting
}

// rhythm is how he moves in a mood that lasts: for move seconds of every cycle, and still in between but for
// a blink at blink. Drawing him takes most of what the screen costs a Show 8, all day long.
type rhythm struct{ cycle, move, blink float64 }

var rhythms = map[Mood]rhythm{
	Resting: {20, 5, 12}, Asleep: {45, 9, 0}, Drowsy: {12, 5, 0}, Worried: {20, 5, 12}, Dancing: {15, 9, 0}, Cold: {18, 3, 10},
	Rainy: {16, 6, 11}, Stormy: {14, 6, 10}, Sunny: {20, 6, 12},
}

const blinkFor = 0.2

// restsFor is how long he is still from t on, in seconds; 0 in a mood that never is.
func restsFor(mood Mood, t float64) float64 {
	r, ok := rhythms[mood]
	if !ok {
		return 0
	}
	switch at := math.Mod(t, r.cycle); {
	case at < r.move:
		return 0
	case r.blink > 0 && at < r.blink:
		return r.blink - at
	case r.blink > 0 && at <= r.blink+blinkFor+0.1: // one more, with his eyes open again
		return 0
	default:
		return r.cycle - at
	}
}

// frameFor is how long a frame of a moving mood lasts.
func frameFor(m Mood) time.Duration {
	switch m {
	case Resting, Asleep, Drowsy, Worried, Dancing, Rainy, Sunny:
		return 100 * time.Millisecond
	}
	return 50 * time.Millisecond
}

// swell goes from 0 to 1, stays, and is back at 0 after length, ends each way.
func swell(t, length, ends float64) float64 { return smooth(t/ends) * smooth((length-t)/ends) }

// atHome is where his moods with nobody talking have him, over what every mood does (poseOf).
func (p *pose) atHome(mood Mood, t float64) {
	both := func(wide, tall float64) { p.eyes = [2]eye{{wide: wide, tall: tall}, {wide: wide, tall: tall}} }
	arcs := func() { p.eyes = [2]eye{{wide: 1, tall: 1, arc: true}, {wide: 1, tall: 1, arc: true}} }
	r := rhythms[mood]
	round, at := int(t/max(r.cycle, 1)), t
	if r.cycle > 0 {
		at = min(math.Mod(t, r.cycle), r.move)
	}
	switch mood {
	case Resting:
		switch round % 3 {
		case 1: // looks around
			p.lookX, p.lookY = glance(at / r.move)
		case 2: // wonders
			k := swell(at, r.move, 1)
			p.turn += 9 * k
			p.eyes[0].tall, p.eyes[1].tall = 1+0.16*k, 1-0.26*k
		}
	case Drowsy:
		// His head sinks, his eyes with it, and he starts up.
		sink := smooth(at/3.4) * (1 - smooth((at-3.9)/0.35))
		both(1, 0.55-0.45*sink)
		p.y, p.turn = 4.5*sink, 8*sink
		p.lookY = 2.5 * sink
	case Asleep:
		both(1, 0.13)
		p.y = 2.5 * (1 - between(at, r.move/2)*0.8)
	case Peeking:
		k := swell(t, 3, 0.3)
		p.y = 2.5
		p.eyes = [2]eye{{wide: 1, tall: 0.13}, {wide: 1, tall: 0.13 + 0.62*k}}
		p.lookX = 4 * k * math.Sin(tau*t/2.4)
	case Waking:
		open := smooth((t - 0.2) / 0.35)
		both(1, 0.13+1.07*open-0.2*smooth((t-1)/0.5))
		if t > 0.75 && t < 0.95 {
			both(1, 0.1)
		}
		p.y = -7 * swell(t, 1.8, 0.6)
	case Happy:
		arcs()
		fade := 1 - smooth((t-1.4)/0.9)
		p.y, p.turn = -8*math.Abs(math.Sin(tau*t/1.2))*fade, 6*math.Sin(tau*t/1.2)*fade
	case Loved:
		arcs()
		p.blush = swell(t, 3.5, 0.5)
		p.turn, p.y = 8*math.Sin(tau*t/1.75)*p.blush, -2*p.blush
	case Curious:
		k := swell(t, 3, 0.35)
		p.turn += 9 * k
		p.eyes[0], p.eyes[1] = eye{wide: 1 + 0.08*k, tall: 1 + 0.16*k}, eye{wide: 1, tall: 1 - 0.26*k}
		p.lookX = 5 * k * math.Sin(tau*t/3)
	case Excited:
		both(1.08, 1.18)
		p.y, p.turn = -6*math.Abs(math.Sin(tau*t/0.9)), 0
	case Dancing:
		arcs()
		k := swell(at, r.move, 0.8)
		p.turn = 9 * k * math.Sin(tau*at/1.2)
		p.x, p.y = 3*k*math.Sin(tau*at/1.2), -5*k*math.Abs(math.Sin(tau*at/1.2))
	case Worried:
		for i, side := range []float64{-1, 1} {
			p.eyes[i].turn, p.eyes[i].tall = 14*side, 0.72
		}
		p.lookX, p.lookY = 4*math.Sin(tau*at/r.move), 2.5
	case Cold:
		k := swell(at, r.move, 0.4)
		p.x, p.turn = 1.3*k*math.Sin(tau*at*7.3), 1.2*k*math.Sin(tau*at*5.9)
		p.eyes[0].tall, p.eyes[1].tall = 1-0.45*k, 1-0.45*k
	case Rainy:
		// Under his umbrella, he looks up at the rain and to its sides.
		k := swell(at, r.move, 0.8)
		p.turn = 3 * k * math.Sin(tau*at/3)
		p.lookX, p.lookY = 5*k*math.Sin(tau*at/r.move), -4*k
	case Stormy:
		k := swell(at, r.move, 0.4)
		p.x = 1.5 * k * math.Sin(tau*at*8.1)
		p.y, p.turn = 3, 0
		both(1.12, 1.2)
		p.lookX, p.lookY = 5*k*math.Sin(tau*at/2.2), -2.5
		if at > 1.1 && at < 1.7 || at > 3.6 && at < 4.1 { // it flashes, and he does not want to know
			for i, side := range []float64{-1, 1} {
				p.eyes[i] = eye{wide: 1.1, tall: 0.32, turn: -16 * side}
			}
		}
	case Sunny:
		k := swell(at, r.move, 1)
		p.turn, p.x = 5*k*math.Sin(tau*at/3), 1.5*k*math.Sin(tau*at/3)
		p.lookY = -2 * k
	case Yawning:
		k := swell(t, 2.8, 0.7)
		p.mouth = k
		p.y, p.turn = -3*k, -6*k
		both(1, 1-0.86*k)
	case Sneezing:
		// Up, up, and out with it.
		up := smooth(t/1.1) * (1 - smooth((t-1.15)/0.12))
		out := swell(t-1.15, 0.9, 0.12)
		if t < 1.15 {
			out = 0
		}
		p.y, p.turn = -6*up+7*out, -7*up+9*out
		p.mouth = 0.45*up + 0.7*out
		both(1, 1-0.6*up)
		if out > 0 {
			for i, side := range []float64{-1, 1} {
				p.eyes[i] = eye{wide: 1.1, tall: 1 - 0.75*out, turn: 18 * side * out}
			}
		}
	case Waving:
		arcs()
		k := swell(t, 2.6, 0.4)
		p.turn, p.x = -6*k, -2*k
	case Looking:
		k := swell(t, 3.4, 0.4)
		p.lookX, p.turn, p.x = 7*k*math.Sin(tau*t/3.4), 7*k*math.Sin(tau*t/3.4), 3*k*math.Sin(tau*t/3.4)
		p.lookY = -1.5 * k
	case Festive:
		arcs()
		k := swell(t, 4, 0.5)
		p.y, p.turn = -7*k*math.Abs(math.Sin(tau*t/1.3)), 5*k*math.Sin(tau*t/1.3)
	}
}

// answering is him nodding or shaking his head at what became of a wish.
func (p *pose) answering(mood Mood, t float64) {
	k := swell(t, 1.4, 0.2)
	if mood == Nodding {
		p.eyes = [2]eye{{wide: 1, tall: 1, arc: true}, {wide: 1, tall: 1, arc: true}}
		dip := k * math.Abs(math.Sin(tau*t/1.4))
		p.y, p.lookY = p.y+7*dip, 6*dip
		return
	}
	side := k * math.Sin(tau*t/0.7)
	p.x, p.lookX, p.turn = 4*side, 7*side, 3*side
	for i, way := range []float64{-1, 1} {
		p.eyes[i].turn, p.eyes[i].tall = 14*way*k, 1-0.3*k
	}
}

// mark is a small thing in the air beside him.
type mark struct {
	shape      func(x, y float64) float64 // how far (x, y) is outside it, in its own size
	x, y, size float64                    // from his middle, in hundredths of his width
	ink        float64
	c          color.RGBA
}

func segment(x, y, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	k := clamp(((x-ax)*dx+(y-ay)*dy)/(dx*dx+dy*dy), 0, 1)
	return math.Hypot(x-ax-k*dx, y-ay-k*dy)
}

func shapeZ(x, y float64) float64 {
	return min(segment(x, y, -0.7, -0.8, 0.7, -0.8), segment(x, y, 0.7, -0.8, -0.7, 0.8), segment(x, y, -0.7, 0.8, 0.7, 0.8)) - 0.16
}

func shapeHeart(x, y float64) float64 {
	x, y = math.Abs(x), y+0.15
	lobe := math.Hypot(x-0.47, y+0.3) - 0.53
	// The point below: between the line from the lobe's side to the tip and the middle.
	if tip := (x*0.76 + y*0.65) - 0.62; y > -0.25 {
		return min(lobe, max(tip, x-0.93))
	}
	return lobe
}

func shapeNote(x, y float64) float64 {
	head := (math.Hypot((x+0.25)/1.25, y-0.7) - 0.3)
	return min(head, segment(x, y, 0.08, 0.65, 0.08, -0.9)-0.08, segment(x, y, 0.08, -0.9, 0.6, -0.45)-0.12)
}

func shapeFlake(x, y float64) float64 {
	return min(segment(x, y, 0, -0.9, 0, 0.9), segment(x, y, -0.78, -0.45, 0.78, 0.45), segment(x, y, -0.78, 0.45, 0.78, -0.45)) - 0.1
}

var (
	pink    = color.RGBA{255, 127, 176, 255}
	inMouth = color.RGBA{24, 18, 92, 255}
	pale    = color.RGBA{182, 214, 255, 255}
	marks   = map[Mood]struct {
		shape              func(x, y float64) float64
		c                  color.RGBA
		n                  int
		each, life, length float64 // seconds between two, one's life, and all of it
		size               float64
	}{
		Asleep:  {shapeZ, pale, 3, 1.6, 4.4, 9, 6},
		Loved:   {shapeHeart, pink, 5, 0.45, 1.6, 3.5, 6},
		Dancing: {shapeNote, pale, 5, 1.4, 2.4, 9, 7},
		Cold:    {shapeFlake, color.RGBA{225, 240, 255, 255}, 4, 0.35, 1.8, 3, 4.5},
	}
)

func shapeDrop(x, y float64) float64 {
	return min(math.Hypot(x, y-0.4)-0.42, segment(x, y, 0, 0.3, 0, -0.8)-0.42*clamp((y+0.9)/1.3, 0, 1))
}

func shapeBolt(x, y float64) float64 {
	return min(segment(x, y, 0.35, -1, -0.3, 0.1), segment(x, y, -0.3, 0.1, 0.3, 0.02), segment(x, y, 0.3, 0.02, -0.3, 1)) - 0.17
}

func shapeRound(x, y float64) float64 { return math.Hypot(x, y) - 1 }

func shapeShred(x, y float64) float64 { return max(math.Abs(x)-0.45, math.Abs(y)-0.8) }

func shapeStar(x, y float64) float64 {
	x, y = math.Abs(x), math.Abs(y)
	return (math.Sqrt(x) + math.Sqrt(y) - 1) * 0.6
}

var shreds = []color.RGBA{{255, 127, 176, 255}, {255, 208, 92, 255}, {110, 214, 255, 255}, {150, 236, 160, 255}, {186, 150, 255, 255}}

// around is what is beside him in the moods whose marks do not simply rise.
func around(mood Mood, t float64) (out []mark) {
	each := func(n int, wait, life float64, f func(i int, k float64) mark) {
		for i := range n {
			if k := (t - float64(i)*wait) / life; k > 0 && k < 1 {
				m := f(i, k)
				m.ink *= swell(k, 1, 0.15)
				out = append(out, m)
			}
		}
	}
	switch mood {
	case Rainy, Stormy:
		each(26, 0.19, 1.0, func(i int, k float64) mark {
			side := float64(1 - i%2*2)
			return mark{shape: shapeDrop, c: color.RGBA{128, 178, 255, 255}, ink: 0.9, size: 3.6, x: side * (52 + 17*orbHash(i)), y: -44 + 92*k}
		})
		if mood == Stormy {
			for i, at := range []float64{1.0, 3.5} {
				if d := t - at; d > 0 && d < 0.7 {
					flash := 1 - smooth((d-0.35)/0.35)
					if d > 0.12 && d < 0.2 {
						flash = 0.2
					}
					out = append(out, mark{shape: shapeBolt, c: color.RGBA{255, 224, 110, 255}, ink: flash, size: 17, x: float64(1-2*i) * 72, y: -52})
				}
			}
		}
	case Sunny:
		each(4, 1.1, 1.6, func(i int, k float64) mark {
			return mark{shape: shapeStar, c: color.RGBA{255, 226, 130, 255}, ink: 1, size: 7 * swell(k, 1, 0.5),
				x: float64(1-i%2*2) * (54 + 9*orbHash(i+3)), y: -34 + 34*orbHash(i+9)}
		})
	case Sneezing:
		if t -= 1.15; t > 0 {
			each(7, 0.02, 0.8, func(i int, k float64) mark {
				way := (orbHash(i+5) - 0.5) * 1.5
				return mark{shape: shapeRound, c: color.RGBA{214, 230, 255, 255}, ink: 0.7 * (1 - k), size: 2 + 3*k,
					x: math.Sin(way) * (22 + 42*smooth(k)), y: 26 + math.Cos(way)*30*smooth(k)}
			})
		}
	case Waving:
		k := swell(t, 2.6, 0.35)
		swing := 0.45 * math.Sin(tau*t/0.65) * k
		x, y := 55+15*math.Sin(0.5+swing), -2-22*k*math.Cos(swing)
		out = append(out, mark{shape: shapeRound, c: color.RGBA{190, 198, 255, 255}, ink: k, size: 9.2, x: x, y: y},
			mark{shape: shapeRound, c: color.RGBA{96, 92, 240, 255}, ink: k, size: 7.8, x: x, y: y},
			mark{shape: shapeRound, c: color.RGBA{176, 196, 255, 255}, ink: 0.75 * k, size: 2.6, x: x - 2.6, y: y - 3})
	case Festive:
		each(34, 0.07, 1.6, func(i int, k float64) mark {
			return mark{shape: shapeShred, c: shreds[i%len(shreds)], ink: 1, size: 2.6 + 1.6*orbHash(i+1),
				x: 136*(orbHash(i)-0.5) + 6*math.Sin(tau*k+float64(i)), y: -86 + 130*k}
		})
	}
	return out
}

// inTheAir is what is beside him at t. Nothing is left of it while he is still.
func inTheAir(mood Mood, t float64) []mark {
	if r := rhythms[mood]; r.cycle > 0 && math.Mod(t, r.cycle) < r.move {
		if out := around(mood, math.Mod(t, r.cycle)); out != nil {
			return out
		}
	} else if out := around(mood, t); r.cycle == 0 && out != nil {
		return out
	}
	m, ok := marks[mood]
	if !ok {
		return nil
	}
	if r := rhythms[mood]; r.cycle > 0 {
		if t = math.Mod(t, r.cycle); t >= r.move {
			return nil
		}
	}
	var out []mark
	for i := range m.n {
		k := (t - float64(i)*m.each) / m.life
		if k <= 0 || k >= 1 {
			continue
		}
		side := 1.0
		if mood != Asleep && i%2 == 1 {
			side = -1
		}
		out = append(out, mark{shape: m.shape, c: m.c, ink: swell(k, 1, 0.3), size: m.size * (0.7 + 0.5*k),
			x: side * (53 + 8*k + 3*math.Sin(tau*(k+float64(i)*0.37))), y: -26 - 34*k + 5*float64(i%3)})
	}
	return out
}

// drawMarks puts them on dst around (cx, cy), k of his hundredths to a pixel, and returns where.
func drawMarks(dst *image.RGBA, all []mark, cx, cy, k float64) (on image.Rectangle) {
	for _, m := range all {
		x0, y0, size := cx+m.x/k, cy+m.y/k, m.size/k
		r := image.Rect(int(x0-size*1.3)-1, int(y0-size*1.3)-1, int(x0+size*1.3)+2, int(y0+size*1.3)+2).Intersect(dst.Rect)
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				d := m.shape((float64(x)+0.5-x0)/size, (float64(y)+0.5-y0)/size) * size
				if a := clamp(0.5-d, 0, 1) * m.ink; a > 0.004 {
					blend(dst.Pix[dst.PixOffset(x, y):], m.c, a)
				}
			}
		}
		on = on.Union(r)
	}
	return on
}
