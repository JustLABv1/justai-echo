//go:build !dot && !spot

package display

import (
	"context"
	"fmt"
	"image"
	"log/slog"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
	"github.com/HuskerMinion/techo5/echod/internal/feature/media"
	"github.com/HuskerMinion/techo5/echod/internal/feature/page"
	"github.com/HuskerMinion/techo5/echod/internal/feature/picture"
	"github.com/HuskerMinion/techo5/echod/internal/feature/timer"
	"github.com/HuskerMinion/techo5/echod/internal/feature/voice"
	"github.com/HuskerMinion/techo5/echod/internal/lib/hass"
	"github.com/HuskerMinion/techo5/echod/internal/lib/justui"
	"github.com/HuskerMinion/techo5/echod/internal/lib/safe"
)

// What JustAI's screen shows of what goes on: the music and the timer in place of the clock, the weather, a
// picture with an answer, and what Justy makes of it.

const (
	// justQuiet is how long paused music stays large, and justAnew how long none played for the next to be
	// new: between two songs there is a gap.
	justQuiet = 2 * time.Minute
	justAnew  = 10 * time.Second
	// justNods is how long he nods or shakes his head once a tool is through.
	justNods = 1300 * time.Millisecond
	// upNextEach is how often the songs to come are asked for while they are on the screen.
	upNextEach = 30 * time.Second
	upNextMost = 3
)

// justFront is what is large in place of the clock: what began last, unless it was put away.
type justFront struct {
	up                    string
	timers                map[string]bool
	noMusic, noTimer      bool // put away
	lastPlayed, lastMusic time.Time
}

func (f *justFront) pick(now time.Time, timers []timer.Countdown, playing, paused, night bool) string {
	if playing && now.Sub(f.lastMusic) > justAnew {
		f.up, f.noMusic = justui.BigMusic, false
	}
	if playing || paused {
		f.lastMusic = now
	}
	if playing {
		f.lastPlayed = now
	}
	have := make(map[string]bool, len(timers))
	for _, t := range timers {
		if have[t.ID] = true; !f.timers[t.ID] {
			f.up, f.noTimer = justui.BigTimer, false
		}
	}
	f.timers = have
	music := (playing || paused && now.Sub(f.lastPlayed) < justQuiet) && !f.noMusic && !night
	clock := len(timers) > 0 && !f.noTimer
	switch {
	case music && (f.up == justui.BigMusic || !clock):
		return justui.BigMusic
	case clock:
		return justui.BigTimer
	}
	return ""
}

func (f *justFront) open(what string, now time.Time) {
	f.up = what
	if what == justui.BigMusic {
		f.noMusic, f.lastPlayed = false, now // paused, it has its two minutes again
	} else {
		f.noTimer = false
	}
}

func (f *justFront) clock() { f.noMusic, f.noTimer = true, true }

// justBig makes one of them large, or neither.
func (d *Display) justBig(what string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if what == "" {
		d.just.front.clock()
	} else {
		d.just.front.open(what, time.Now())
	}
}

// justLarge is what the page large in place of the clock needs besides what the clock shows.
func (d *Display) justLarge(v *justui.View, s *scene, now time.Time) {
	d.mu.Lock()
	v.Big = d.just.front.pick(now, s.timers, s.playing && !s.paused, s.paused, v.Night)
	seek, until := d.just.seek, d.just.seekUntil
	d.mu.Unlock()
	if v.Big != justui.BigMusic || v.Music == nil {
		return
	}
	m, rd := v.Music, s.radio
	m.Album, m.Cover = rd.Album, rd.Thumb
	if m.Cover != nil {
		m.CoverKey = fmt.Sprintf("%s %p", rd.Title, m.Cover)
	}
	m.Volume = float64(media.Get().Volume()) / media.VolumeSteps
	m.CanSkip = followingRoom() || skipReaches() || len(rd.Stations) > 1 && stationIndex(rd) >= 0
	d.spokenWord(rd, s.paused, now) // asks Music Assistant what it plays, which seekable goes by
	if pos, ok := home.TrackPosition(rd); ok && pos.Dur > 0 {
		if !m.Playing {
			pos.Rate = 0
		}
		m.At, m.Length = pos.Now(now), pos.Dur
		m.CanSeek = musicSeekRoute(rd, s.paused, pos).route == seekMusic
		if now.Before(until) {
			m.At = time.Duration(seek * float64(pos.Dur))
		}
	}
	m.Next = d.upNext(rd, now)
}

// coming is the songs after the one playing, as Music Assistant last had them.
var coming struct {
	sync.Mutex
	key    string
	at     time.Time
	asking bool
	songs  []string
}

// upNext is the songs after rd. It does not wait: they are asked for, and the screen is woken.
func (d *Display) upNext(rd home.Radio, now time.Time) []string {
	c, set := libClient()
	_, queue := spokenWhere()
	if !set || !rd.MA || rd.Followed || rd.Title == "" || queue == "" {
		return nil
	}
	key := queue + "\x00" + rd.Title
	coming.Lock()
	defer coming.Unlock()
	if coming.key != key {
		coming.key, coming.at, coming.songs = key, time.Time{}, nil
	}
	if !coming.asking && now.Sub(coming.at) >= upNextEach {
		coming.asking = true
		safe.Go("the songs to come", func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			all, err := c.Queue(ctx, queue, upNextMost+2)
			if err != nil {
				slog.Info("the songs to come are not known", "err", err)
			}
			var names []string
			for _, e := range all {
				names = append(names, e.Name)
			}
			coming.Lock()
			if coming.key == key {
				coming.songs, coming.at = songsAfter(names, rd.Title), time.Now()
			}
			coming.asking = false
			coming.Unlock()
			d.wake()
		})
	}
	return coming.songs
}

// songsAfter is what comes after title in a queue read from the song playing on. The queue can be a song
// behind for a moment.
func songsAfter(queue []string, title string) []string {
	if len(queue) == 0 {
		return nil
	}
	at := slices.IndexFunc(queue, func(n string) bool { return strings.EqualFold(n, title) })
	queue = queue[max(at, 0)+1:]
	return queue[:min(len(queue), upNextMost)]
}

// justWears is what Justy has on for what goes on, and the signals for how he takes the weather.
func justWears(v *justui.View, sig *justui.Signals, condition string, cooking, timers, birthday bool) {
	frost := sig.Cold
	switch condition {
	case "rainy", "pouring", "lightning-rainy", "snowy-rainy", "hail":
		sig.Rain = true
	case "sunny":
		sig.Sun = !frost
	}
	sig.Storm = strings.HasPrefix(condition, "lightning")
	sig.Birthday = birthday
	v.Wears = justui.Wears{Umbrella: sig.Rain, Shades: sig.Sun, ChefHat: cooking, Headphones: sig.Music, EggTimer: timers, Birthday: birthday}
}

// justNod is his head once a tool has done something, or could not.
func justNod(now time.Time) (justui.Mood, bool) {
	at, well := voice.LastAct()
	if since := now.Sub(at); at.IsZero() || since < 0 || since > justNods {
		return justui.Resting, false
	}
	if well {
		return justui.Nodding, true
	}
	return justui.Shaking, true
}

// justPicture is the picture that goes with the answer.
func justPicture(v *justui.View) {
	if p, ok := picture.Now(); ok {
		v.Picture = &justui.Picture{Image: p.Image, Key: p.URL, Name: p.Name, Whose: "Wikipedia"}
	}
}

// justAnother is what goes when somebody asks something else.
func justAnother() {
	picture.Clear()
	if p, open := page.Open(); open && p.Kind == page.Weather {
		page.Close()
	}
}

const (
	skyDays  = 5
	skyHours = 6
	skyEach  = 2 // hours from one to the next
)

// justForecast is the weather, of the place asked for or here.
func justForecast(p page.Page, now time.Time, german bool) *justui.Forecast {
	if t := p.There; t != nil {
		return &justui.Forecast{Place: t.Place, Condition: t.Condition, Temp: wholeDegrees(t.Temp), Days: skyByDay(t.Days, now, german), Read: true}
	}
	h := home.Get()
	w := h.Weather()
	return &justui.Forecast{Condition: w.Condition, Temp: wholeDegrees(w.Temp), Read: w.Condition != "" || !hass.Get().Ready(),
		Hours: skyByHour(h.HourlyForecast(), now, german), Days: skyByDay(h.Forecast(), now, german)}
}

func degrees(f float64) string { return strconv.Itoa(int(math.Round(f))) + "°" }

func skyByHour(all []hass.Day, now time.Time, german bool) []justui.Sky {
	var out []justui.Sky
	var last time.Time
	for _, h := range all {
		if !h.When.After(now) || !h.HasHigh || !last.IsZero() && h.When.Sub(last) < skyEach*time.Hour {
			continue
		}
		last = h.When
		at := h.When.In(now.Location())
		when := at.Format("3 PM")
		if clock24.Load() {
			when = at.Format("15:04")
			if german {
				when = at.Format("15") + " Uhr"
			}
		}
		if out = append(out, justui.Sky{When: when, Condition: h.Condition, Temp: degrees(h.High), Rain: h.Rain}); len(out) == skyHours {
			break
		}
	}
	return out
}

var (
	germanDays  = [...]string{"Sonntag", "Montag", "Dienstag", "Mittwoch", "Donnerstag", "Freitag", "Samstag"}
	justDayOnly = func(t time.Time) time.Time {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	}
)

// skyByDay is the days from today on. Some services give a day and its night apart: the night has its low.
func skyByDay(all []hass.Day, now time.Time, german bool) []justui.Sky {
	var out []justui.Sky
	var last time.Time
	today := justDayOnly(now)
	for _, d := range all {
		day := justDayOnly(d.When.In(now.Location()))
		if day.Before(today) {
			continue
		}
		if len(out) > 0 && day.Equal(last) {
			if at := &out[len(out)-1]; d.Night && at.Low == "" && d.HasLow {
				at.Low = degrees(d.Low)
			} else if d.Night && at.Low == "" && d.HasHigh {
				at.Low = degrees(d.High)
			}
			continue
		}
		if len(out) == skyDays {
			break
		}
		s := justui.Sky{Condition: d.Condition, Rain: d.Rain}
		switch {
		case day.Equal(today) || day.Equal(today.AddDate(0, 0, 1)):
			s.When = dayName(day, now, german)
		case german:
			s.When = germanDays[day.Weekday()]
		default:
			s.When = day.Weekday().String()
		}
		if d.HasHigh {
			s.Temp = degrees(d.High)
		}
		if d.HasLow {
			s.Low = degrees(d.Low)
		}
		out, last = append(out, s), day
	}
	return out
}

// birthdayIn is whether one of today's all-day events is a birthday.
func birthdayIn(events []hass.Event, now time.Time) bool {
	return slices.ContainsFunc(events, func(e hass.Event) bool {
		s := strings.ToLower(e.Summary)
		return e.AllDay && !e.Start.After(now) && e.End.After(now) && (strings.Contains(s, "geburtstag") || strings.Contains(s, "birthday"))
	})
}

// justOwnTimer is the timer that is large, if it is the device's own: another's is changed where it was set.
func justOwnTimer(now time.Time) (timer.Countdown, bool) {
	all := justTimers(now)
	if len(all) == 0 || !justOurs(all[0]) {
		return timer.Countdown{}, false
	}
	return all[0], true
}

func justOurs(t timer.Countdown) bool { return t.Local && !t.Silent }

var justTimers = func(now time.Time) []timer.Countdown { return timer.Get().List(now) }

// justNowTap is a finger on what these pages have on them. It reports false for anything else.
func (d *Display) justNowTap(z justui.Zone, x int) bool {
	change := func(do func(t timer.Countdown) error) {
		t, ok := justOwnTimer(time.Now())
		if !ok {
			return
		}
		if err := do(t); err != nil {
			slog.Info("the timer stays as it is", "err", err)
		}
	}
	switch z.ID {
	case justui.ToClock:
		d.justBig("")
	case justui.OpenMusic:
		d.justBig(justui.BigMusic)
	case justui.OpenTimer:
		d.justBig(justui.BigTimer)
	case justui.OpenWeather:
		page.Show(page.Page{Kind: page.Weather})
	case justui.MusicNext:
		d.skipMusic(1)
	case justui.MusicPrevious:
		d.skipMusic(-1)
	case justui.MusicSeek:
		d.justSlide(z, x, true)
	case justui.TimerMore:
		change(func(t timer.Countdown) error { return timer.Get().Adjust(t.ID, time.Minute) })
	case justui.TimerPause:
		change(func(t timer.Countdown) error {
			if t.Active {
				return timer.Get().Pause(t.ID)
			}
			return timer.Get().Resume(t.ID)
		})
	case justui.TimerStop:
		change(func(t timer.Countdown) error { timer.Get().Cancel(t.ID); return nil })
	default:
		return false
	}
	return true
}

// justSeek is a finger on the song's bar: the bar goes with it, and the song once it lifts.
func (d *Display) justSeek(at float64, done bool) {
	d.mu.Lock()
	d.just.seek, d.just.seekUntil = at, time.Now().Add(3*time.Second) // until the player says so itself
	d.mu.Unlock()
	if !done {
		return
	}
	if pos, ok := home.TrackPosition(radioNow()); ok && pos.Dur > 0 {
		musicSeek(time.Duration(at * float64(pos.Dur)))
	}
}

// justSlides is whether a zone is a slider.
func justSlides(id string) bool {
	return id == justui.SetVolume || id == justui.SetBrightness || id == justui.MusicSeek
}

// justLook has his eyes go to where a finger was.
func (d *Display) justLook(x, y int) {
	d.mu.Lock()
	d.just.look, d.just.lookAt = image.Pt(x, y), time.Now()
	d.mu.Unlock()
}
