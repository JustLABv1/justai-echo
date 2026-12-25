package justui

import (
	"image"
	"math"
)

// The weather's pictures, drawn in JustAI's colors. Conditions are Home Assistant's names.

type skyKey struct {
	kind string
	size int
}

// skyOf is the picture a condition has.
func skyOf(condition string) string {
	switch condition {
	case "sunny", "clear", "windy":
		return "sun"
	case "clear-night":
		return "moon"
	case "partlycloudy", "windy-variant":
		return "sun-cloud"
	case "partlycloudy-night":
		return "moon-cloud"
	case "rainy", "pouring":
		return "rain"
	case "snowy", "snowy-rainy", "hail":
		return "snow"
	case "lightning", "lightning-rainy":
		return "storm"
	case "fog":
		return "fog"
	}
	return "cloud"
}

// skyWords is a condition as it is said.
func (v View) skyWords(condition string) string {
	w, ok := map[string][2]string{
		"sunny": {"Sonnig", "Sunny"}, "clear": {"Klar", "Clear"}, "clear-night": {"Klar", "Clear"}, "partlycloudy": {"Teils bewölkt", "Partly cloudy"},
		"partlycloudy-night": {"Teils bewölkt", "Partly cloudy"}, "cloudy": {"Bewölkt", "Cloudy"}, "fog": {"Nebel", "Fog"}, "rainy": {"Regen", "Rain"},
		"pouring": {"Starker Regen", "Heavy rain"}, "snowy": {"Schnee", "Snow"}, "snowy-rainy": {"Schneeregen", "Sleet"}, "hail": {"Hagel", "Hail"},
		"lightning": {"Gewitter", "Thunder"}, "lightning-rainy": {"Gewitter", "Thunderstorm"}, "windy": {"Windig", "Windy"}, "windy-variant": {"Windig", "Windy"},
		"exceptional": {"Unwetter", "Severe weather"},
	}[condition]
	if !ok {
		return ""
	}
	return v.say(w[0], w[1])
}

// sky is the picture of a condition, size pixels wide, kept once drawn.
func (u *UI) sky(condition string, size int) *image.RGBA {
	k := skyKey{skyOf(condition), size}
	if m, ok := u.skies[k]; ok {
		return m
	}
	m := image.NewRGBA(image.Rect(0, 0, size, size))
	// The layer's units are hundredths of the picture here, from its middle.
	l := layer{m, size}
	sun := func(cx, cy, r float64) {
		for i := range 8 {
			s, c := math.Sincos(float64(i) * math.Pi / 4)
			l.paint(cx-r*2, cy-r*2, cx+r*2, cy+r*2, func(x, y float64) float64 {
				return segment(x, y, cx+c*r*1.38, cy+s*r*1.38, cx+c*r*1.72, cy+s*r*1.72) - r*0.11
			}, flat(0xffc94d))
		}
		l.paint(cx-r, cy-r, cx+r, cy+r, disc(cx, cy, r), fade(cy-r, cy+r, 0xffe27a, 0xffb02e))
	}
	moon := func(cx, cy, r float64) {
		l.paint(cx-r, cy-r, cx+r, cy+r, func(x, y float64) float64 {
			return max(disc(cx, cy, r)(x, y), -disc(cx+r*0.48, cy-r*0.28, r*0.86)(x, y))
		}, fade(cy-r, cy+r, 0xe8ecff, 0xaab6ff))
	}
	cloud := func(cy float64, top, bottom uint32) {
		l.paint(-46, cy-32, 46, cy+20, either(disc(-22, cy+2, 16), disc(-2, cy-10, 21), disc(22, cy+1, 16), box(0, cy+8, 38, 10, 10)), fade(cy-30, cy+18, top, bottom))
	}
	falling := func(shape func(x, y float64) float64, size float64, c uint32) {
		for _, at := range [][2]float64{{-22, 30}, {0, 36}, {22, 30}} {
			l.paint(at[0]-size*1.2, at[1]-size*1.2, at[0]+size*1.2, at[1]+size*1.2, func(x, y float64) float64 {
				return shape((x-at[0])/size, (y-at[1])/size) * size
			}, flat(c))
		}
	}
	switch k.kind {
	case "sun":
		sun(0, 0, 24)
	case "moon":
		moon(0, 0, 32)
	case "sun-cloud":
		sun(16, -16, 18)
		cloud(12, 0xffffff, 0xb9c4e4)
	case "moon-cloud":
		moon(18, -18, 21)
		cloud(12, 0xdfe5fb, 0x98a5cf)
	case "rain":
		cloud(-8, 0xd3dbf2, 0x8492bd)
		falling(shapeDrop, 9, 0x5f97ff)
	case "snow":
		cloud(-8, 0xf2f5ff, 0xacb8dc)
		falling(shapeFlake, 8, 0xe1f0ff)
	case "storm":
		cloud(-8, 0xa9b3d2, 0x5d678f)
		l.paint(-20, 2, 20, 48, func(x, y float64) float64 { return shapeBolt(x/21, (y-25)/21) * 21 }, flat(0xffd95c))
	case "fog":
		cloud(-12, 0xdde3f4, 0x97a2c4)
		for i, w := range []float64{36, 28} {
			l.paint(-40, 14, 40, 40, box(float64(i*8-4), 21+float64(i)*13, w, 2.8, 2.8), flat(0x97a2c4))
		}
	default:
		cloud(0, 0xe6ebfa, 0x95a2c9)
	}
	if u.skies == nil {
		u.skies = map[skyKey]*image.RGBA{}
	}
	u.skies[k] = m
	return m
}
