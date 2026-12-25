package justui

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

var noon = time.Date(2026, 12, 24, 14, 32, 7, 300e6, time.UTC)

func dish(at int) *Recipe {
	r := &Recipe{Title: "Pfannkuchen", Servings: "4 Portionen", At: at, Steps: 6,
		Ingredients: []string{"250 g Mehl", "500 ml Milch", "3 Eier", "1 Prise Salz", "1 EL Zucker", "Butter zum Ausbacken"}}
	if at > 0 {
		r.Text = "Den Teig abdecken und 20 Minuten ruhen lassen, damit das Mehl quellen kann."
	}
	if at == 3 {
		r.Wait = 20 * time.Minute
	}
	return r
}

func views() map[string]View {
	base := View{Now: noon, German: true, Figure: Justy, Clock: "14:32", Weather: "6°"}
	with := func(f func(*View)) View { v := base; f(&v); return v }
	return map[string]View{
		"01-ruhe":     base,
		"02-ruhe-orb": with(func(v *View) { v.Figure = Orb }),
		"03-timer": with(func(v *View) {
			v.Timers = []Timer{{Name: "Nudeln", Left: 462 * time.Second}, {Name: "Pizza", Left: 725 * time.Second}}
			v.Music = &Music{Title: "Driving Home for Christmas", Artist: "Chris Rea", Playing: true}
			v.Alarm = "06:30"
		}),
		"04-hoert":     with(func(v *View) { v.Mood, v.Level = Listening, 0.6 }),
		"05-hoert-orb": with(func(v *View) { v.Mood, v.Level, v.Figure = Listening, 0.6, Orb }),
		"06-denkt":     with(func(v *View) { v.Mood, v.Heard = Thinking, "Wie wird das Wetter morgen?" }),
		"07-antwortet": with(func(v *View) {
			v.Mood, v.Level, v.Heard = Speaking, 0.5, "Wie wird das Wetter morgen?"
			v.Reply = "Morgen bleibt es trocken bei bis zu sechs Grad. Am Nachmittag kommt die Sonne raus."
		}),
		"08-antwortet-orb": with(func(v *View) {
			v.Mood, v.Level, v.Figure, v.Heard = Speaking, 0.5, Orb, "Wie wird das Wetter morgen?"
			v.Reply = "Morgen bleibt es trocken bei bis zu sechs Grad. Am Nachmittag kommt die Sonne raus."
		}),
		"09-lang": with(func(v *View) {
			v.Mood, v.Level, v.Heard, v.Said = Speaking, 0.5, "Erkläre mir bitte ganz ausführlich, wie eine Wärmepumpe funktioniert", 0.6
			for range 9 {
				v.Reply += "Eine Wärmepumpe entzieht der Umgebung Wärme und hebt sie mit etwas Strom auf ein höheres Niveau. "
			}
		}),
		"10-fehler":       with(func(v *View) { v.Mood, v.Failed = Confused, "JustAI ist gerade nicht erreichbar" }),
		"11-mikrofon-aus": with(func(v *View) { v.Muted = true }),
		"12-nacht":        with(func(v *View) { v.Mood, v.Night, v.Alarm, v.Clock = Asleep, true, "06:30", "23:14" }),
		"13-klingelt":     with(func(v *View) { v.Ring = &Ring{Title: "Nudeln"} }),
		"14-wecker":       with(func(v *View) { v.Ring = &Ring{Title: "Wecker", Snooze: true} }),
		"15-einstellungen": with(func(v *View) {
			v.Settings = &Settings{Volume: 0.55, Brightness: 0.75, Microphone: true, WakeWord: "Hey Justy", WiFi: "Zuhause",
				JustAI: "justai.example.com", Near: true, HasNear: true, Version: "v1.0.0", SetupPage: "http://192.168.1.50:8181"}
		}),
		"17-zutaten": with(func(v *View) { v.Recipe = dish(0); v.Recipe.ToList = "Auf die Einkaufsliste" }),
		"18-schritt": with(func(v *View) { v.Recipe = dish(3) }),
		"19-schritt-hoert": with(func(v *View) {
			v.Recipe, v.Mood, v.Level = dish(3), Listening, 0.6
			v.Recipe.Wait = 0
			v.Timers = []Timer{{Name: "Schritt 3", Left: 1130 * time.Second}}
			v.Music = &Music{Title: "Driving Home for Christmas", Artist: "Chris Rea", Playing: true}
		}),
		"20-letzter": with(func(v *View) {
			v.Recipe = dish(6)
			for range 6 {
				v.Recipe.Text += " Die Pfannkuchen mit Zimt und Zucker bestreuen, aufrollen und sofort servieren."
			}
		}),
		"21-viele-zutaten": with(func(v *View) {
			v.Recipe = dish(0)
			for i := range 20 {
				v.Recipe.Ingredients = append(v.Recipe.Ingredients, fmt.Sprintf("%d EL von noch einer Zutat, fein gehackt", i+1))
			}
		}),
		"22-update": with(func(v *View) {
			v.Settings = &Settings{WakeWord: "Alexa", WiFi: "Zuhause", JustAI: "justai.example.com", Version: "v1.0.0", Update: "v1.1.0"}
		}),
		"23-termin":     with(func(v *View) { v.Next, v.Alarm, v.Weather = "14:30  Zahnarzt", "06:30", "8°" }),
		"24-erinnerung": with(func(v *View) { v.Reminder = &Reminder{Text: "Die Wäsche aus der Maschine nehmen", At: "18:30"} }),
		"25-liste": with(func(v *View) {
			v.List = &List{Title: "Einkaufsliste", Lists: 3, Read: true, Items: []Item{{"1", "2 Liter Milch"}, {"2", "Butter"}, {"3", "Eier"},
				{"4", "250 g Mehl"}, {"5", "Kaffee, ganze Bohnen, den dunklen aus dem Regal ganz hinten links"}, {"6", "Äpfel"}, {"7", "Brot"}, {"8", "Zahnpasta"}}}
		}),
		"26-liste-leer": with(func(v *View) { v.List = &List{Title: "Einkaufsliste", Read: true} }),
		"27-termine": with(func(v *View) {
			v.Agenda = &Agenda{Read: true, Days: []Day{
				{"Heute", []Event{{"09:00", "Zahnarzt", true}, {"14:30", "Elterngespräch", false}, {"19:00", "Kino mit Freunden in der Stadt, danach essen gehen", false}}},
				{"Morgen", []Event{{"ganztägig", "Geburtstag Oma", false}}},
				{"Freitag, 13. März", []Event{{"18:00", "Sport", false}}},
				{"Samstag, 14. März", []Event{{"10:00", "Markt", false}, {"12:00", "Mittagessen", false}}},
			}}
		}),
		"30-musik": with(func(v *View) {
			v.Big, v.Mood, v.Wears.Headphones = BigMusic, Dancing, true
			v.Music = &Music{Title: "Driving Home for Christmas", Artist: "Chris Rea", Album: "New Light Through Old Windows", Playing: true, Cover: photo(400, 400),
				At: 83 * time.Second, Length: 242 * time.Second, CanSeek: true, CanSkip: true, Volume: 0.4, Next: []string{"Last Christmas", "Wonderful Christmastime"}}
		}),
		"31-musik-radio": with(func(v *View) {
			v.Big, v.Mood = BigMusic, Dancing
			v.Music = &Music{Title: "Ein Sender mit einem wirklich außergewöhnlich langen Namen", Artist: "Nachrichten", Volume: 0.4}
			v.Timers = []Timer{{Name: "Nudeln", Left: 462 * time.Second}}
		}),
		"32-timer-gross": with(func(v *View) {
			v.Big, v.Wears.EggTimer = BigTimer, true
			v.Timers = []Timer{{Name: "Nudeln", Left: 462 * time.Second, Total: 600 * time.Second, Ours: true}}
		}),
		"33-timer-mehrere": with(func(v *View) {
			v.Big, v.Wears.EggTimer = BigTimer, true
			v.Timers = []Timer{{Name: "Timer", Left: 7 * time.Second, Total: 60 * time.Second, Ours: true}, {Name: "Braten", Left: 5462 * time.Second}}
			v.Music = &Music{Title: "Driving Home for Christmas", Artist: "Chris Rea", Playing: true}
		}),
		"34-wetter": with(func(v *View) { v.Forecast, v.Mood, v.Wears.Umbrella = sky(true), Rainy, true }),
		"35-wetter-antwort": with(func(v *View) {
			v.Forecast, v.Mood, v.Level, v.Reply = sky(false), Speaking, 0.4, "Morgen wird es schön."
		}),
		"36-bild": with(func(v *View) {
			v.Mood, v.Level, v.Heard = Speaking, 0.5, "Was ist der Eiffelturm?"
			v.Reply = "Der Eiffelturm ist ein 330 Meter hoher Turm aus Eisen in Paris. Er wurde 1889 zur Weltausstellung gebaut."
			v.Picture = &Picture{Image: photo(600, 800), Key: "a", Name: "Eiffelturm", Whose: "Wikipedia"}
		}),
		"37-regen":       with(func(v *View) { v.Mood, v.Wears.Umbrella = Rainy, true }),
		"38-geburtstag":  with(func(v *View) { v.Mood, v.Wears.Birthday, v.Next = Festive, true, "Heute  Geburtstag Oma" }),
		"16-lautstaerke": with(func(v *View) { v.ShowVolume, v.Volume = true, 0.4 }),
	}
}

// photo stands in for a picture.
func photo(w, h int) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			put(m, x, y, gradient(float64(x+y)/float64(w+h), stop{0, hexColor(0x274b8f, 1)}, stop{0.5, hexColor(0xe08a5a, 1)}, stop{1, hexColor(0x3a1f4f, 1)}))
		}
	}
	return m
}

func sky(hours bool) *Forecast {
	f := &Forecast{Condition: "rainy", Temp: "8°", Read: true}
	if hours {
		for i, c := range []string{"rainy", "pouring", "cloudy", "partlycloudy", "clear-night", "fog"} {
			f.Hours = append(f.Hours, Sky{When: fmt.Sprintf("%02d:00", 15+i), Condition: c, Temp: fmt.Sprint(8-i, "°"), Rain: 90 - 17*i})
		}
	} else {
		f.Place = "Hamburg"
	}
	for i, c := range []string{"rainy", "partlycloudy", "sunny", "snowy", "lightning-rainy"} {
		f.Days = append(f.Days, Sky{When: []string{"Heute", "Morgen", "Sonntag", "Montag", "Dienstag"}[i], Condition: c, Temp: fmt.Sprint(9-3*i, "°"), Low: fmt.Sprint(4-3*i, "°"), Rain: 20 * i})
	}
	return f
}

// TestPages draws every page at the sizes of the Show 5 and the Show 8. With JUSTUI_SHOTS set it leaves
// them there as pictures.
func TestPages(t *testing.T) {
	for _, size := range []image.Point{{1280, 800}, {960, 480}} {
		for name, v := range views() {
			t.Run(name, func(t *testing.T) {
				dst := image.NewRGBA(image.Rectangle{Max: size})
				zones := New(size.X, size.Y).Draw(dst, v)
				lit := 0
				for i := 0; i < len(dst.Pix); i += 4 {
					if dst.Pix[i+2] > 60 {
						lit++
					}
				}
				if lit < 1000 {
					t.Errorf("%d lit pixels: the page is empty", lit)
				}
				if len(zones) == 0 {
					t.Error("nothing to touch")
				}
				if dir := os.Getenv("JUSTUI_SHOTS"); dir != "" {
					if size.X != 1280 {
						name = "klein-" + name
					}
					f, err := os.Create(filepath.Join(dir, name+".png"))
					if err != nil {
						t.Fatal(err)
					}
					defer f.Close()
					if err := png.Encode(f, dst); err != nil {
						t.Fatal(err)
					}
				}
			})
		}
	}
}

func TestZones(t *testing.T) {
	at := func(name string, x, y int) string {
		zones := New(1280, 800).Draw(image.NewRGBA(image.Rect(0, 0, 1280, 800)), views()[name])
		for _, z := range slices.Backward(zones) {
			if image.Pt(x, y).In(z.Rectangle) {
				return z.ID
			}
		}
		return ""
	}
	for _, c := range []struct {
		page string
		x, y int
		want string
	}{
		{"01-ruhe", 1000, 400, Talk}, {"01-ruhe", 200, 400, ""}, {"07-antwortet", 700, 400, Stop},
		{"13-klingelt", 640, 620, Stop}, {"13-klingelt", 20, 20, Stop}, {"14-wecker", 300, 620, Snooze},
		{"14-wecker", 900, 620, Stop}, {"15-einstellungen", 800, 180, SetVolume}, {"15-einstellungen", 1100, 70, Close}, {"15-einstellungen", 800, 760, ""}, {"15-einstellungen", 800, 670, SetPage}, {"22-update", 800, 660, SetPage}, {"22-update", 800, 740, SetUpdate},
		{"17-zutaten", 1050, 710, NextPage}, {"17-zutaten", 180, 710, ToList}, {"17-zutaten", 1110, 70, CloseRecipe}, {"17-zutaten", 1108, 350, Talk},
		{"18-schritt", 180, 710, PreviousPage}, {"18-schritt", 600, 710, StepTimer}, {"18-schritt", 1050, 710, NextPage},
		{"19-schritt-hoert", 1108, 350, Stop}, {"19-schritt-hoert", 600, 710, ""}, {"19-schritt-hoert", 1050, 710, NextPage},
		{"20-letzter", 1050, 710, CloseRecipe},
		{"23-termin", 200, 580, OpenAgenda}, {"24-erinnerung", 300, 690, ReminderLater}, {"24-erinnerung", 900, 690, ReminderDone},
		{"25-liste", 300, 300, Tick + "2"}, {"25-liste", 200, 70, NextList}, {"25-liste", 1160, 710, Forward}, {"25-liste", 1050, 710, ""},
		{"25-liste", 1110, 70, ClosePage}, {"26-liste-leer", 200, 70, ""}, {"01-ruhe", 200, 520, OpenWeather}, {"03-timer", 180, 720, OpenTimer}, {"03-timer", 700, 720, OpenMusic},
		{"30-musik", 108, 656, MusicPrevious}, {"30-musik", 234, 656, PlayPause}, {"30-musik", 360, 656, MusicNext}, {"30-musik", 500, 540, MusicSeek}, {"30-musik", 900, 656, SetVolume},
		{"30-musik", 1110, 70, ToClock}, {"30-musik", 1108, 350, Talk}, {"31-musik-radio", 112, 656, PlayPause}, {"32-timer-gross", 150, 710, TimerMore}, {"32-timer-gross", 420, 710, TimerPause},
		{"32-timer-gross", 700, 710, TimerStop}, {"33-timer-mehrere", 420, 710, TimerPause}, {"33-timer-mehrere", 300, 70, OpenTimer}, {"34-wetter", 1110, 70, ClosePage},
		{"35-wetter-antwort", 1108, 350, Stop}, {"36-bild", 900, 400, Stop}, {"27-termine", 1108, 350, Talk},
	} {
		if got := at(c.page, c.x, c.y); got != c.want {
			t.Errorf("%s at %d,%d: %q, want %q", c.page, c.x, c.y, got, c.want)
		}
	}
}

func TestOutfits(t *testing.T) {
	for day, want := range map[string]string{
		"2026-12-24": "santa", "2026-12-31": "party", "2027-01-15": "beanie", "2026-10-31": "witch",
		"2026-04-05": "bunny", "2026-05-10": "flowers", "2026-07-01": "strawhat", "2026-09-20": "scarf",
	} {
		d, _ := time.Parse(time.DateOnly, day)
		if got := outfitFor(d); got != want {
			t.Errorf("%s: %s, want %s", day, got, want)
		}
		if loadOutfit(want, 200) == nil {
			t.Errorf("no picture of %s", want)
		}
	}
}

func BenchmarkFigure(b *testing.B) {
	for _, name := range []string{"07-antwortet", "08-antwortet-orb", "01-ruhe"} {
		b.Run(name, func(b *testing.B) {
			u, dst, v := New(1280, 800), image.NewRGBA(image.Rect(0, 0, 1280, 800)), views()[name]
			u.Draw(dst, v)
			for b.Loop() {
				v.Now = v.Now.Add(50 * time.Millisecond)
				u.Draw(dst, v)
			}
		})
	}
}

// What Draw says it changed is all it changed, and a frame drawn that way is the frame drawn whole.
func TestChangedIsAllThatChanged(t *testing.T) {
	for _, figure := range []string{Orb, Justy} {
		at := time.Date(2026, 12, 24, 14, 32, 0, 0, time.UTC)
		part, whole := New(1280, 800), New(1280, 800)
		a, b := image.NewRGBA(image.Rect(0, 0, 1280, 800)), image.NewRGBA(image.Rect(0, 0, 1280, 800))
		small := 0
		for n := range 60 {
			v := View{Now: at.Add(time.Duration(n) * 50 * time.Millisecond), German: true, Figure: figure, Clock: "14:32"}
			if n >= 10 && n < 30 {
				v.Recipe = dish(n / 10)
			}
			switch {
			case n >= 40:
				v.Mood, v.Reply = Speaking, "Halb drei."
			case n >= 20:
				v.Mood, v.Level = Listening, 0.6
			}
			before := append([]byte(nil), a.Pix...)
			part.Draw(a, v)
			whole.Forget()
			whole.Draw(b, v)
			if !bytes.Equal(a.Pix, b.Pix) {
				t.Fatalf("%s, frame %d: drawn in part it differs", figure, n)
			}
			c := part.Changed()
			if c != a.Rect {
				small++
			}
			for i := 0; i < len(before); i += 4 {
				if x, y := i/4%1280, i/4/1280; !image.Pt(x, y).In(c) && !bytes.Equal(before[i:i+4], a.Pix[i:i+4]) {
					t.Fatalf("%s, frame %d: %d,%d changed outside %v", figure, n, x, y, c)
				}
			}
		}
		if small < 50 {
			t.Errorf("%s: only %d frames were drawn in part", figure, small)
		}
	}
}
