package assistant

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
	"github.com/HuskerMinion/techo5/echod/internal/feature/media"
	"github.com/HuskerMinion/techo5/echod/internal/feature/recipe"
)

func TestJustAIsOwnTools(t *testing.T) {
	t.Cleanup(config.UseWithRestore(filepath.Join(t.TempDir(), "state.json")))
	if justTools() != nil {
		t.Error("offered without JustAI")
	}
	_ = config.Set().Realtime().Set(config.JustAI, "wss://justai.example.com/api/v1/devices/realtime", "", "", 0)
	_ = config.Set().Realtime().SetKey("jdv_x")
	for _, want := range []string{"music_control", "now_playing", "show_recipe", "recipe_page", "reminder_done", "briefing", "briefing_settings", "show_page"} {
		if want == "show_page" && !onScreen() {
			continue // a page needs a screen to be on
		}
		if !slices.ContainsFunc(tools(), func(x tool) bool { return x.Name == want }) {
			t.Errorf("no %s", want)
		}
	}
	said := realtimeSpoken(time.Now())
	for _, wrong := range []string{"no memory", "never end by asking", "no internet"} {
		if strings.Contains(said, wrong) {
			t.Errorf("JustAI's model is told %q", wrong)
		}
	}
	_ = config.Set().Realtime().Set("openai", "", "", "", 0)
	if said = realtimeSpoken(time.Now()); !strings.Contains(said, "no memory") || !strings.Contains(said, "no internet") {
		t.Error("another provider's model is told something else than before")
	}
}

func TestMusicButtons(t *testing.T) {
	press, reach, now := pressMusic, skipReaches, nowPlaying
	t.Cleanup(func() { pressMusic, skipReaches, nowPlaying = press, reach, now })
	var got []media.Transport
	r, can := home.Radio{}, true
	pressMusic, skipReaches, nowPlaying = func(x media.Transport) { got = append(got, x) }, func() bool { return can }, func() home.Radio { return r }
	for _, a := range []string{"next", "pause", "resume"} {
		if _, err := musicButton(a); err != nil || len(got) != 0 {
			t.Errorf("%s with nothing playing: %v %v", a, got, err)
		}
	}
	r = home.Radio{Playing: true, Title: "Africa", Artist: "Toto"}
	for _, a := range []string{"next", "previous", "pause", "resume"} {
		if _, err := musicButton(a); err != nil {
			t.Error(err)
		}
	}
	if want := []media.Transport{media.TransportNext, media.TransportPrevious, media.TransportPause, media.TransportPlay}; !slices.Equal(got, want) {
		t.Errorf("%v", got)
	}
	if s := playingNow(r); !strings.Contains(s, "Africa") || !strings.Contains(s, "Toto") {
		t.Error(s)
	}
	can = false
	if s, _ := musicButton("next"); !strings.Contains(s, "radio") || len(got) != 4 {
		t.Error(s)
	}
	if _, err := musicButton("dance"); err == nil {
		t.Error("an unknown button is pressed")
	}
}

// An Echo that cannot show a recipe is not told of a screen, and still keeps one.
func TestRecipeWithoutAScreen(t *testing.T) {
	was := onScreen
	t.Cleanup(func() { onScreen = was; recipe.Close() })
	for _, with := range []bool{true, false} {
		onScreen = func() bool { return with }
		if said := recipeTools()[0].Description; strings.Contains(said, "on the screen") != with {
			t.Errorf("screen %v: %s", with, said)
		}
		got, err := showRecipe(map[string]any{"title": "Brot", "ingredients": []any{"Mehl"}, "steps": []any{"Backen."}})
		if err != nil || strings.Contains(got, "screen") != with {
			t.Errorf("screen %v: %q, %v", with, got, err)
		}
	}
}

func TestRecipeByVoice(t *testing.T) {
	t.Cleanup(func() { recipe.Close() })
	if cooking() != "" {
		t.Error("told of a recipe that is not there")
	}
	if s, _ := recipePage(map[string]any{"to": "next"}); !strings.HasPrefix(s, "no recipe") {
		t.Error(s)
	}
	if _, err := showRecipe(map[string]any{"title": "Pfannkuchen"}); err == nil {
		t.Error("a recipe of nothing is shown")
	}
	_, err := showRecipe(map[string]any{"title": "Pfannkuchen", "servings": "4 Portionen", "ingredients": []any{"250 g Mehl", " "},
		"steps": []any{map[string]any{"text": "Teig rühren."}, map[string]any{"text": "Ruhen lassen.", "minutes": 20.0}, "Ausbacken."}})
	if err != nil {
		t.Fatal(err)
	}
	if s := cooking(); !strings.Contains(s, "250 g Mehl") || !strings.Contains(s, "Ausbacken.") {
		t.Error(s)
	}
	for _, c := range []struct {
		to   string
		n    any
		want string
	}{
		{"next", nil, "step 1 of 3: Teig rühren."}, {"next", nil, "step 2 of 3: Ruhen lassen. (a timer of 20 minutes"}, {"next", nil, "step 3"},
		{"next", nil, "that was the last"}, {"previous", nil, "step 2"}, {"again", nil, "step 2"}, {"step", 1.0, "step 1"},
		{"ingredients", nil, "the ingredients: 250 g Mehl"}, {"close", nil, "the recipe is put away"}, {"next", nil, "no recipe"},
	} {
		if got, err := recipePage(map[string]any{"to": c.to, "number": c.n}); err != nil || !strings.HasPrefix(got, c.want) {
			t.Errorf("%s: %q, %v", c.to, got, err)
		}
	}
}
