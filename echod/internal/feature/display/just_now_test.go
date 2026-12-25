//go:build !dot && !spot

package display

import (
	"image"
	"slices"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
	"github.com/HuskerMinion/techo5/echod/internal/feature/page"
	"github.com/HuskerMinion/techo5/echod/internal/feature/timer"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/touch"
	"github.com/HuskerMinion/techo5/echod/internal/lib/hass"
	"github.com/HuskerMinion/techo5/echod/internal/lib/justui"
)

func TestWhatIsLarge(t *testing.T) {
	f, now := &justFront{}, time.Date(2026, 3, 11, 12, 0, 0, 0, time.UTC)
	one, two := []timer.Countdown{{ID: "a"}}, []timer.Countdown{{ID: "a"}, {ID: "b"}}
	step := func(what string, after time.Duration, timers []timer.Countdown, playing, paused, night bool, want string) {
		t.Helper()
		now = now.Add(after)
		if got := f.pick(now, timers, playing, paused, night); got != want {
			t.Errorf("%s: %q is large, want %q", what, got, want)
		}
	}
	step("nothing", 0, nil, false, false, false, "")
	step("music from before the start, paused", time.Second, nil, false, true, false, "")
	step("no music", time.Minute, nil, false, false, false, "")
	step("music", time.Minute, nil, true, false, false, justui.BigMusic)
	step("a timer", time.Second, one, true, false, false, justui.BigTimer)
	f.open(justui.BigMusic, now)
	step("the music tapped", time.Second, one, true, false, false, justui.BigMusic)
	f.clock()
	step("to the clock", time.Second, one, true, false, false, "")
	step("between two songs", 3*time.Second, one, false, false, false, "")
	step("the next song", 3*time.Second, one, true, false, false, "")
	step("another timer", time.Second, two, true, false, false, justui.BigTimer)
	step("the timers are over", time.Second, nil, true, false, false, "")
	f.open(justui.BigMusic, now)
	step("the music again", time.Second, nil, true, false, false, justui.BigMusic)
	step("at night", time.Second, nil, true, false, true, "")
	step("paused", time.Second, nil, false, true, false, justui.BigMusic)
	step("paused for long", 3*time.Minute, nil, false, true, false, "")
	f.open(justui.BigMusic, now)
	step("paused and tapped", time.Second, nil, false, true, false, justui.BigMusic)
}

func TestMusicOnTheScreen(t *testing.T) {
	d := pairJustAI(t)
	playing := scene{playing: true, radio: home.Radio{Title: "Ein Lied", Artist: "Eine Band", Album: "Ein Album", Thumb: image.NewRGBA(image.Rect(0, 0, 40, 40))}}
	s := d.justFrame(t, playing)
	if s.just.Big != justui.BigMusic || s.just.Music.Cover == nil || s.just.Music.Album == "" || !s.just.Wears.Headphones {
		t.Fatalf("%+v", s.just)
	}
	d.justGesture(touch.Gesture{Kind: touch.SwipeRight, X: 500, Y: 300})
	if s := d.justFrame(t, playing); s.just.Big != "" {
		t.Error("a swipe does not put it away")
	}
	i := slices.IndexFunc(d.just.zones, func(z justui.Zone) bool { return z.ID == justui.OpenMusic })
	if i < 0 {
		t.Fatal("no way back to the music")
	}
	at := d.just.zones[i].Rectangle
	d.justGesture(touch.Gesture{Kind: touch.Tap, X: (at.Min.X + at.Max.X) / 2, Y: (at.Min.Y + at.Max.Y) / 2})
	if s := d.justFrame(t, playing); s.just.Big != justui.BigMusic || s.just.LookAt.IsZero() {
		t.Errorf("tapped, it does not come back: %+v", s.just)
	}
	if got := songsAfter([]string{"Vorher", "Ein Lied", "Eins", "Zwei", "Drei", "Vier"}, "ein lied"); !slices.Equal(got, []string{"Eins", "Zwei", "Drei"}) {
		t.Errorf("%q come next", got)
	}
	if got := songsAfter([]string{"Autor - Ein Lied", "Eins"}, "Ein Lied"); !slices.Equal(got, []string{"Eins"}) {
		t.Errorf("%q come next", got)
	}
}

func TestTimerOnTheScreen(t *testing.T) {
	d := pairJustAI(t)
	run := timer.Countdown{ID: "x", Name: "Nudeln", Left: time.Minute, Total: 2 * time.Minute, Active: true, Local: true}
	s := d.justFrame(t, scene{timers: []timer.Countdown{run}})
	if s.just.Big != justui.BigTimer || !s.just.Wears.EggTimer || s.just.Timers[0].Total != 2*time.Minute {
		t.Fatalf("%+v", s.just)
	}
	has := func(id string) bool {
		return slices.ContainsFunc(d.just.zones, func(z justui.Zone) bool { return z.ID == id })
	}
	if !has(justui.TimerStop) {
		t.Error("the device's own timer has no buttons")
	}
	run.ID, run.Local = "y", false
	d.justFrame(t, scene{timers: []timer.Countdown{run}})
	if has(justui.TimerStop) {
		t.Error("one of Home Assistant's has")
	}
	id := timer.Get().Start("Tee", 5*time.Minute)
	t.Cleanup(func() { timer.Get().Cancel(id) })
	find := func() (c timer.Countdown, ok bool) {
		for _, c := range timer.Get().List(time.Now()) {
			if c.ID == id {
				return c, true
			}
		}
		return c, false
	}
	d.justNowTap(justui.Zone{ID: justui.TimerMore}, 0)
	if c, _ := find(); c.Left < 5*time.Minute+50*time.Second {
		t.Errorf("a minute more leaves %v", c.Left)
	}
	d.justNowTap(justui.Zone{ID: justui.TimerPause}, 0)
	if c, _ := find(); c.Active {
		t.Error("it does not pause")
	}
	d.justNowTap(justui.Zone{ID: justui.TimerPause}, 0)
	if c, _ := find(); !c.Active {
		t.Error("nor go on")
	}
	d.justNowTap(justui.Zone{ID: justui.TimerStop}, 0)
	if _, ok := find(); ok {
		t.Error("nor end")
	}
}

func TestWeatherOnTheScreen(t *testing.T) {
	d := pairJustAI(t)
	t.Cleanup(page.Close)
	page.Show(page.Page{Kind: page.Weather, There: &page.There{Place: "Rom", Condition: "sunny", Temp: "21°"}})
	if s := d.justFrame(t, scene{phase: "replying", reply: "In Rom scheint die Sonne."}); s.just.Forecast == nil || s.just.Forecast.Place != "Rom" {
		t.Fatalf("%+v", s.just)
	}
	d.justFrame(t, scene{phase: "listening"})
	if _, up := page.Open(); up {
		t.Error("asked something else, it is still up")
	}
	for c, want := range map[string]justui.Wears{"rainy": {Umbrella: true}, "sunny": {Shades: true}, "lightning-rainy": {Umbrella: true}, "cloudy": {}} {
		s := scene{}
		s.weather.Condition = c
		if got := d.justFrame(t, s).just.Wears; got != want {
			t.Errorf("%s: %+v", c, got)
		}
	}

	now := time.Date(2026, 3, 11, 12, 30, 0, 0, time.UTC)
	var hours []hass.Day
	for h := range 24 {
		hours = append(hours, hass.Day{When: now.Add(time.Duration(h)*time.Hour - 30*time.Minute), High: float64(h), HasHigh: true, Rain: -1})
	}
	if got := skyByHour(hours, now, true); len(got) != skyHours || got[0].Temp != "1°" || got[1].Temp != "3°" {
		t.Errorf("%+v", got)
	}
	at := func(d, h int) time.Time { return time.Date(2026, 3, d, h, 0, 0, 0, time.UTC) }
	days := skyByDay([]hass.Day{{When: at(10, 12)}, {When: at(11, 6), High: 8.4, HasHigh: true}, {When: at(11, 18), High: 2, HasHigh: true, Night: true},
		{When: at(12, 6), High: 9, Low: -0.2, HasHigh: true, HasLow: true}, {When: at(13, 6)}}, now, true)
	if len(days) != 3 || days[0].When != "Heute" || days[0].Temp != "8°" || days[0].Low != "2°" || days[1].Low != "0°" || days[2].When != "Freitag" {
		t.Errorf("%+v", days)
	}
}

func TestBirthdays(t *testing.T) {
	now := time.Date(2026, 3, 11, 12, 0, 0, 0, time.UTC)
	day := func(d int, s string, all bool) hass.Event {
		at := time.Date(2026, 3, d, 0, 0, 0, 0, time.UTC)
		return hass.Event{Summary: s, Start: at, End: at.AddDate(0, 0, 1), AllDay: all}
	}
	for want, e := range map[bool][]hass.Event{true: {day(11, "Urlaub", true), day(11, "Omas Geburtstag", true)},
		false: {day(12, "Geburtstag Opa", true), day(11, "Geburtstagsgeschenk kaufen", false)}} {
		if birthdayIn(e, now) != want {
			t.Errorf("%+v: %v", e, !want)
		}
	}
}
