// Package justui draws the screen of a device that belongs to JustAI: a clock, JustAI's orb or Justy, what
// was said and answered, timers, a recipe, and a few settings. It knows nothing about the device: it is given what to
// show (View) and an image to show it on, and says where a finger means something (Zone).
package justui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"
	"time"

	"golang.org/x/image/font"
)

// Mood is what the orb or Justy is doing.
type Mood int

const (
	Resting Mood = iota
	Listening
	Thinking
	Speaking
	Confused
	Asleep

	// What Justy does while nobody talks to him (Life). The orb rests through all of it.
	Drowsy
	Peeking // with one eye, at a noise in his sleep
	Waking
	Happy
	Loved // somebody stroked him
	Curious
	Excited // a timer is about to ring
	Dancing
	Worried // no connection
	Cold
	Rainy
	Stormy // there is thunder, and he does not like it
	Sunny
	Yawning
	Sneezing
	Waving
	Looking // around, at nothing much
	Festive // it is somebody's birthday

	// During a turn: what was asked for is done, or was not to be.
	Nodding
	Shaking

	lastMood = Shaking
)

// Figures that can be on the screen.
const (
	Orb   = "orb"
	Justy = "justy"
)

// View is what a frame shows.
type View struct {
	Now    time.Time
	German bool
	Figure string // Orb or Justy
	Clock  string // the time, as the device writes it
	Night  bool   // the screen is turned down for the night

	Mood   Mood        // Resting shows the clock
	Wears  Wears       // what he has on for it
	Look   image.Point // where a finger was last, at LookAt: his eyes go there
	LookAt time.Time
	Level  float64 // how loud the room or the answer is, 0 to 1
	Heard  string
	Reply  string
	Said   float64 // how much of the reply has been spoken, 0 to 1
	Failed string  // why there is no answer, in words

	Greets      bool // he says hello
	Muted       bool
	Weather     string // "6°"
	Alarm       string // the next alarm, "06:30"
	Timers      []Timer
	Music       *Music
	Recipe      *Recipe
	Reminder    *Reminder
	List        *List
	Agenda      *Agenda
	Forecast    *Forecast
	Picture     *Picture
	Big         string // BigMusic or BigTimer, what is large in place of the clock
	Next        string // the next appointment, "14:30  Zahnarzt"
	Ring        *Ring
	Settings    *Settings
	Volume      float64 // shown for a moment as it changes
	ShowVolume  bool
	Unreachable string // what has been lost, in words: Wi-Fi
}

type Timer struct {
	Name        string
	Left, Total time.Duration
	Paused      bool
	Ours        bool // the device's own, which it can change
}

type Music struct {
	Title, Artist, Album string
	Playing              bool
	Cover                *image.RGBA
	CoverKey             string // tells one cover from another
	At, Length           time.Duration
	CanSeek, CanSkip     bool
	Next                 []string // the songs after it
	Volume               float64
}

// Ring is a timer or an alarm going off.
type Ring struct {
	Title  string
	Snooze bool
}

// Settings are the settings as they are now.
type Settings struct {
	Volume, Brightness     float64
	Microphone             bool
	WakeWord, WiFi, JustAI string
	// Near is whether the camera may tell him somebody comes, HasNear whether there is one.
	Near, HasNear bool
	// Version is the firmware running, and Update a newer one there is.
	Version, Update string
	// SetupPage is where the setup page is open, for a browser on another device, "" while it is shut.
	SetupPage string
}

// Zone is where a finger means something.
type Zone struct {
	image.Rectangle
	ID string
}

// At is how far along the zone x is, 0 to 1: for a slider.
func (z Zone) At(x int) float64 {
	return clamp(float64(x-z.Min.X)/float64(max(1, z.Dx())), 0, 1)
}

// The IDs of zones. Those of Settings a finger slides on are SetVolume and SetBrightness.
const (
	Talk          = "talk"
	Stop          = "stop"
	Snooze        = "snooze"
	Close         = "close"
	PlayPause     = "music"
	SetVolume     = "volume"
	SetBrightness = "brightness"
	SetMicrophone = "microphone"
	SetFigure     = "figure"
	SetNear       = "near"
	SetWakeWord   = "wakeword"
	SetWiFi       = "wifi"
	SetPage       = "setuppage"
	SetUpdate     = "update"
)

var (
	black = color.RGBA{0, 0, 0, 255}
	white = color.RGBA{255, 255, 255, 255}
	soft  = color.RGBA{168, 168, 176, 255}
	faint = color.RGBA{112, 112, 120, 255}
	panel = color.RGBA{30, 30, 34, 255}
	track = color.RGBA{48, 48, 54, 255}
	blue  = color.RGBA{79, 124, 255, 255} // JustAI's
	red   = color.RGBA{255, 92, 82, 255}
)

// UI draws frames onto images of one size.
type UI struct {
	w, h  int
	faces map[faceKey]font.Face
	skies map[skyKey]*image.RGBA

	// fit is the last picture at the size it is shown.
	fit    *image.RGBA
	fitKey string

	// page is everything but the figure, kept while it says the same.
	page    *image.RGBA
	pageKey string
	zones   []Zone

	start  time.Time
	orb    orb
	justy  justy
	level  float64
	at     point // where the figure is, on its way to where it belongs
	size   float64
	last   time.Time
	placed bool

	// mood is what he was last drawn in, since when, and settled whether he has arrived where he belongs.
	mood    Mood
	since   time.Time
	settled bool

	// wore is what he had on in the last frame, and looked whether his eyes were on a finger.
	wore   Wears
	looked bool

	// on is where the figure was drawn last, and changed what the last Draw changed.
	on, changed image.Rectangle
}

type point struct{ x, y float64 }

// New makes a UI for a w by h screen.
func New(w, h int) *UI {
	return &UI{w: w, h: h, faces: map[faceKey]font.Face{}, page: image.NewRGBA(image.Rect(0, 0, w, h))}
}

// s is n pixels of a 1280 wide screen on this one.
func (u *UI) s(n int) int { return n * u.w / 1280 }

func (v View) say(german, english string) string {
	if v.German {
		return german
	}
	return english
}

// Every is how long until the next frame: soon while something moves, else at the clock's next second.
func (u *UI) Every(v View) time.Duration {
	switch {
	case v.Settings != nil:
		return 500 * time.Millisecond
	case v.Ring != nil:
	case !v.Mood.home():
		return 50 * time.Millisecond
	case v.Figure == Orb:
		if v.Mood != Asleep || u.mood != Asleep || v.Now.Sub(u.since) < 1500*time.Millisecond {
			return 100 * time.Millisecond
		}
	case v.Figure == Justy && v.looking() > 0:
		return 50 * time.Millisecond
	case v.Figure == Justy && !v.still():
		still := time.Duration(restsFor(v.Mood, v.Now.Sub(u.since).Seconds()) * float64(time.Second))
		if !u.settled || v.Mood != u.mood || still < 100*time.Millisecond {
			return frameFor(v.Mood)
		}
		return min(still, v.Now.Truncate(time.Second).Add(time.Second).Sub(v.Now))
	}
	return v.Now.Truncate(time.Second).Add(time.Second).Sub(v.Now)
}

// lookFor is how long his eyes stay with a finger.
const lookFor = 2.4

// looking is how far his eyes have gone to where a finger was, 0 to 1.
func (v View) looking() float64 {
	t := v.Now.Sub(v.LookAt).Seconds()
	if v.LookAt.IsZero() || t < 0 || t >= lookFor || v.Mood == Asleep || !v.Mood.home() {
		return 0
	}
	return max(swell(t, lookFor, 0.25), 0.001)
}

// still is whether he sleeps without a stir: a night's frames are all the same.
func (v View) still() bool { return v.Mood == Asleep && v.Night }

// Draw puts v on dst, whatever was there before, and returns where a finger means something.
func (u *UI) Draw(dst *image.RGBA, v View) []Zone {
	if u.start.IsZero() {
		u.start = v.Now.Add(-10 * time.Second)
	}
	whole := u.changed.Empty()
	if key := v.pageKey(); key != u.pageKey {
		whole = true
		u.pageKey = key
		draw.Draw(u.page, u.page.Rect, image.NewUniform(black), image.Point{}, draw.Src)
		u.zones = nil
		switch {
		case v.Ring != nil:
			u.ringPage(v)
		case v.Settings != nil:
			u.settingsPage(v)
		case v.reminding():
			u.reminderPage(v)
		case v.cooking():
			u.recipePage(v)
		case v.listing():
			u.listPage(v)
		case v.planning():
			u.agendaPage(v)
		case v.forecasting():
			u.weatherPage(v)
		case v.musicking():
			u.musicPage(v)
		case v.timing():
			u.timerPage(v)
		case v.Mood.home():
			u.homePage(v)
		default:
			u.turnPage(v)
		}
		if v.Muted && v.Settings == nil {
			frame(u.page, u.s(6), red)
		}
		if v.ShowVolume {
			u.volumePill(v)
		}
	}
	was := u.on
	u.on = image.Rectangle{}
	if whole {
		copy(dst.Pix, u.page.Pix)
	} else {
		draw.Draw(dst, was, u.page, was.Min, draw.Src)
	}
	if v.Ring == nil && v.Settings == nil {
		u.on = u.figure(dst, v)
	}
	if u.changed = was.Union(u.on); whole || u.changed.Empty() {
		u.changed = dst.Rect
	}
	u.last = v.Now
	return u.zones
}

// pageKey is what the page without the figure shows: two views with the same one look the same but for it.
func (v View) pageKey() string {
	k := v
	k.Now, k.Level = time.Time{}, 0
	if k.Mood.home() {
		k.Mood = Resting
	}
	timers := ""
	for _, t := range v.Timers {
		timers += t.Name + left(t.Left) + fmt.Sprint(t.Paused, t.Total, t.Ours)
	}
	k.Timers = nil
	k.Said = 0
	if v.Reply != "" && v.Mood == Speaking {
		k.Said = math.Round(v.Said*200) / 200
	}
	ring, settings, recipe := Ring{}, Settings{}, Recipe{}
	pages := v.keyOf()
	if v.Reminder != nil {
		pages += fmt.Sprint("reminder", *v.Reminder)
	}
	if v.List != nil {
		pages += fmt.Sprint("list", *v.List)
	}
	if v.Agenda != nil {
		pages += fmt.Sprint("agenda", *v.Agenda)
	}
	if v.Recipe != nil {
		recipe = *v.Recipe
	}
	if v.cooking() || v.forecasting() {
		k.Said, k.Heard, k.Reply = 0, "", "" // the page does not show them
	}
	if v.Ring != nil {
		ring = *v.Ring
	}
	if v.Settings != nil {
		settings = *v.Settings
	}
	return fmt.Sprint(k.Now, k.German, k.Figure, k.Clock, v.Now.Format("2006-01-02"), k.Night, k.Mood, "|", k.Heard, "|", k.Reply, k.Said, "|", k.Failed, "|",
		k.Muted, k.Weather, k.Alarm, timers, v.Recipe != nil, recipe, v.Ring != nil, ring, v.Settings != nil, settings, k.Volume, k.ShowVolume, k.Unreachable, k.Greets, pages, k.Next)
}

// place is where the figure belongs and how large it is.
func (u *UI) place(v View) (p point, size float64) {
	w, h := float64(u.w), float64(u.h)
	switch {
	case v.cooking() || v.reminding() || v.listing() || v.planning() || v.forecasting() || v.musicking():
		return point{w - float64(u.s(172)), h * 0.44}, float64(u.s(250))
	case v.Mood.home():
		return point{w * 0.785, h * 0.49}, h * 0.42
	case v.picturing():
		return point{float64(u.s(118)), h - float64(u.s(112))}, float64(u.s(190))
	case v.Mood == Speaking && v.Reply != "":
		return point{w * 0.185, h * 0.50}, h * 0.42
	}
	return point{w * 0.5, h * 0.44}, h * 0.42
}

// Same is whether v would look just as what is on the canvas: he rests, or there is no figure, and the
// page says the same.
func (u *UI) Same(v View) bool {
	if u.changed.Empty() || v.pageKey() != u.pageKey {
		return false
	}
	if v.Ring != nil || v.Settings != nil {
		return true
	}
	if !u.settled || v.Figure != Justy || v.Mood != u.mood {
		return false
	}
	if v.wearing() != u.wore || u.looked || v.looking() > 0 {
		return false
	}
	if v.still() {
		return true
	}
	return restsFor(v.Mood, u.last.Sub(u.since).Seconds()) > v.Now.Sub(u.last).Seconds()
}

// Changed is the part of the canvas the last Draw changed.
func (u *UI) Changed() image.Rectangle { return u.changed }

// Forget is for a canvas something else was drawn on: the next Draw paints all of it.
func (u *UI) Forget() { u.changed = image.Rectangle{} }

func (u *UI) figure(dst *image.RGBA, v View) image.Rectangle {
	to, size := u.place(v)
	dt := v.Now.Sub(u.last).Seconds()
	if !u.placed || dt > 1.5 {
		u.at, u.placed = to, true
	}
	k := 1 - math.Exp(-dt*7)
	u.at.x += (to.x - u.at.x) * k
	u.at.y += (to.y - u.at.y) * k
	// Up at once and down slowly, as a meter goes, or a voice looks like flicker.
	if v.Level > u.level {
		u.level = v.Level
	} else {
		u.level += (v.Level - u.level) * (1 - math.Exp(-dt*9))
	}
	u.settled = math.Hypot(to.x-u.at.x, to.y-u.at.y) < 0.5
	if v.Mood != u.mood || u.since.IsZero() {
		u.mood, u.since = v.Mood, v.Now
	}
	t := v.Now.Sub(u.start).Seconds()
	if v.Figure == Justy {
		t = v.Now.Sub(u.since).Seconds() // every mood begins where he rests
	}
	if v.still() {
		t = 0
	}
	if v.Figure == Justy {
		u.wore, u.looked = v.wearing(), false
		var eyes point
		if k := v.looking(); k > 0 {
			dx, dy := float64(v.Look.X)-u.at.x, float64(v.Look.Y)-u.at.y
			far := max(math.Hypot(dx, dy), size/2)
			eyes, u.looked = point{7 * k * dx / far, 6 * k * dy / far}, true
		}
		return u.justy.draw(dst, v.Mood, v.Now, u.at.x, u.at.y+size*0.03, int(size*0.86), t, u.level, u.wore, eyes)
	}
	u.orb.step(v.Mood.orb(), t, u.level)
	return u.orb.draw(dst, u.at.x, u.at.y, size)
}

var (
	weekdays = [...]string{"Sonntag", "Montag", "Dienstag", "Mittwoch", "Donnerstag", "Freitag", "Samstag"}
	months   = [...]string{"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"}
)

func (v View) date() string { return Date(v.Now, v.German) }

// Date is a day as it is written out.
func Date(t time.Time, german bool) string {
	if german {
		return fmt.Sprintf("%s, %d. %s", weekdays[t.Weekday()], t.Day(), months[t.Month()-1])
	}
	return t.Format("Monday, January 2")
}

func (u *UI) homePage(v View) {
	ink, second := white, soft
	if v.Night {
		ink, second = soft, faint
	}
	x, middle := u.s(88), u.h/2
	clock := u.face(light, 250)
	text(u.page, clock, v.Clock, x-u.s(14), middle+u.s(50), 0, ink)
	line := v.date()
	if v.Weather != "" {
		line += "  ·  " + v.Weather
	}
	if v.Greets {
		line, second = v.greeting(), white
	}
	text(u.page, u.face(regular, 40), line, x, middle+u.s(128), 0, second)
	if v.Weather != "" {
		u.zones = append(u.zones, Zone{image.Rect(x-u.s(20), middle+u.s(76), x+width(u.face(regular, 40), line)+u.s(20), middle+u.s(146)), OpenWeather})
	}

	switch {
	case v.Unreachable != "":
		text(u.page, u.face(regular, 32), v.Unreachable, x, middle+u.s(190), 0, red)
	case v.Muted:
		text(u.page, u.face(regular, 32), v.say("Mikrofon ist aus", "Microphone is off"), x, middle+u.s(190), 0, red)
	default:
		// The next appointment and the next alarm, one under the other where there is room.
		f, w, y := u.face(regular, 32), u.w*785/1000-int(float64(u.h)*0.21)-x-u.s(24), middle+u.s(190)
		if v.Next != "" {
			line := clip(f, v.Next, w)
			text(u.page, f, line, x, y, 0, second)
			u.zones = append(u.zones, Zone{image.Rect(x-u.s(20), y-u.s(44), x+width(f, line)+u.s(20), y+u.s(20)), OpenAgenda})
			y += u.s(48)
		}
		if v.Alarm != "" && y+u.s(16) < u.h-u.s(112) {
			text(u.page, f, v.say("Wecker ", "Alarm ")+v.Alarm, x, y, 0, second)
		}
	}
	u.chips(v, x, u.h-u.s(112), u.w-u.s(88))
	to, size := u.place(v)
	r := int(size / 2)
	u.zones = append(u.zones, Zone{image.Rect(int(to.x)-r, int(to.y)-r, int(to.x)+r, int(to.y)+r), Talk})
}

func left(d time.Duration) string {
	s := int(max(0, d).Round(time.Second).Seconds())
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// chips are the timers running and the music playing, in a row from x, none past most.
func (u *UI) chips(v View, x, y, most int) {
	f, tall := u.face(regular, 32), u.s(68)
	add := func(name, value string, most int) image.Rectangle {
		name = clip(f, name, most)
		gap := 0
		if name != "" && value != "" {
			gap = u.s(14)
		}
		r := image.Rect(x, y, x+width(f, name)+gap+width(f, value)+u.s(56), y+tall)
		pill(u.page, r, tall/2, panel)
		text(u.page, f, name, x+u.s(28), y+u.s(45), 0, soft)
		text(u.page, f, value, r.Max.X-u.s(28), y+u.s(45), 2, white)
		x = r.Max.X + u.s(16)
		return r
	}
	for i, t := range v.Timers {
		if i == 3 || x > most-u.s(300) {
			add("", fmt.Sprintf("+%d", len(v.Timers)-i), u.s(200))
			break
		}
		u.zones = append(u.zones, Zone{add(t.Name, left(t.Left), u.s(200)), OpenTimer})
	}
	if m := v.Music; m != nil && x < most-u.s(212) {
		name := strings.Trim(m.Title+" – "+m.Artist, " –")
		r := image.Rect(x, y, x, y+tall)
		name = clip(f, name, min(u.s(560), most-x-u.s(110)))
		r.Max.X = x + width(f, name) + u.s(104)
		pill(u.page, r, tall/2, panel)
		cx, cy := x+u.s(38), y+tall/2
		if m.Playing {
			pill(u.page, image.Rect(cx-u.s(9), cy-u.s(12), cx-u.s(3), cy+u.s(12)), u.s(2), white)
			pill(u.page, image.Rect(cx+u.s(3), cy-u.s(12), cx+u.s(9), cy+u.s(12)), u.s(2), white)
		} else {
			for i := range u.s(22) {
				half := u.s(13) * (u.s(22) - i) / u.s(22)
				draw.Draw(u.page, image.Rect(cx-u.s(8)+i, cy-half, cx-u.s(7)+i, cy+half), image.NewUniform(white), image.Point{}, draw.Src)
			}
		}
		text(u.page, f, name, x+u.s(72), y+u.s(45), 0, soft)
		// The sign stops it and goes on with it, the name opens its page.
		u.zones = append(u.zones, Zone{r, OpenMusic}, Zone{image.Rect(r.Min.X, r.Min.Y, x+u.s(68), r.Max.Y), PlayPause})
	}
}

func (u *UI) turnPage(v View) {
	text(u.page, u.face(regular, 44), v.Clock, u.s(64), u.s(92), 0, soft)
	u.zones = append(u.zones, Zone{u.page.Rect, Stop})
	middle := func(s string, y int, c color.Color) {
		f := u.face(regular, 40)
		lines := wrap(f, s, u.w-u.s(240))
		if len(lines) > 2 {
			lines = lines[len(lines)-2:]
			lines[0] = clip(f, "… "+lines[0], u.w-u.s(240))
		}
		for i, l := range lines {
			text(u.page, f, l, u.w/2, y+i*u.s(54), 1, c)
		}
	}
	switch {
	case v.Mood == Confused:
		middle(v.Failed, u.s(650), white)
	case v.Mood == Speaking && v.Reply != "":
		u.answer(v)
	case v.Heard != "":
		middle(v.Heard, u.s(650), soft)
	case v.Mood == Listening:
		middle(v.say("Ich höre zu", "I’m listening"), u.s(650), soft)
	}
}

// answer is what was asked and the answer beside the figure. A long one moves on as it is spoken.
func (u *UI) answer(v View) {
	if v.picturing() {
		u.pictured(v)
		return
	}
	u.words(v, u.s(480), u.w-u.s(480)-u.s(72))
}

// words are the question and the answer in a column of width w at x.
func (u *UI) words(v View, x, w int) {
	top, bottom := u.s(130), u.h-u.s(56)
	small := u.face(regular, 32)
	heard := clip(small, v.Heard, w)
	size, step := 54, 72
	lines := wrap(u.face(regular, size), v.Reply, w)
	if len(lines) > 8 {
		size, step = 42, 58
		lines = wrap(u.face(regular, size), v.Reply, w)
	}
	f, step := u.face(regular, size), u.s(step)
	room := (bottom - top - u.s(48)) / step
	if over := len(lines) - room; over > 0 {
		// The line being spoken stays a third of the way down.
		from := min(over, max(0, int(v.Said*float64(len(lines)))-room/3))
		lines = lines[from : from+room]
	}
	y := (u.h - len(lines)*step - u.s(60)) / 2
	y = max(y, u.s(64))
	text(u.page, small, heard, x, y+u.s(32), 0, faint)
	for i, l := range lines {
		text(u.page, f, l, x, y+u.s(60)+step*i+u.s(size), 0, white)
	}
}

func (u *UI) ringPage(v View) {
	text(u.page, u.face(regular, 48), clip(u.face(regular, 48), v.Ring.Title, u.w-u.s(160)), u.w/2, u.s(190), 1, soft)
	text(u.page, u.face(light, 230), v.Clock, u.w/2, u.s(430), 1, white)
	f := u.face(medium, 52)
	y0, y1 := u.h-u.s(250), u.h-u.s(110)
	button := func(r image.Rectangle, s string, ground, ink color.RGBA, id string) {
		pill(u.page, r, r.Dy()/2, ground)
		text(u.page, f, s, (r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2+u.s(18), 1, ink)
		u.zones = append(u.zones, Zone{r, id})
	}
	// Stop is what a finger means anywhere but on Snooze: half asleep, nobody aims.
	u.zones = append(u.zones, Zone{u.page.Rect, Stop})
	if v.Ring.Snooze {
		button(image.Rect(u.s(120), y0, u.w/2-u.s(20), y1), v.say("Schlummern", "Snooze"), panel, white, Snooze)
		button(image.Rect(u.w/2+u.s(20), y0, u.w-u.s(120), y1), v.say("Stopp", "Stop"), white, black, Stop)
		return
	}
	button(image.Rect(u.w/2-u.s(260), y0, u.w/2+u.s(260), y1), v.say("Stopp", "Stop"), white, black, Stop)
}

func (u *UI) settingsPage(v View) {
	s := v.Settings
	x0, x1 := u.s(96), u.w-u.s(96)
	text(u.page, u.face(medium, 46), v.say("Einstellungen", "Settings"), x0, u.s(92), 0, white)
	done := image.Rect(x1-u.s(170), u.s(40), x1, u.s(112))
	pill(u.page, done, done.Dy()/2, panel)
	text(u.page, u.face(medium, 34), v.say("Fertig", "Done"), (done.Min.X+done.Max.X)/2, u.s(88), 1, white)

	rows := 8
	if s.HasNear {
		rows++
	}
	f, top, tall := u.face(regular, 38), u.s(140), (u.h-u.s(160))/rows
	row := func(i int, name string) image.Rectangle {
		r := image.Rect(x0, top+i*tall, x1, top+(i+1)*tall)
		text(u.page, f, name, x0, r.Min.Y+tall/2+u.s(13), 0, white)
		if i > 0 {
			draw.Draw(u.page, image.Rect(x0, r.Min.Y, x1, r.Min.Y+1), image.NewUniform(panel), image.Point{}, draw.Src)
		}
		return r
	}
	slider := func(i int, name string, at float64, id string) {
		r := row(i, name)
		y := r.Min.Y + tall/2
		bar := image.Rect(u.s(480), y-u.s(7), x1-u.s(20), y+u.s(7))
		pill(u.page, bar, u.s(7), track)
		knob := bar.Min.X + int(clamp(at, 0, 1)*float64(bar.Dx()))
		pill(u.page, image.Rect(bar.Min.X, bar.Min.Y, max(knob, bar.Min.X+u.s(14)), bar.Max.Y), u.s(7), blue)
		dot(u.page, float64(knob), float64(y), float64(u.s(21)), white, 1)
		// As tall as the row: a finger is thicker than the bar.
		u.zones = append(u.zones, Zone{image.Rect(bar.Min.X, r.Min.Y, bar.Max.X, r.Max.Y), id})
	}
	value := func(i int, name, val, id string) {
		r := row(i, name)
		c := soft
		if id != "" {
			u.zones = append(u.zones, Zone{r, id})
			text(u.page, f, "›", x1, r.Min.Y+tall/2+u.s(13), 2, faint)
		}
		text(u.page, f, clip(f, val, u.s(640)), x1-u.s(32), r.Min.Y+tall/2+u.s(13), 2, c)
	}
	slider(0, v.say("Lautstärke", "Volume"), s.Volume, SetVolume)
	slider(1, v.say("Helligkeit", "Brightness"), s.Brightness, SetBrightness)

	toggle := func(i int, name string, on bool, id string) {
		r := row(i, name)
		knob := image.Rect(x1-u.s(92), r.Min.Y+tall/2-u.s(26), x1, r.Min.Y+tall/2+u.s(26))
		ground, side := track, knob.Min.X+u.s(26)
		if on {
			ground, side = blue, knob.Max.X-u.s(26)
		}
		pill(u.page, knob, u.s(26), ground)
		dot(u.page, float64(side), float64(r.Min.Y+tall/2), float64(u.s(21)), white, 1)
		u.zones = append(u.zones, Zone{r, id})
	}
	toggle(2, v.say("Mikrofon", "Microphone"), s.Microphone, SetMicrophone)

	r := row(3, v.say("Figur", "Figure"))
	x := x1
	for _, o := range []struct{ id, name string }{{Justy, "Justy"}, {Orb, "Orb"}} {
		b := image.Rect(x-u.s(150), r.Min.Y+tall/2-u.s(30), x, r.Min.Y+tall/2+u.s(30))
		ground, ink := panel, soft
		if v.Figure == o.id {
			ground, ink = blue, white
		}
		pill(u.page, b, u.s(30), ground)
		text(u.page, u.face(medium, 32), o.name, (b.Min.X+b.Max.X)/2, r.Min.Y+tall/2+u.s(11), 1, ink)
		x = b.Min.X - u.s(14)
	}
	u.zones = append(u.zones, Zone{r, SetFigure})
	value(4, v.say("Aktivierungswort", "Wake word"), s.WakeWord, SetWakeWord)
	value(5, v.say("WLAN", "Wi-Fi"), s.WiFi, SetWiFi)
	if s.HasNear {
		toggle(6, v.say("Annäherung erkennen (Kamera)", "Notice somebody coming (camera)"), s.Near, SetNear)
	}
	setup := s.SetupPage
	if setup == "" {
		setup = v.say("Öffnen", "Open")
	}
	value(rows-2, v.say("Einrichtungsseite", "Setup page"), setup, SetPage)
	about, act := strings.Trim(s.JustAI+"  ·  "+s.Version, " ·"), ""
	if s.Update != "" {
		about, act = v.say("Update installieren: ", "Install update: ")+s.Update, SetUpdate
	}
	value(rows-1, "JustAI", about, act)
	u.zones = append(u.zones, Zone{done.Inset(-u.s(24)), Close})
}

func (u *UI) volumePill(v View) {
	r := image.Rect(u.w/2-u.s(230), u.s(36), u.w/2+u.s(230), u.s(100))
	pill(u.page, r, r.Dy()/2, panel)
	bar := image.Rect(r.Min.X+u.s(36), r.Min.Y+u.s(26), r.Max.X-u.s(36), r.Max.Y-u.s(26))
	pill(u.page, bar, bar.Dy()/2, track)
	bar.Max.X = bar.Min.X + max(bar.Dy(), int(clamp(v.Volume, 0, 1)*float64(bar.Dx())))
	pill(u.page, bar, bar.Dy()/2, white)
}

// pill fills r with rounded corners of radius rad.
func pill(dst *image.RGBA, r image.Rectangle, rad int, c color.RGBA) {
	in := r.Intersect(dst.Rect)
	k := float64(min(rad, r.Dx()/2, r.Dy()/2))
	mx, my := float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y+r.Max.Y)/2
	hw, hh := float64(r.Dx())/2-k, float64(r.Dy())/2-k
	for y := in.Min.Y; y < in.Max.Y; y++ {
		dy := max(math.Abs(float64(y)+0.5-my)-hh, 0)
		for x := in.Min.X; x < in.Max.X; x++ {
			dx := max(math.Abs(float64(x)+0.5-mx)-hw, 0)
			if a := clamp(k+0.5-math.Hypot(dx, dy), 0, 1); a > 0 {
				blend(dst.Pix[dst.PixOffset(x, y):], c, a)
			}
		}
	}
}

func frame(dst *image.RGBA, n int, c color.RGBA) {
	b, src := dst.Rect, image.NewUniform(c)
	for _, r := range []image.Rectangle{{b.Min, image.Pt(b.Max.X, n)}, {image.Pt(0, b.Max.Y-n), b.Max}, {b.Min, image.Pt(n, b.Max.Y)}, {image.Pt(b.Max.X-n, 0), b.Max}} {
		draw.Draw(dst, r, src, image.Point{}, draw.Src)
	}
}

// shrink is src at a smaller size, each pixel the mean of those it covers.
func shrink(src *image.RGBA, to image.Rectangle) *image.RGBA {
	dst, w, h := image.NewRGBA(to), src.Rect.Dx(), src.Rect.Dy()
	for y := range to.Dy() {
		y0, y1 := y*h/to.Dy(), max((y+1)*h/to.Dy(), y*h/to.Dy()+1)
		for x := range to.Dx() {
			x0, x1 := x*w/to.Dx(), max((x+1)*w/to.Dx(), x*w/to.Dx()+1)
			var sum [4]int
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					for c := range sum {
						sum[c] += int(src.Pix[sy*src.Stride+sx*4+c])
					}
				}
			}
			for c := range sum {
				dst.Pix[y*dst.Stride+x*4+c] = uint8(sum[c] / ((y1 - y0) * (x1 - x0)))
			}
		}
	}
	return dst
}
