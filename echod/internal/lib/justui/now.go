package justui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/lib/picscale"
)

// What stands on the screen by itself while it lasts, the music playing and the timer running, and what goes
// with an answer: the weather, and a picture of what was asked about.

// What can be large on the page of the clock (View.Big).
const (
	BigMusic = "music"
	BigTimer = "timer"
)

// What the zones of these pages do.
const (
	ToClock       = "to-clock"
	OpenMusic     = "open-music"
	OpenTimer     = "open-timer"
	OpenWeather   = "open-weather"
	MusicNext     = "music-next"
	MusicPrevious = "music-previous"
	MusicSeek     = "music-seek"
	TimerMore     = "timer-more"
	TimerPause    = "timer-pause"
	TimerStop     = "timer-stop"
)

// Forecast is the weather at a place: now, by the hour and by the day, as far as each is known.
type Forecast struct {
	Place           string // "" for here
	Condition, Temp string
	Hours, Days     []Sky
	Read            bool
}

// Sky is the weather at one time. Low is there for a day, and Rain is -1 where it is not known.
type Sky struct {
	When, Condition, Temp, Low string
	Rain                       int
}

// Picture is what an answer is about. Key tells one from another.
type Picture struct {
	Image       *image.RGBA
	Key         string
	Name, Whose string
}

func (v View) free() bool {
	return v.calm() && !v.reminding() && !v.cooking() && !v.listing() && !v.planning() && !v.forecasting()
}
func (v View) musicking() bool { return v.Big == BigMusic && v.Music != nil && v.free() }
func (v View) timing() bool    { return v.Big == BigTimer && len(v.Timers) > 0 && v.free() }

// forecasting stays up while the answer is said, which is what it is there for.
func (v View) forecasting() bool {
	return v.Forecast != nil && v.Mood != Confused && v.Mood != Listening && v.Ring == nil && v.Settings == nil && !v.cooking() && !v.reminding()
}

func (v View) picturing() bool {
	return v.Picture != nil && v.Picture.Image != nil && v.Mood == Speaking && v.Reply != "" && !v.cooking() && !v.forecasting()
}

// keyOf is what of all this the page shows.
func (v View) keyOf() string {
	s := v.Big
	if v.Music != nil {
		m := *v.Music
		m.At, m.Cover = m.At.Truncate(time.Second), nil
		if !v.musicking() {
			m.At, m.Volume = 0, 0
		}
		s += fmt.Sprint("music", m)
	}
	if v.Forecast != nil {
		s += fmt.Sprint("sky", *v.Forecast, v.forecasting())
	}
	if v.picturing() {
		s += "picture" + v.Picture.Key + v.Picture.Name
	}
	return s
}

// fitted is m filling a w by h box, what is too much cut off, kept while it is the same picture.
func (u *UI) fitted(m *image.RGBA, key string, w, h int) *image.RGBA {
	key = fmt.Sprint(key, w, "x", h, m.Rect)
	if u.fitKey == key && u.fit != nil {
		return u.fit
	}
	src := m.Rect
	if src.Dx()*h > src.Dy()*w {
		cut := src.Dx() - src.Dy()*w/h
		src.Min.X, src.Max.X = src.Min.X+cut/2, src.Max.X-(cut-cut/2)
	} else {
		cut := src.Dy() - src.Dx()*h/w
		src.Min.Y, src.Max.Y = src.Min.Y+cut/3, src.Max.Y-(cut-cut/3) // faces are in the upper half
	}
	u.fit, u.fitKey = image.NewRGBA(image.Rect(0, 0, w, h)), key
	picscale.CatmullRom.Scale(u.fit, u.fit.Rect, m, src, draw.Src)
	return u.fit
}

// paste puts m at a place with its corners round.
func paste(dst, m *image.RGBA, at image.Point, rad int) {
	r := m.Rect.Add(at)
	in, corner := r.Intersect(dst.Rect), box(float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y+r.Max.Y)/2, float64(r.Dx())/2, float64(r.Dy())/2, float64(rad))
	for y := in.Min.Y; y < in.Max.Y; y++ {
		for x := in.Min.X; x < in.Max.X; x++ {
			p := m.Pix[m.PixOffset(x-at.X, y-at.Y):]
			a := 1.0
			if (x-r.Min.X < rad || r.Max.X-x <= rad) && (y-r.Min.Y < rad || r.Max.Y-y <= rad) {
				a = clamp(0.5-corner(float64(x)+0.5, float64(y)+0.5), 0, 1)
			}
			blend(dst.Pix[dst.PixOffset(x, y):], color.RGBA{p[0], p[1], p[2], 255}, a)
		}
	}
}

func (u *UI) icon(shape func(x, y float64) float64, cx, cy, size int, c color.RGBA) {
	drawMarks(u.page, []mark{{shape: shape, x: float64(cx), y: float64(cy), size: float64(size), ink: 1, c: c}}, 0, 0, 1)
}

func shapePlay(x, y float64) float64  { return max(-x-0.5, 0.5*x+0.866*math.Abs(y)-0.5) - 0.12 }
func shapePause(x, y float64) float64 { return box(0.38, 0, 0.2, 0.8, 0.12)(math.Abs(x), y) }
func shapeNext(x, y float64) float64 {
	return min(shapePlay((x+0.25)*1.15, y*1.15), box(0.68, 0, 0.13, 0.72, 0.1)(x, y))
}
func shapePrevious(x, y float64) float64 { return shapeNext(-x, y) }

// toClock is the button that puts the page away for the clock.
func (u *UI) toClock(v View) {
	shut := image.Rect(u.w-u.s(64)-u.s(210), u.s(36), u.w-u.s(64), u.s(104))
	pill(u.page, shut, shut.Dy()/2, panel)
	text(u.page, u.face(medium, 32), v.say("Zur Uhr", "Clock"), (shut.Min.X+shut.Max.X)/2, u.s(81), 1, white)
	u.zones = append(u.zones, Zone{shut.Inset(-u.s(20)), ToClock})
}

func (u *UI) musicPage(v View) {
	m := v.Music
	x, w := u.s(64), u.w-u.s(64)-u.s(330)
	text(u.page, u.face(regular, 38), v.Clock, x, u.s(84), 0, soft)
	u.chips(View{Timers: v.Timers, German: v.German}, x+u.s(130), u.s(36), u.w-u.s(300))
	u.aside(v)
	u.toClock(v)

	// From below: what comes next, the buttons, how far the song is, and the cover in what is left.
	low := u.h - u.s(40)
	if len(m.Next) > 0 {
		f := u.face(regular, 30)
		line := v.say("Als Nächstes  ", "Up next  ")
		text(u.page, f, line, x, low, 0, faint)
		text(u.page, f, clip(f, strings.Join(m.Next, "   ·   "), u.w-u.s(128)-width(f, line)), x+width(f, line), low, 0, soft)
	}
	cy := low - u.s(104)
	big := u.s(48)
	at := x + big
	if m.CanSkip {
		at = x + u.s(170)
		for _, b := range []struct {
			cx    int
			shape func(x, y float64) float64
			id    string
		}{{x + u.s(44), shapePrevious, MusicPrevious}, {x + u.s(296), shapeNext, MusicNext}} {
			u.icon(b.shape, b.cx, cy, u.s(26), white)
			u.zones = append(u.zones, Zone{image.Rect(b.cx-u.s(60), cy-u.s(60), b.cx+u.s(60), cy+u.s(60)), b.id})
		}
	}
	dot(u.page, float64(at), float64(cy), float64(big), white, 1)
	shape := shapePlay
	if m.Playing {
		shape = shapePause
	}
	u.icon(shape, at, cy, u.s(24), black)
	u.zones = append(u.zones, Zone{image.Rect(at-u.s(62), cy-u.s(62), at+u.s(62), cy+u.s(62)), PlayPause})

	loud := image.Rect(x+u.s(480), cy-u.s(6), u.w-u.s(90), cy+u.s(6))
	u.icon(shapeSpeaker, loud.Min.X-u.s(54), cy, u.s(20), soft)
	u.bar(loud, m.Volume, white, true)
	u.zones = append(u.zones, Zone{image.Rect(loud.Min.X, cy-u.s(44), loud.Max.X, cy+u.s(44)), SetVolume})

	bottom := cy - u.s(82)
	if m.Length > 0 {
		small := u.face(regular, 26)
		text(u.page, small, left(m.At), x, bottom, 0, soft)
		text(u.page, small, left(m.Length), x+w, bottom, 2, soft)
		r := image.Rect(x, bottom-u.s(44), x+w, bottom-u.s(34))
		u.bar(r, m.At.Seconds()/m.Length.Seconds(), blue, m.CanSeek)
		if m.CanSeek {
			u.zones = append(u.zones, Zone{image.Rect(r.Min.X, r.Min.Y-u.s(34), r.Max.X, r.Max.Y+u.s(30)), MusicSeek})
		}
		bottom -= u.s(74)
	}
	top := u.s(132)
	side := min(bottom-top, u.s(400))
	y := top + (bottom-top-side)/2
	if m.Cover != nil {
		paste(u.page, u.fitted(m.Cover, "cover"+m.CoverKey, side, side), image.Pt(x, y), u.s(22))
	} else {
		pill(u.page, image.Rect(x, y, x+side, y+side), u.s(22), panel)
		u.icon(shapeNote, x+side/2, y+side/2, side/4, blue)
	}
	tx, tw := x+side+u.s(40), w-side-u.s(40)
	size := 58
	lines := wrap(u.face(medium, size), m.Title, tw)
	if len(lines) > 2 || width(u.face(medium, size), longest(m.Title)) > tw {
		size = 44
		lines = wrap(u.face(medium, size), m.Title, tw)
	}
	if len(lines) > 3 {
		lines = append(lines[:2], clip(u.face(medium, size), lines[2]+" …", tw))
	}
	small := u.face(regular, 38)
	tall := len(lines)*u.s(size*6/5) + u.s(56)
	album := m.Album != "" && tall+u.s(48) <= side
	if album {
		tall += u.s(48)
	}
	ty := y + (side-tall)/2
	for _, l := range lines {
		text(u.page, u.face(medium, size), l, tx, ty+u.s(size), 0, white)
		ty += u.s(size * 6 / 5)
	}
	text(u.page, small, clip(small, m.Artist, tw), tx, ty+u.s(48), 0, soft)
	if album {
		text(u.page, u.face(regular, 32), clip(u.face(regular, 32), m.Album, tw), tx, ty+u.s(98), 0, faint)
	}
}

func longest(s string) (w string) {
	for word := range strings.FieldsSeq(s) {
		if len(word) > len(w) {
			w = word
		}
	}
	return w
}

func shapeSpeaker(x, y float64) float64 {
	horn := max(math.Abs(y)-0.35-0.55*clamp(x+0.35, 0, 0.6)/0.6, math.Abs(x+0.25)-0.5)
	wave := max(math.Abs(math.Hypot(x-0.1, y)-0.75)-0.09, 0.45-x)
	return min(horn, wave)
}

// bar is how far along something is; one a finger moves has a knob.
func (u *UI) bar(r image.Rectangle, at float64, c color.RGBA, knob bool) {
	pill(u.page, r, r.Dy()/2, track)
	x := r.Min.X + int(clamp(at, 0, 1)*float64(r.Dx()))
	pill(u.page, image.Rect(r.Min.X, r.Min.Y, max(x, r.Min.X+r.Dy()), r.Max.Y), r.Dy()/2, c)
	if knob {
		dot(u.page, float64(max(x, r.Min.X+r.Dy()/2)), float64(r.Min.Y+r.Max.Y)/2, float64(u.s(15)), white, 1)
	}
}

// ring is an arc from the top around to the right, at of the whole way.
func (u *UI) ring(cx, cy, r, thick, at float64, c, ground color.RGBA) {
	b := image.Rect(int(cx-r-thick), int(cy-r-thick), int(cx+r+thick)+1, int(cy+r+thick)+1).Intersect(u.page.Rect)
	at = clamp(at, 0, 1)
	es, ec := math.Sincos(at * tau)
	rows(b.Dy(), func(row int) {
		py := b.Min.Y + row
		dy := float64(py) + 0.5 - cy
		for px := b.Min.X; px < b.Max.X; px++ {
			dx := float64(px) + 0.5 - cx
			d := math.Abs(math.Hypot(dx, dy)-r) - thick/2
			if d > 0.5 {
				continue
			}
			p := u.page.Pix[u.page.PixOffset(px, py):]
			blend(p, ground, clamp(0.5-d, 0, 1))
			if at == 0 {
				continue
			}
			turn := math.Atan2(dx, -dy) / tau
			if turn < 0 {
				turn++
			}
			if turn > at { // past its end: the round of it
				d = min(math.Hypot(dx, dy+r), math.Hypot(dx-es*r, dy+ec*r)) - thick/2
			}
			if a := clamp(0.5-d, 0, 1); a > 0 {
				blend(p, c, a)
			}
		}
	})
}

func (u *UI) timerPage(v View) {
	t := v.Timers[0]
	x := u.s(64)
	text(u.page, u.face(regular, 38), v.Clock, x, u.s(84), 0, soft)
	u.chips(View{Timers: v.Timers[1:], Music: v.Music, German: v.German}, x+u.s(130), u.s(36), u.w-u.s(300))
	y1 := u.h - u.s(44)
	y0 := y1 - u.s(92)
	room := y0 - u.s(30) - u.s(124)
	thick := u.s(20)
	r := (room - thick) / 2
	cx, cy := u.w*785/1000/2-u.s(20), u.s(124)+room/2
	c := blue
	if t.Paused {
		c = faint
	} else if t.Left <= 10*time.Second {
		c = red
	}
	total := t.Total
	if total <= 0 {
		total = t.Left
	}
	u.ring(float64(cx), float64(cy), float64(r), float64(thick), t.Left.Seconds()/max(1, total.Seconds()), c, track)
	size := 132
	if t.Left >= time.Hour {
		size = 104
	}
	size = size * r / u.s(236)
	text(u.page, u.face(light, size), left(t.Left), cx, cy+u.s(size*36/100), 1, white)
	name := t.Name
	if t.Paused {
		name = v.say("Angehalten", "Paused")
	}
	f := u.face(regular, 34)
	text(u.page, f, clip(f, name, r*3/2), cx, cy-r/2+u.s(4), 1, soft)

	him, half := u.place(v)
	reach := int(half / 2)
	u.zones = append(u.zones, Zone{image.Rect(int(him.x)-reach, int(him.y)-reach, int(him.x)+reach, int(him.y)+reach), Talk})
	u.toClock(v)
	if !t.Ours {
		return // set elsewhere, and only stopped there
	}
	f = u.face(medium, 36)
	gap := u.s(20)
	w := (u.w*785/1000 - int(half/2) - x - 2*gap) / 3
	pause := v.say("Pause", "Pause")
	if t.Paused {
		pause = v.say("Weiter", "Go on")
	}
	for i, b := range []struct{ s, id string }{{v.say("+ 1 Minute", "+ 1 minute"), TimerMore}, {pause, TimerPause}, {v.say("Beenden", "End"), TimerStop}} {
		b0 := image.Rect(x+i*(w+gap), y0, x+i*(w+gap)+w, y1)
		pill(u.page, b0, b0.Dy()/2, panel)
		text(u.page, f, b.s, (b0.Min.X+b0.Max.X)/2, (y0+y1)/2+u.s(13), 1, white)
		u.zones = append(u.zones, Zone{b0.Inset(-u.s(8)), b.id})
	}
}

func (u *UI) weatherPage(v View) {
	w := v.Forecast
	title := v.say("Wetter", "Weather")
	if w.Place != "" {
		title = w.Place
	}
	x, y, wide := u.pageHead(v, title, "")
	if !v.Mood.home() {
		// While he answers, a finger on him ends it.
		u.zones[len(u.zones)-2].ID = Stop
	}
	if w.Condition == "" && w.Temp == "" && len(w.Days) == 0 {
		s := v.say("Einen Moment …", "One moment …")
		if w.Read {
			s = v.say("Das Wetter ist gerade nicht bekannt", "The weather is not known right now")
		}
		text(u.page, u.face(regular, 42), s, x, u.h/2+u.s(14), 0, soft)
		return
	}
	// Now, the hours and the days, one under the other.
	room := u.h - y - u.s(36)
	parts := []int{26, 34, 40}
	if len(w.Hours) == 0 {
		parts = []int{50, 0, 50}
	}
	now := room * parts[0] / 100
	icon := min(now, u.s(170))
	draw.Draw(u.page, image.Rect(x, y+(now-icon)/2, x+icon, y+(now-icon)/2+icon), u.sky(w.Condition, icon), image.Point{}, draw.Over)
	temp := u.face(light, 118)
	tx := x + icon + u.s(28)
	text(u.page, temp, w.Temp, tx, y+now/2+u.s(42), 0, white)
	tx += width(temp, w.Temp) + u.s(34)
	f := u.face(regular, 40)
	text(u.page, f, clip(f, v.skyWords(w.Condition), x+wide-tx), tx, y+now/2-u.s(8), 0, white)
	if len(w.Days) > 0 {
		d := w.Days[0]
		line := d.Temp
		if d.Low != "" {
			line += " / " + d.Low
		}
		if d.Rain >= 0 {
			line += "   ·   " + v.say("Regen ", "Rain ") + strconv.Itoa(d.Rain) + " %"
		}
		small := u.face(regular, 32)
		text(u.page, small, clip(small, line, x+wide-tx), tx, y+now/2+u.s(42), 0, soft)
	}
	u.skyRow(w.Hours, image.Rect(x, y+now, x+wide, y+now+room*parts[1]/100), false)
	u.skyRow(w.Days, image.Rect(x, y+room-room*parts[2]/100, u.w-u.s(64), y+room), true)
}

// skyRow is times side by side: when, the sky, and how warm.
func (u *UI) skyRow(all []Sky, in image.Rectangle, days bool) {
	if len(all) == 0 || in.Dy() < u.s(120) {
		return
	}
	pill(u.page, image.Rect(in.Min.X, in.Min.Y, in.Max.X, in.Min.Y+max(1, u.s(2))), 0, panel)
	name, f, small := u.face(medium, 28), u.face(medium, 36), u.face(regular, 26)
	w := in.Dx() / len(all)
	// The words take what they need, and the picture the rest.
	words := u.s(142)
	rain := in.Dy()-words >= u.s(36)
	if !rain { // on a low screen the sky says enough of it
		words = u.s(108)
	}
	icon := min(in.Dy()-words, w-u.s(20), u.s(110))
	spare := (in.Dy() - words - icon) / 2
	for i, s := range all {
		cx, y := in.Min.X+i*w+w/2, in.Min.Y+spare
		ink := soft
		if days {
			ink = white
		}
		text(u.page, name, clip(name, s.When, w-u.s(8)), cx, y+u.s(42), 1, ink)
		if icon > u.s(20) {
			draw.Draw(u.page, image.Rect(cx-icon/2, y+u.s(52), cx-icon/2+icon, y+u.s(52)+icon), u.sky(s.Condition, icon), image.Point{}, draw.Over)
		}
		base := y + u.s(52) + icon + u.s(40)
		if s.Low != "" {
			whole := width(f, s.Temp) + u.s(12) + width(f, s.Low)
			text(u.page, f, s.Temp, cx-whole/2, base, 0, white)
			text(u.page, f, s.Low, cx+whole/2, base, 2, faint)
		} else {
			text(u.page, f, s.Temp, cx, base, 1, white)
		}
		if s.Rain >= 0 && rain {
			c := faint
			if s.Rain >= 30 {
				c = color.RGBA{122, 166, 255, 255}
			}
			text(u.page, small, strconv.Itoa(s.Rain)+" %", cx, base+u.s(34), 1, c)
		}
	}
}

// pictured is an answer beside a picture of what it is about.
func (u *UI) pictured(v View) {
	x, top, w, h := u.s(64), u.s(124), u.s(430), u.h-u.s(124)-u.s(100)
	paste(u.page, u.fitted(v.Picture.Image, "picture"+v.Picture.Key, w, h), image.Pt(x, top), u.s(26))
	small := u.face(regular, 26)
	line := v.Picture.Name
	if v.Picture.Whose != "" {
		line += "  ·  " + v.Picture.Whose
	}
	text(u.page, small, clip(small, line, w-u.s(140)), x+u.s(140), top+h+u.s(40), 0, faint)
	u.words(v, x+w+u.s(48), u.w-x-w-u.s(48)-u.s(64))
}
