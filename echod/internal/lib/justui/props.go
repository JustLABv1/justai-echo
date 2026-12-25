package justui

import (
	"image"
	"image/draw"
	"math"
)

// Wears is what he has on or beside him for what goes on, besides the hat of the season.
type Wears struct {
	Umbrella   bool // it rains
	Shades     bool // the sun shines
	ChefHat    bool // a recipe is open
	Headphones bool // music plays
	EggTimer   bool // a timer runs
	Birthday   bool // it is somebody's
}

// wearing is what of it he has on in his mood: asleep he has put it down.
func (v View) wearing() Wears {
	w := v.Wears
	if v.Mood == Asleep || v.Mood == Peeking || v.Mood == Drowsy {
		w.Umbrella, w.Shades, w.Headphones = false, false, false
	}
	return w
}

// dress is all he wears at a size, as one picture with half his width of room on every side: the same shape
// as an outfit's own (loadOutfit). nil for nothing.
func dress(outfit string, w Wears, size int) *image.RGBA {
	if w.Birthday {
		outfit = "party"
	}
	hat := loadOutfit(outfit, size)
	if w == (Wears{}) {
		return hat
	}
	l := layer{image.NewRGBA(image.Rect(0, 0, size*2, size*2*772/800)), size}
	if w.Headphones {
		l.headphones()
	}
	switch {
	case w.ChefHat:
		l.chefHat()
	case w.Umbrella:
		l.umbrella()
	case hat != nil:
		draw.Draw(l.m, l.m.Rect, hat, image.Point{}, draw.Over)
	}
	if w.Shades && !w.Umbrella {
		l.shades()
	}
	if w.EggTimer {
		l.eggTimer()
	}
	if w.Birthday {
		l.cake()
	}
	return l.m
}

// layer is a picture things are drawn on around his middle, in hundredths of his width.
type layer struct {
	m    *image.RGBA
	size int
}

// paint fills a shape: how far a place is outside it, and its color there. box is where to look.
func (l layer) paint(x0, y0, x1, y1 float64, shape func(x, y float64) float64, c func(x, y float64) rgba) {
	k, cx, cy := justyW/float64(l.size), float64(l.m.Rect.Dx())/2, float64(l.m.Rect.Dy())/2
	r := image.Rect(int(cx+x0/k)-1, int(cy+y0/k)-1, int(cx+x1/k)+2, int(cy+y1/k)+2).Intersect(l.m.Rect)
	rows(max(0, r.Dy()), func(row int) {
		py := r.Min.Y + row
		y := (float64(py) + 0.5 - cy) * k
		for px := r.Min.X; px < r.Max.X; px++ {
			x := (float64(px) + 0.5 - cx) * k
			a := clamp(0.5-shape(x, y)/k, 0, 1)
			if a == 0 {
				continue
			}
			p := l.m.Pix[l.m.PixOffset(px, py):]
			under := rgba{float64(p[0]) / 255, float64(p[1]) / 255, float64(p[2]) / 255, float64(p[3]) / 255}
			put(l.m, px, py, c(x, y).times(a).over(under))
		}
	})
}

func flat(v uint32) func(x, y float64) rgba {
	c := hexColor(v, 1)
	return func(x, y float64) rgba { return c }
}

// fade is one color above another, from y0 to y1.
func fade(y0, y1 float64, a, b uint32) func(x, y float64) rgba {
	from, to := hexColor(a, 1), hexColor(b, 1)
	return func(_, y float64) rgba { return gradient((y-y0)/(y1-y0), stop{0, from}, stop{1, to}) }
}

func box(cx, cy, hw, hh, r float64) func(x, y float64) float64 {
	return func(x, y float64) float64 {
		qx, qy := math.Abs(x-cx)-hw+r, math.Abs(y-cy)-hh+r
		return math.Hypot(max(qx, 0), max(qy, 0)) + min(max(qx, qy), 0) - r
	}
}

func disc(cx, cy, r float64) func(x, y float64) float64 {
	return func(x, y float64) float64 { return math.Hypot(x-cx, y-cy) - r }
}

func oval(cx, cy, rx, ry float64) func(x, y float64) float64 {
	return func(x, y float64) float64 { return (ellipseAt(x, y, cx, cy, rx, ry) - 1) * min(rx, ry) }
}

func either(all ...func(x, y float64) float64) func(x, y float64) float64 {
	return func(x, y float64) float64 {
		d := math.Inf(1)
		for _, f := range all {
			d = min(d, f(x, y))
		}
		return d
	}
}

func (l layer) headphones() {
	band := func(x, y float64) float64 {
		if y > 0 {
			return max(math.Abs(math.Abs(x)-52), y-2) - 2.8
		}
		return math.Abs(math.Hypot(x, y)-52) - 2.8
	}
	l.paint(-58, -58, 58, 6, band, fade(-56, 0, 0x5a6386, 0x262b40))
	for _, side := range []float64{-1, 1} {
		l.paint(side*46-6, -20, side*46+6, 20, box(side*46, 0, 5, 16, 5), flat(0x1b1f30))
		l.paint(side*53-9, -20, side*53+9, 20, box(side*53, 0, 7, 17, 6.5), fade(-17, 17, 0x86a6ff, 0x3d5be6))
	}
}

func (l layer) shades() {
	const y0, gap = -1.4, 13.2
	arms := either(box(-32, y0-5, 14, 1.4, 1.2), box(32, y0-5, 14, 1.4, 1.2), box(0, y0-5, 4, 1.6, 1.4))
	l.paint(-48, -12, 48, 4, arms, flat(0x141826))
	for _, side := range []float64{-1, 1} {
		cx := side * gap
		l.paint(cx-15, y0-15, cx+15, y0+15, box(cx, y0, 12.6, 13, 7), flat(0x141826))
		l.paint(cx-15, y0-15, cx+15, y0+15, box(cx, y0, 10.8, 11.2, 5.6), func(x, y float64) rgba {
			c := gradient((y-y0+10)/20, stop{0, hexColor(0x1c2340, 1)}, stop{1, hexColor(0x47569c, 1)})
			if at := (x - cx) + (y-y0)*0.6; at > -5 && at < -1.6 || at > 0 && at < 1.4 {
				c = hexColor(0xffffff, 0.28).over(c)
			}
			return c
		})
	}
}

func (l layer) chefHat() {
	puffs := either(disc(-20, -67, 14), disc(0, -74, 17), disc(20, -67, 14), box(0, -58, 25, 11, 6))
	l.paint(-36, -94, 36, -44, puffs, func(x, y float64) rgba {
		c := gradient((y+90)/44, stop{0, hexColor(0xffffff, 1)}, stop{1, hexColor(0xc9d0e6, 1)})
		if y > -66 && math.Abs(math.Mod(math.Abs(x), 10)-5) < 0.5 {
			c = hexColor(0x8a93b5, 0.5).over(c)
		}
		return c
	})
	l.paint(-32, -56, 32, -36, box(0, -45, 27, 7, 3.5), fade(-52, -38, 0xffffff, 0xdfe4f3))
}

func (l layer) umbrella() {
	const cx, base, rx, ry = 0.0, -53.0, 61.0, 35.0
	// The stick goes down behind him.
	l.paint(cx-3, base-10, cx+3, -30, func(x, y float64) float64 {
		return max(math.Abs(x-cx)-1.3, inside(x+justyW/2, y+justyH/2)+0.5)
	}, flat(0xc9d0e6))
	angle := func(x, y float64) float64 {
		across := rx * math.Sqrt(max(0.02, 1-math.Pow(min(0, y-base)/ry, 2)))
		return math.Asin(clamp((x-cx)/across, -1, 1))
	}
	top := oval(cx, base, rx, ry)
	l.paint(cx-rx-2, base-ry-2, cx+rx+2, base+3, func(x, y float64) float64 {
		return max(top(x, y), y-base+5*math.Abs(math.Cos(3*angle(x, y))))
	}, func(x, y float64) rgba {
		c := hexColor(0x4f7cff, 1)
		if int(math.Floor((angle(x, y)+math.Pi/2)/(math.Pi/6)))%2 == 0 {
			c = hexColor(0xeef2ff, 1)
		}
		shade := clamp((y-base+ry)/ry, 0, 1)
		return hexColor(0x101a4a, 0.34*shade).over(c)
	})
	l.paint(cx-3, base-ry-6, cx+3, base-ry+2, box(cx, base-ry-1.5, 1.4, 3.6, 1.4), flat(0xc9d0e6))
}

func (l layer) eggTimer() {
	const cx, cy = 41.0, 32.0
	egg := func(x, y float64) float64 {
		ry := 16.0
		if y < cy {
			ry = 20
		}
		return oval(cx, cy, 14.5, ry)(x, y)
	}
	l.paint(cx-17, cy-23, cx+17, cy+19, egg, func(x, y float64) rgba {
		c := gradient((x-cx+14)/28, stop{0, hexColor(0xfffdf5, 1)}, stop{1, hexColor(0xd8d2c4, 1)})
		if y > cy-1 {
			c = gradient((x-cx+14)/28, stop{0, hexColor(0xffc04d, 1)}, stop{1, hexColor(0xe07a1f, 1)})
		}
		if math.Abs(y-cy+1) < 0.7 {
			return hexColor(0x5a4630, 1)
		}
		if y < cy-2 && y > cy-6 && math.Abs(math.Mod(math.Abs(x-cx), 4)-2) < 0.55 {
			return hexColor(0x5a4630, 1)
		}
		return c
	})
	// Its mark, and a light on the shell.
	l.paint(cx-4, cy, cx+4, cy+7, func(x, y float64) float64 { return max(math.Abs(x-cx)*1.7-(y-cy-1), y-cy-5.5) * 0.6 }, flat(0xffffff))
	l.paint(cx-10, cy-16, cx-2, cy-6, oval(cx-6, cy-11, 2, 3.6), func(_, _ float64) rgba { return hexColor(0xffffff, 0.85) })
}

func (l layer) cake() {
	const cx, cy = -38.0, 40.0
	l.paint(cx-23, cy+7, cx+23, cy+13, box(cx, cy+10, 21, 1.8, 1.8), flat(0xc9d0e6))
	l.paint(cx-19, cy-9, cx+19, cy+10, box(cx, cy, 17, 9, 2.5), fade(cy-9, cy+9, 0xffd9a0, 0xe39a5c))
	l.paint(cx-19, cy-11, cx+19, cy+4, func(x, y float64) float64 {
		return max(box(cx, cy-4, 17.4, 6, 3)(x, y), y-(cy-3+2.4*math.Cos((x-cx)*0.72)))
	}, fade(cy-10, cy, 0xffc4dc, 0xff7fb0))
	l.paint(cx-3, cy-21, cx+3, cy-9, box(cx, cy-15, 1.5, 6, 0.8), func(_, y float64) rgba {
		if int(math.Floor(y/2.4))%2 == 0 {
			return hexColor(0xffffff, 1)
		}
		return hexColor(0x4f7cff, 1)
	})
	l.paint(cx-6, cy-32, cx+6, cy-19, disc(cx, cy-25, 5.5), func(x, y float64) rgba {
		return hexColor(0xffc04d, 0.45*smooth(1-math.Hypot(x-cx, y-cy+25)/5.5))
	})
	l.paint(cx-3, cy-30, cx+3, cy-20, oval(cx, cy-24.5, 1.9, 4), fade(cy-28, cy-21, 0xfff3b0, 0xff8a2a))
}
