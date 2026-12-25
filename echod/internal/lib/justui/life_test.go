package justui

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// In every mood that lasts he is still for a part of the time, no frame is waited with while he moves, and
// none is missed: what a frame every 100 ms would show is what is on the screen.
func TestJustyRests(t *testing.T) {
	for mood, r := range rhythms {
		t.Run(strconv.Itoa(int(mood)), func(t *testing.T) {
			t.Parallel()
			u, often := New(1280, 800), New(1280, 800)
			a, b := image.NewRGBA(image.Rect(0, 0, 1280, 800)), image.NewRGBA(image.Rect(0, 0, 1280, 800))
			start := time.Date(2026, 12, 23, 14, 32, 0, 0, time.UTC)
			frames, next, long := 0, start, 3*r.cycle
			for at := start; at.Sub(start).Seconds() < long; at = at.Add(100 * time.Millisecond) {
				v := View{Now: at, German: true, Figure: Justy, Clock: "14:32", Mood: mood}
				often.Draw(b, v)
				if u.Same(v) && !bytes.Equal(a.Pix, b.Pix) {
					t.Fatalf("mood %d, after %v he is said to look the same and does not", mood, at.Sub(start))
				}
				if at.Before(next) {
					if !bytes.Equal(a.Pix, b.Pix) {
						t.Fatalf("mood %d, after %v he moved while the screen was not drawn", mood, at.Sub(start))
					}
					continue
				}
				u.Draw(a, v)
				next = at.Add(u.Every(v))
				frames++
			}
			if most := int(3*(r.move*10+r.cycle-r.move)) + 45; frames > most {
				t.Errorf("mood %d: %d frames in %v seconds, more than %d", mood, frames, long, most)
			}
		})
	}
}

// What is drawn in part is what is drawn whole, whatever he does; by night he does nothing.
func TestMoodsDrawnInPart(t *testing.T) {
	for m := Resting; m <= lastMood; m++ {
		t.Run(strconv.Itoa(int(m)), func(t *testing.T) {
			t.Parallel()
			at := time.Date(2026, 12, 24, 14, 32, 0, 0, time.UTC)
			part, whole := New(1280, 800), New(1280, 800)
			a, b := image.NewRGBA(image.Rect(0, 0, 1280, 800)), image.NewRGBA(image.Rect(0, 0, 1280, 800))
			for n := range 50 {
				v := View{Now: at.Add(time.Duration(n) * 130 * time.Millisecond), Figure: Justy, Clock: "14:32"}
				if n > 5 && n < 40 {
					v.Mood = m
				}
				part.Draw(a, v)
				whole.Forget()
				whole.Draw(b, v)
				if !bytes.Equal(a.Pix, b.Pix) {
					t.Fatalf("mood %d, frame %d: drawn in part it differs", m, n)
				}
			}
		})
	}
}

func TestLife(t *testing.T) {
	now := time.Date(2026, 12, 24, 14, 0, 0, 0, time.UTC)
	var l Life
	s := Signals{LightKnown: true}
	mood := func() Mood { s.Now = now; return l.Mood(s) }
	pass := func(d time.Duration) Mood {
		var m Mood
		for end := now.Add(d); now.Before(end); now = now.Add(time.Second) {
			m = mood()
		}
		return m
	}
	is := func(what string, got, want Mood) {
		t.Helper()
		if got != want {
			t.Errorf("%s: mood %d, want %d", what, got, want)
		}
	}
	is("to begin with", mood(), Resting)
	is("after a while", pass(5*time.Minute), Drowsy)
	is("after some more", pass(2*time.Minute), Asleep)
	s.Noise = true
	is("at a noise", mood(), Peeking)
	is("while it goes on", pass(20*time.Second), Asleep)
	s.Noise = false
	s.Touched = now
	is("touched", mood(), Waking)
	is("then", pass(4*time.Second), Resting)
	s.Busy = true
	mood()
	s.Speaking = true
	mood()
	s.Busy, s.Speaking = false, false
	is("having answered", mood(), Happy)
	is("then", pass(4*time.Second), Resting)
	s.Busy, s.Speaking, s.Failed = true, true, true
	mood()
	s.Busy, s.Speaking, s.Failed = false, false, false
	is("having failed", mood(), Resting)
	s.Stroked = now
	is("stroked", mood(), Loved)
	pass(5 * time.Second)
	s.Music = true
	is("with music", pass(20*time.Minute), Dancing)
	s.Music = false
	s.Dark = true
	is("lights out", pass(40*time.Second), Resting)
	is("lights out for longer", pass(80*time.Second), Asleep)
	s.Dark = false
	is("light on", mood(), Waking)
	s.Timer = true
	is("with a timer he stays awake", pass(20*time.Minute), Resting)
	s.TimerEnds = true
	is("the timer about to ring", mood(), Excited)
	s.Timer, s.TimerEnds = false, false
	is("asleep", pass(7*time.Minute), Asleep)
	s.Near = true
	is("somebody comes", mood(), Waking)
	if l.Greets(now) {
		t.Error("he greets before he is awake")
	}
	is("and is greeted", func() Mood { pass(2 * time.Second); return mood() }(), Waving)
	if !l.Greets(now) {
		t.Error("no greeting")
	}
	s.Near = false
	pass(time.Minute)
	s.Near = true
	pass(5 * time.Second)
	if l.Greets(now) {
		t.Error("somebody back after a minute is greeted again")
	}
	s.Near, s.Muted = false, true
	is("microphone off", mood(), Asleep)
	s.Muted, s.Offline = false, true
	is("no network", mood(), Worried)
	s.Offline, s.Cold = false, true
	is("frost", mood(), Cold)
	s.Night = true
	s.Touched = now
	is("by night", mood(), Asleep)
}

// TestMoodSheet leaves a picture of every mood where JUSTUI_SHOTS says.
func TestMoodSheet(t *testing.T) {
	dir := os.Getenv("JUSTUI_SHOTS")
	if dir == "" {
		t.Skip("JUSTUI_SHOTS is not set")
	}
	cells := []struct {
		name string
		mood Mood
		at   time.Duration
	}{
		{"Wach", Resting, 3 * time.Second}, {"Schaut sich um", Resting, 21600 * time.Millisecond}, {"Neugierig", Curious, 1100 * time.Millisecond}, {"Müde", Drowsy, 2200 * time.Millisecond},
		{"Schläft", Asleep, 4600 * time.Millisecond}, {"Blinzelt", Peeking, 700 * time.Millisecond}, {"Wacht auf", Waking, 620 * time.Millisecond}, {"Freut sich", Happy, 300 * time.Millisecond},
		{"Gestreichelt", Loved, 1300 * time.Millisecond}, {"Tanzt zu Musik", Dancing, 4500 * time.Millisecond}, {"Timer gleich fertig", Excited, 200 * time.Millisecond}, {"Kein WLAN", Worried, time.Second},
		{"Friert (Frost)", Cold, 1300 * time.Millisecond}, {"Hört zu", Listening, time.Second}, {"Denkt nach", Thinking, 1300 * time.Millisecond}, {"Hat ein Problem", Confused, time.Second},
		{"Regen", Rainy, 1800 * time.Millisecond}, {"Gewitter", Stormy, 1080 * time.Millisecond}, {"Sonne", Sunny, 2100 * time.Millisecond}, {"Gähnt", Yawning, 1300 * time.Millisecond},
		{"Niest", Sneezing, 1450 * time.Millisecond}, {"Winkt", Waving, 1100 * time.Millisecond}, {"Sieht sich um", Looking, 900 * time.Millisecond}, {"Geburtstag", Festive, 1700 * time.Millisecond},
		{"Nickt", Nodding, 350 * time.Millisecond}, {"Schüttelt den Kopf", Shaking, 200 * time.Millisecond}, {"Kocht", Resting, 3 * time.Second}, {"Musik", Dancing, 4500 * time.Millisecond},
	}
	sheet := image.NewRGBA(image.Rect(0, 0, 4*440, 7*440))
	draw.Draw(sheet, sheet.Rect, image.NewUniform(black), image.Point{}, draw.Src)
	names := New(1280, 800)
	for i, c := range cells {
		u, dst := New(1280, 800), image.NewRGBA(image.Rect(0, 0, 1280, 800))
		start := time.Date(2026, 12, 24, 14, 32, 0, 0, time.UTC)
		wears := map[string]Wears{"Regen": {Umbrella: true}, "Gewitter": {Umbrella: true}, "Sonne": {Shades: true}, "Geburtstag": {Birthday: true},
			"Kocht": {ChefHat: true, EggTimer: true}, "Musik": {Headphones: true}, "Timer gleich fertig": {EggTimer: true}}[c.name]
		u.Draw(dst, View{Now: start, Figure: Justy, Mood: c.mood, Level: 0.4, Wears: wears})
		u.Draw(dst, View{Now: start.Add(c.at), Figure: Justy, Mood: c.mood, Level: 0.4, Wears: wears})
		to := image.Rect(0, 0, 440, 440).Add(image.Pt(i%4*440, i/4*440))
		p, _ := u.place(View{Mood: c.mood})
		draw.Draw(sheet, to, dst, image.Pt(int(p.x)-220, int(p.y)-200), draw.Src)
		draw.Draw(sheet, image.Rect(to.Min.X, to.Max.Y-52, to.Max.X, to.Max.Y), image.NewUniform(black), image.Point{}, draw.Src)
		text(sheet, names.face(regular, 32), c.name, to.Min.X+220, to.Max.Y-16, 1, soft)
	}
	f, err := os.Create(filepath.Join(dir, "stimmungen.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, sheet); err != nil {
		t.Fatal(err)
	}
}
