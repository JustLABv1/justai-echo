//go:build !dot && !spot

package display

import (
	"image"
	"path/filepath"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/phone"
	"github.com/HuskerMinion/techo5/echod/internal/feature/recipe"
	"github.com/HuskerMinion/techo5/echod/internal/feature/timer"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/touch"
	"github.com/HuskerMinion/techo5/echod/internal/lib/justui"
)

func pairJustAI(t *testing.T) *Display {
	t.Helper()
	t.Cleanup(config.UseWithRestore(filepath.Join(t.TempDir(), "state.json")))
	if err := config.Set().Realtime().Set(config.JustAI, "wss://justai.example.com/api/v1/devices/realtime", "", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := config.Set().Realtime().SetKey("jdv_test"); err != nil {
		t.Fatal(err)
	}
	d := &Display{r: newRenderer(image.NewRGBA(image.Rect(0, 0, 1280, 800))), on: true, ceiling: 60}
	d.view.Phase = "idle"
	return d
}

func (d *Display) justFrame(t *testing.T, s scene) scene {
	t.Helper()
	s.now = time.Date(2026, 12, 24, 14, 32, 0, 0, time.UTC)
	if s.phase == "" {
		s.phase = "idle"
	}
	d.justScene(&s, s.now)
	if s.just != nil {
		s.justDraw = d.justPage
	}
	d.r.draw(s)
	return s
}

func TestJustAIHasTheScreenOncePaired(t *testing.T) {
	d := pairJustAI(t)
	if s := d.justFrame(t, scene{redClock: true, showDrawer: true}); s.just == nil || s.redClock || s.showDrawer {
		t.Fatalf("the clock is not JustAI's: %+v", s.just)
	}
	if s := d.justFrame(t, scene{phase: "replying", heard: "Wie spät ist es?", reply: "Halb drei."}); s.just.Mood != justui.Speaking || s.just.Reply != "Halb drei." {
		t.Errorf("a reply is shown as %+v", s.just)
	}
	if s := d.justFrame(t, scene{phase: "lingering", failed: "timeout"}); s.just.Mood != justui.Confused || s.just.Failed == "" {
		t.Errorf("a failed turn is shown as %+v", s.just)
	}
	if s := d.justFrame(t, scene{timers: []timer.Countdown{{Name: "Nudeln", Left: time.Minute, Active: true}}}); len(s.just.Timers) != 1 {
		t.Errorf("no timer: %+v", s.just)
	}
	// What waits for an answer keeps the screen, and its fingers.
	for name, s := range map[string]scene{"a call": {call: phone.State{Phase: phone.Ringing}}, "Wi-Fi": {showWifi: true}, "letting a browser in": {setupAsking: true}} {
		if got := d.justFrame(t, s); got.just != nil || d.justGesture(touch.Gesture{Kind: touch.Tap}) {
			t.Errorf("%s is under JustAI's page", name)
		}
	}
	if err := config.Set().JustUI().Off(true); err != nil {
		t.Fatal(err)
	}
	if s := d.justFrame(t, scene{}); s.just != nil {
		t.Error("switched off, it is still there")
	}
}

func TestJustAIFingers(t *testing.T) {
	d := pairJustAI(t)
	turns := 0
	was := tapStartsTurn
	tapStartsTurn = func() { turns++ }
	t.Cleanup(func() { tapStartsTurn = was })

	d.justFrame(t, scene{})
	d.justGesture(touch.Gesture{Kind: touch.Tap, X: 200, Y: 700})
	if turns != 0 {
		t.Error("a tap beside the figure starts a turn")
	}
	d.justGesture(touch.Gesture{Kind: touch.Tap, X: 1005, Y: 390})
	if turns != 1 {
		t.Error("a tap on the figure does not start a turn")
	}

	s := d.justFrame(t, scene{showSheet: true})
	if s.just.Settings == nil || !d.just.follow {
		t.Fatal("no settings, or no sliding on them")
	}
	d.justGesture(touch.Gesture{Kind: touch.Tap, X: 640, Y: 140 + 91*3 + 45})
	if got := config.Get().JustUI.Shown(); got != justui.Justy {
		t.Errorf("the figure is %q", got)
	}
	var bar justui.Zone
	for _, z := range d.just.zones {
		if z.ID == justui.SetBrightness {
			bar = z
		}
	}
	y := (bar.Min.Y + bar.Max.Y) / 2
	d.justGesture(touch.Gesture{Kind: touch.Hold, X: bar.Min.X + 10, Y: y})
	d.justGesture(touch.Gesture{Kind: touch.Drag, X: bar.Min.X + bar.Dx()/2, Y: y + 200})
	if d.ceiling != 50 {
		t.Errorf("half way along the brightness is %d", d.ceiling)
	}
	d.justGesture(touch.Gesture{Kind: touch.Release, X: bar.Min.X - 100, Y: y})
	if d.ceiling != 5 || d.just.sliding != "" {
		t.Errorf("past its start the brightness is %d, still sliding %q", d.ceiling, d.just.sliding)
	}
}

func TestJustyBetweenTurns(t *testing.T) {
	d := pairJustAI(t)
	if s := d.justFrame(t, scene{muted: true}); s.just.Mood != justui.Asleep {
		t.Errorf("with the microphone off his mood is %d", s.just.Mood)
	}
	d.justGesture(touch.Gesture{Kind: touch.SwipeRight, X: 1005, Y: 390})
	if d.just.stroked.IsZero() {
		t.Error("a finger across him does not stroke him")
	}
	d.just.stroked = time.Time{}
	d.justGesture(touch.Gesture{Kind: touch.SwipeRight, X: 200, Y: 700})
	if !d.just.stroked.IsZero() {
		t.Error("nor should one beside him")
	}
	d = pairJustAI(t)
	if s := d.justFrame(t, scene{timers: []timer.Countdown{{Left: 8 * time.Second, Active: true}}}); s.just.Mood != justui.Excited {
		t.Errorf("with a timer about to ring his mood is %d", s.just.Mood)
	}
	for in, want := range map[string]bool{"-3.6°": true, "0°": false, "28 °F": true, "40°F": false, "": false, "–": false} {
		if freezing(in) != want {
			t.Errorf("%q: %v", in, !want)
		}
	}
}

func TestRecipeOnTheScreen(t *testing.T) {
	d := pairJustAI(t)
	t.Cleanup(func() { recipe.Close() })
	err := recipe.Show(recipe.Recipe{Title: "Pfannkuchen", Ingredients: []string{"250 g Mehl"},
		Steps: []recipe.Step{{Text: "Teig rühren."}, {Text: "Ruhen lassen.", Wait: 20 * time.Minute}}})
	if err != nil {
		t.Fatal(err)
	}
	at := func() int { r, _ := recipe.Open(); return r.At }
	if s := d.justFrame(t, scene{}); s.just.Recipe == nil || s.just.Recipe.At != 0 {
		t.Fatalf("%+v", s.just)
	}
	d.justGesture(touch.Gesture{Kind: touch.Tap, X: 1050, Y: 710})
	if at() != 1 {
		t.Errorf("the button turns to %d", at())
	}
	d.justFrame(t, scene{})
	d.justGesture(touch.Gesture{Kind: touch.SwipeLeft, X: 400, Y: 400})
	if at() != 2 {
		t.Errorf("a swipe turns to %d", at())
	}
	if s := d.justFrame(t, scene{phase: "listening"}); s.just.Recipe == nil || s.just.Recipe.Wait == 0 {
		t.Errorf("while he listens: %+v", s.just.Recipe)
	}
	running := []timer.Countdown{{Name: stepName(recipe.Recipe{At: 2}), Left: time.Minute, Active: true}}
	if s := d.justFrame(t, scene{timers: running}); s.just.Recipe.Wait != 0 {
		t.Error("a timer that runs is offered again")
	}
	d.justGesture(touch.Gesture{Kind: touch.Tap, X: 180, Y: 710})
	if at() != 1 {
		t.Errorf("back turns to %d", at())
	}
	d.justGesture(touch.Gesture{Kind: touch.Tap, X: 1110, Y: 70})
	if s := d.justFrame(t, scene{}); s.just.Recipe != nil {
		t.Error("closed, it is still up")
	}
}

func TestWholeDegrees(t *testing.T) {
	for in, want := range map[string]string{"7.9°": "8°", "-0.4°": "0°", "-3,6 °C": "-4 °C", "6°": "6°", "": "", "–": "–"} {
		if got := wholeDegrees(in); got != want {
			t.Errorf("%q is shown as %q, want %q", in, got, want)
		}
	}
}
