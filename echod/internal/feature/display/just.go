//go:build !dot && !spot

package display

import (
	"context"
	"image"
	"log/slog"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/assistant"
	"github.com/HuskerMinion/techo5/echod/internal/feature/firmware"
	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
	"github.com/HuskerMinion/techo5/echod/internal/feature/justlink"
	"github.com/HuskerMinion/techo5/echod/internal/feature/media"
	"github.com/HuskerMinion/techo5/echod/internal/feature/mute"
	"github.com/HuskerMinion/techo5/echod/internal/feature/page"
	"github.com/HuskerMinion/techo5/echod/internal/feature/phone"
	"github.com/HuskerMinion/techo5/echod/internal/feature/presence"
	"github.com/HuskerMinion/techo5/echod/internal/feature/recipe"
	"github.com/HuskerMinion/techo5/echod/internal/feature/remind"
	"github.com/HuskerMinion/techo5/echod/internal/feature/ring"
	"github.com/HuskerMinion/techo5/echod/internal/feature/setup"
	"github.com/HuskerMinion/techo5/echod/internal/feature/timer"
	"github.com/HuskerMinion/techo5/echod/internal/feature/voice"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/camera"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/touch"
	"github.com/HuskerMinion/techo5/echod/internal/layout"
	"github.com/HuskerMinion/techo5/echod/internal/lib/justai"
	"github.com/HuskerMinion/techo5/echod/internal/lib/justui"
	"github.com/HuskerMinion/techo5/echod/internal/lib/safe"
	"github.com/HuskerMinion/techo5/echod/internal/lib/spectrum"
	"github.com/HuskerMinion/techo5/echod/internal/lib/wake"
)

// The screen of a device paired with JustAI (lib/justui): it stands in for the clock, the turn screens, the
// ringing page and the settings, and for the pages that are left out of it on purpose (the drawer, the
// dashboard, the deck, the clock styles). What waits for an answer here is still TECHO5's: a call, a
// browser to let in, the Wi-Fi pages, a camera, a notification, in JustAI's colors.
//
// It takes hold in four places: frame (justScene, justNext), renderer.draw (justPage) and gesture
// (justGesture). What it needs is in this file, just_sheets.go and just_now.go.

// justTheme is JustAI's colors, for the pages that are still TECHO5's.
var justTheme = preset("JustAI", 0x000000, 0x4f7cff, 0xffffff, 0xa8a8b0, 0x1e1e22)

// justWords are the wake words offered on the screen, those the device has.
var justWords = []string{wake.Justy, "alexa"}

// justScreen is what is kept between frames. zones and sliding are the touch goroutine's too, under d.mu.
type justScreen struct {
	ui      *justui.UI
	zones   []justui.Zone
	sliding string // the slider a finger is on
	follow  bool

	// alone is whether the last frame was the page and nothing over it, and whole when one was last
	// painted from edge to edge.
	alone bool
	whole time.Time

	// life is what Justy does between turns, mood the last of it, and touched and stroked the last finger
	// and the last one across him (under d.mu).
	// next is the next appointment as it is on the clock's page, worked out once a minute (nextEvent).
	next     string
	nextKey  string
	birthday bool // somebody has theirs today, by the same calendars

	// front is what is large in place of the clock, seek the place in the song a finger chose, shown until
	// seekUntil, and look where a finger was last, at lookAt (under d.mu).
	front     justFront
	seek      float64
	seekUntil time.Time
	look      image.Point
	lookAt    time.Time
	// phase is the last frame's, and big whether music was large on it: a finger can slide there.
	phase string
	big   string

	// listed is the recipe whose ingredients were put on the shopping list from the screen.
	listed string

	life             justui.Life
	mood             justui.Mood
	touched, stroked time.Time

	// strokeFrom and strokeAt are the vertical swipe that turned a page last (sameStroke).
	strokeFrom image.Point
	strokeAt   time.Time
}

const (
	// justDark is a room with its light off, in lux: these sensors read one as 0 to 2.
	justDark = 2.0
	// justNoise is a level of the microphone's that turns his head: somebody speaking up close, or a door.
	justNoise = 0.6
	// justTimerEnds is how long before a timer rings he cannot wait for it.
	justTimerEnds = 10 * time.Second
)

// justScene puts JustAI's page in s, unless something that waits for an answer has the screen.
func (d *Display) justScene(s *scene, now time.Time) {
	on := justOn() && !s.callPageUp() && !s.pin.open && !s.setupAsking && !s.showVideoAsk && !s.showVideo && s.portal == nil && !s.bt.Pairing &&
		s.qrscan == nil && !s.showWifi && s.camtest == nil && !s.showCamera
	d.mu.Lock()
	settings := s.showSheet
	follow := on && (settings || d.just.big == justui.BigMusic && s.phase == "idle") && !s.ring.any()
	was := d.just.follow
	d.just.follow = follow
	if !on {
		d.just.zones, d.just.sliding = nil, ""
	}
	night := d.nightGlow
	brightness := d.ceiling
	network := d.wifi.status.SSID
	touched, stroked, listed := d.just.touched, d.just.stroked, d.just.listed
	look, lookAt := d.just.look, d.just.lookAt
	d.mu.Unlock()
	if follow || was {
		touch.Get().SetFollow(follow)
	}
	if !on {
		return
	}
	// None of these are part of it; what they would draw over the page, or keep of it, goes too.
	s.redClock, s.showDrawer, s.appsPop, s.streaming = false, false, false, false
	s.photoHide, s.showSheet = nil, false
	d.mu.Lock()
	d.clockUp, d.deckDrawn, d.clockDrawn = false, "", ""
	d.mu.Unlock()

	german := strings.HasPrefix(screenLang(), "de")
	say := func(de, en string) string {
		if german {
			return de
		}
		return en
	}
	c := config.Get()
	v := &justui.View{Now: now, German: german, Figure: c.JustUI.Shown(), Clock: clockHM(now), Night: night,
		Muted: s.muted, Weather: wholeDegrees(s.weather.Temp), Heard: s.heard, Reply: s.reply, Said: s.said,
		ShowVolume: s.showVolume && !settings, Look: look, LookAt: lookAt}
	if s.volumeOf > 0 {
		v.Volume = float64(s.volume) / float64(s.volumeOf)
	}
	if s.linkDown != "" && !wifiHere() {
		v.Unreachable = say("Kein WLAN", "No Wi-Fi")
	}
	if a := s.alarms.NextAlarm; a != nil && a.At.Sub(now) < 24*time.Hour {
		v.Alarm = clockText(a.At)
	}
	for _, t := range s.timers {
		v.Timers = append(v.Timers, justui.Timer{Name: t.Name, Left: t.Left, Total: t.Total, Paused: !t.Active, Ours: justOurs(t)})
	}
	if s.playing || s.paused {
		title := s.radio.Title
		if title == "" {
			title = s.radio.Now
		}
		if title == "" {
			title = say("Musik", "Music")
		}
		v.Music = &justui.Music{Title: title, Artist: s.radio.Artist, Playing: s.playing && !s.paused}
	}
	d.justLarge(v, s, now)
	v.ShowVolume = v.ShowVolume && !(v.Big == justui.BigMusic && s.phase == "idle") // it has its own there
	if s.phase == "listening" && d.just.phase != s.phase {
		justAnother()
	}
	d.just.phase = s.phase
	d.mu.Lock()
	d.just.big = v.Big
	d.mu.Unlock()
	if s.showReminder {
		v.Reminder = &justui.Reminder{Text: s.reminder.Label, At: clockText(s.reminder.At.Local())}
		s.showReminder = false // it has a page here, not a card
	}
	v.Next = d.nextEvent(now, german)
	d.justSheet(v, now)
	dish, cooking := recipe.Open()
	if cooking {
		step, _ := dish.Now()
		v.Recipe = &justui.Recipe{Title: dish.Title, Servings: dish.Servings, Ingredients: dish.Ingredients,
			At: dish.At, Steps: len(dish.Steps), Text: step.Text, Wait: step.Wait}
		if home.Get().ShoppingList() != "" {
			v.Recipe.ToList = say("Auf die Einkaufsliste", "To the shopping list")
			if listed == dish.Title {
				v.Recipe.ToList = say("Steht auf der Liste ✓", "On the list ✓")
			}
		}
		if slices.ContainsFunc(s.timers, func(t timer.Countdown) bool { return t.Name == stepName(dish) }) {
			v.Recipe.Wait = 0 // it runs
		}
	}
	switch s.phase {
	case "listening":
		v.Mood, v.Level = justui.Listening, loudest(spectrum.Mic, now)
	case "thinking":
		v.Mood = justui.Thinking
		if m, up := justNod(now); up {
			v.Mood = m
		}
	case "replying", "lingering":
		v.Mood, v.Level = justui.Speaking, loudest(spectrum.Speaker, now)
		if s.reply == "" && s.heard == "" && s.failed == "" {
			v.Mood = justui.Resting
			if m, up := justNod(now); up {
				v.Mood = m
			}
		}
		justPicture(v)
		if s.failed != "" {
			v.Mood = justui.Confused
			v.Failed = say("JustAI ist gerade nicht erreichbar", "JustAI cannot be reached right now")
			if s.failed == voice.FailedError {
				v.Failed = say("Das hat nicht geklappt", "That did not work")
			}
		}
	}
	lux, lit := roomLux()
	sig := justui.Signals{Now: now, Busy: v.Mood != justui.Resting || s.ring.any() || settings || v.Reminder != nil, Speaking: v.Mood == justui.Speaking,
		Failed: v.Mood == justui.Confused, Night: night && !cooking, Timer: cooking, Muted: s.muted, Offline: v.Unreachable != "",
		Music: v.Music != nil && v.Music.Playing, Cold: freezing(s.weather.Temp), Dark: lux <= justDark, LightKnown: lit,
		Near: presence.Present(), Touched: touched, Stroked: stroked}
	for _, t := range s.timers {
		sig.Timer = true
		sig.TimerEnds = sig.TimerEnds || t.Active && t.Left <= justTimerEnds
	}
	justWears(v, &sig, s.weather.Condition, cooking, len(s.timers) > 0, d.just.birthday)
	if !sig.Busy && !sig.Music {
		sig.Noise = loudest(spectrum.Mic, now) >= justNoise
	}
	if m := d.just.life.Mood(sig); !sig.Busy {
		if m != d.just.mood {
			slog.Info("Justy's mood", "mood", m, "lux", lux, "near", sig.Near)
		}
		v.Mood, d.just.mood = m, m
		v.Greets = d.just.life.Greets(now)
	}
	if s.ring.any() {
		v.Ring = &justui.Ring{Snooze: s.ring.snoozable}
		switch {
		case s.ring.timer != "":
			v.Ring.Title = s.ring.timer
			if !namesTimer(v.Ring.Title) {
				v.Ring.Title = say("Timer ", "Timer ") + v.Ring.Title
			}
		case s.ring.alarm != nil && s.ring.alarm.Label != "":
			v.Ring.Title = s.ring.alarm.Label
		default:
			v.Ring.Title = say("Wecker", "Alarm")
		}
	} else if settings {
		if network == "" {
			network = say("Nicht verbunden", "Not connected")
		}
		v.Settings = &justui.Settings{
			Volume: float64(media.Get().Volume()) / media.VolumeSteps, Brightness: float64(brightness) / 100,
			Microphone: !s.muted, WakeWord: justWord(), WiFi: network,
			JustAI: strings.TrimPrefix(justai.Server(c.Realtime.Endpoint), "https://"),
			Near:   c.Presence.On, HasNear: camera.Available(),
			Version: layout.Version, Update: firmware.Get().Offered(),
		}
		if setup.Get().On() {
			v.Settings.SetupPage = setupURL()
		}
	}
	s.just = v
}

// stepName is what the timer of a recipe's step is called.
func stepName(r recipe.Recipe) string {
	if strings.HasPrefix(screenLang(), "de") {
		return "Schritt " + strconv.Itoa(r.At)
	}
	return "Step " + strconv.Itoa(r.At)
}

// wholeDegrees is a temperature without its decimals: "7.9°" is "8°".
func wholeDegrees(t string) string {
	end := strings.LastIndexAny(t, "0123456789") + 1
	f, err := strconv.ParseFloat(strings.Replace(t[:end], ",", ".", 1), 64)
	if err != nil {
		return t
	}
	return strconv.Itoa(int(math.Round(f))) + t[end:]
}

// freezing is whether a temperature is below 0 °C, as it is written.
func freezing(t string) bool {
	end := strings.LastIndexAny(t, "0123456789") + 1
	f, err := strconv.ParseFloat(strings.Replace(t[:end], ",", ".", 1), 64)
	if err != nil {
		return false
	}
	if strings.Contains(strings.ToUpper(t[end:]), "F") {
		return f < 32
	}
	return f < 0
}

// wifiHere is whether the device has its network, whatever it knows of Home Assistant.
func wifiHere() bool { return linkLook(&linkWifi) }

// loudest is how loud m is now, 0 to 1.
func loudest(m *spectrum.Analyzer, now time.Time) float64 {
	level, _ := m.Bands(eqBands, now)
	return slices.Max(level)
}

// justWord is the wake word in force, as it is said.
func justWord() string {
	active := voice.Get().ActiveWakeWords()
	if len(active) == 0 {
		return "–"
	}
	if m, ok := wake.Find(wake.Lib().AssistantModels(), active[0]); ok {
		return m.Phrase
	}
	return active[0]
}

// justNextWord is the wake word offered after the one in force, "" when there is no other.
func justNextWord() string {
	models, now := wake.Lib().AssistantModels(), ""
	if active := voice.Get().ActiveWakeWords(); len(active) > 0 {
		now = active[0]
	}
	var have []string
	for _, id := range justWords {
		if _, ok := wake.Find(models, id); ok {
			have = append(have, id)
		}
	}
	if len(have) == 0 {
		return ""
	}
	next := have[(slices.Index(have, now)+1)%len(have)]
	if next == now {
		return ""
	}
	return next
}

// justPage draws JustAI's page and keeps where a finger means something on it.
func (d *Display) justPage(r *renderer, s scene) {
	if d.just.ui == nil {
		d.just.ui = justui.New(r.w, r.h)
	}
	// Only what moved is painted while nothing else touches the canvas; now and then all of it, so that
	// whatever this overlooks is gone again in a second.
	if alone := justAlone(s); !alone || !d.just.alone || s.now.Sub(d.just.whole).Abs() >= time.Second {
		d.just.ui.Forget()
		d.just.alone, d.just.whole = alone, s.now
	}
	zones := d.just.ui.Draw(r.dst, *s.just)
	if c := d.just.ui.Changed(); d.dev != nil && c != r.dst.Rect {
		d.dev.Only(c.Min.X, c.Max.X)
	}
	d.mu.Lock()
	d.just.zones = zones
	d.mu.Unlock()
}

// justAlone is whether s has nothing that is drawn over JustAI's page.
func justAlone(s scene) bool {
	light, words := cueOver(s)
	return !light && !words && !s.announceRecording && !s.showAnnouncement && !s.showReminder && !s.showNotification && s.popup == nil &&
		!s.updateActive && !s.streaming && s.call.Phase == phone.Idle
}

// sameStroke is whether g is the finger that turned the page a moment ago, still going: a vertical swipe
// comes once per notch, all from where it began.
func (d *Display) sameStroke(g touch.Gesture) bool {
	if g.Kind != touch.SwipeUp && g.Kind != touch.SwipeDown {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	from, now := image.Pt(g.X, g.Y), time.Now()
	same := from == d.just.strokeFrom && now.Sub(d.just.strokeAt) < time.Second
	d.just.strokeFrom, d.just.strokeAt = from, now
	return same
}

// justGesture is a finger on JustAI's page. It reports false when the page is not up.
func (d *Display) justGesture(g touch.Gesture) bool {
	d.mu.Lock()
	zones, sheet, idle := d.just.zones, d.sheet, d.view.Phase == "idle"
	sliding, big := d.just.sliding, d.just.big
	if g.Kind == touch.Release {
		d.just.sliding = ""
	}
	d.mu.Unlock()
	if zones == nil || !justOn() {
		return false
	}
	defer d.wake()
	d.mu.Lock()
	d.just.touched = time.Now()
	d.mu.Unlock()
	var zone justui.Zone
	for _, z := range slices.Backward(zones) {
		if image.Pt(g.X, g.Y).In(z.Rectangle) {
			zone = z
			break
		}
	}
	if sliding != "" && (g.Kind == touch.Drag || g.Kind == touch.Release) {
		// The finger may leave the bar's row: it is still on the bar.
		for _, z := range zones {
			if z.ID == sliding {
				d.justSlide(z, g.X, g.Kind == touch.Release)
			}
		}
		return true
	}
	page.Touched()
	if s, open := page.Open(); open && !sheet && idle && s.Kind != "" {
		if way := map[touch.Kind]string{touch.SwipeLeft: justui.Forward, touch.SwipeUp: justui.Forward,
			touch.SwipeRight: justui.Backward, touch.SwipeDown: justui.Backward}[g.Kind]; way != "" &&
			!(g.Kind == touch.SwipeDown && g.Y < topEdge) {
			if d.sameStroke(g) {
				return true
			}
			switch {
			case slices.ContainsFunc(zones, func(z justui.Zone) bool { return z.ID == way }):
				d.justTap(justui.Zone{ID: way}, g.X)
			case g.Kind == touch.SwipeLeft:
				turnSheet(1)
			case g.Kind == touch.SwipeRight:
				turnSheet(-1)
			}
			return true
		}
	}
	switch g.Kind {
	case touch.Hold:
		if justSlides(zone.ID) {
			d.mu.Lock()
			d.just.sliding = zone.ID
			d.mu.Unlock()
		} else if g.Moved && !sheet {
			touch.Get().Unfollow() // a swipe beside the sliders is one
		}
	case touch.SwipeLeft, touch.SwipeRight:
		if _, cooking := recipe.Open(); cooking && !sheet && zone.ID != justui.Talk {
			if g.Kind == touch.SwipeLeft {
				recipe.Turn(1)
			} else {
				recipe.Turn(-1)
			}
		} else if !sheet && idle && g.Kind == touch.SwipeLeft {
			d.firstSheet() // from Justy too: that is where a finger going left begins
		} else if !sheet && idle && big != "" && zone.ID != justui.Talk {
			d.justBig("")
		} else if zone.ID == justui.Talk {
			d.mu.Lock()
			d.just.stroked = time.Now()
			d.mu.Unlock()
		}
	case touch.SwipeDown:
		if !sheet && idle && g.Y < topEdge {
			d.askFirst(func() { d.showSheet(true) })
		} else if !sheet {
			swipeVolume(-1)
		}
	case touch.SwipeUp:
		if !sheet {
			swipeVolume(+1)
		}
	case touch.Tap:
		if zone.ID != justui.Talk {
			d.justLook(g.X, g.Y)
		}
		d.justTap(zone, g.X)
	}
	return true
}

// listing notes the recipe whose ingredients go on the shopping list, and reports whether they do for the
// first time.
func (d *Display) listing(title string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	was := d.just.listed
	d.just.listed = title
	return was != title
}

func (d *Display) justTap(z justui.Zone, x int) {
	if uid, ok := strings.CutPrefix(z.ID, justui.Tick); ok {
		if p, open := page.Open(); open && p.Kind == page.List {
			safe.Go("tick off from the screen", func() {
				if err := home.Get().CompleteTodo(p.Entity, uid); err != nil {
					slog.Warn("ticking off failed", "err", err)
				}
			})
		}
		return
	}
	if d.justNowTap(z, x) {
		return
	}
	switch z.ID {
	case justui.Talk:
		tapStartsTurn()
	case justui.Stop:
		switch {
		case d.ringing(time.Now()).any():
			d.stopRing()
		case d.answerUp(time.Now()):
			d.clearAnswer()
		default:
			voice.Get().Cancel()
		}
	case justui.PlayPause:
		d.toggleMusic()
	case justui.NextPage:
		recipe.Turn(1)
	case justui.PreviousPage:
		recipe.Turn(-1)
	case justui.ReminderDone:
		safe.Go("reminder from the screen", func() { remind.Get().Stop() })
	case justui.ReminderLater:
		if r, up := remind.Get().Showing(); up {
			safe.Go("reminder from the screen", func() {
				if !justlink.Get().Later(r.ID, justlink.Snooze) {
					remind.Get().Stop() // one of the device's own, which cannot wait
				}
			})
		}
	case justui.OpenAgenda:
		home.Get().FreshenCalendar()
		page.Show(page.Page{Kind: page.Agenda})
	case justui.ClosePage:
		page.Close()
	case justui.Forward:
		page.Turn(1)
	case justui.Backward:
		page.Turn(-1)
	case justui.NextList:
		if !turnSheet(1) {
			d.firstSheet()
		}
	case justui.ToList:
		r, ok := recipe.Open()
		if !ok || !d.listing(r.Title) {
			break
		}
		safe.Go("ingredients from the screen", func() {
			if _, err := assistant.IngredientsToList(nil); err != nil {
				slog.Warn("putting the ingredients on the list failed", "err", err)
				d.listing("")
			}
			d.wake()
		})
	case justui.CloseRecipe:
		recipe.Close()
	case justui.StepTimer:
		if r, ok := recipe.Open(); ok {
			if step, ok := r.Now(); ok && step.Wait > 0 {
				timer.Get().Start(stepName(r), step.Wait)
			}
		}
	case justui.Close:
		d.showSheet(false)
	case justui.SetVolume, justui.SetBrightness:
		d.justSlide(z, x, true)
	case justui.SetMicrophone:
		safe.Go("microphone from the screen", mute.Get().Toggle)
	case justui.SetFigure:
		next := justui.Orb
		if config.Get().JustUI.Shown() == justui.Orb {
			next = justui.Justy
		}
		if err := config.Set().JustUI().Figure(next); err != nil {
			slog.Error("saving the figure failed", "err", err)
		}
	case justui.SetWakeWord:
		if next := justNextWord(); next != "" {
			safe.Go("wake word from the screen", func() {
				voice.Get().ChooseWakeWord(next)
				d.wake()
			})
		}
	case justui.SetNear:
		on := !config.Get().Presence.On
		safe.Go("presence from the screen", func() {
			if on && !config.Get().Presence.ScreenOffSet {
				presence.Get().SetScreenOff(0) // it is there for Justy, not to put the screen out
			}
			presence.Get().SetOn(on)
			d.wake()
		})
	case justui.SetUpdate:
		safe.Go("update from the screen", func() { firmware.Get().Install(context.Background()) })
	case justui.SetPage:
		if setup.Get().On() {
			setup.Get().Close()
		} else {
			setup.Get().Open()
		}
		d.wake()
	case justui.SetWiFi:
		d.openWifi()
	}
}

// justSlide sets what z's slider is for to where the finger is; done is the finger lifting.
func (d *Display) justSlide(z justui.Zone, x int, done bool) {
	at := z.At(x)
	if z.ID == justui.MusicSeek {
		d.justSeek(at, done)
		return
	}
	if z.ID == justui.SetBrightness {
		// Never all the way down: the way back up has to be seen.
		d.apply(true, max(5, int(at*100+0.5)), done)
		return
	}
	step := int(at*media.VolumeSteps + 0.5)
	if step != media.Get().Volume() {
		media.Get().Set(step)
	}
}

// justRing is a tap while a timer or an alarm rings on JustAI's page.
func (d *Display) justRing(g touch.Gesture) bool {
	d.mu.Lock()
	zones := d.just.zones
	d.mu.Unlock()
	if zones == nil || !justOn() || phone.Get().State().Phase != phone.Idle {
		return false
	}
	for _, z := range slices.Backward(zones) {
		if z.ID == justui.Snooze && image.Pt(g.X, g.Y).In(z.Rectangle) {
			ring.Accept()
			return true
		}
	}
	d.stopRing()
	return true
}
