package assistant

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
	"github.com/HuskerMinion/techo5/echod/internal/feature/media"
	"github.com/HuskerMinion/techo5/echod/internal/feature/picture"
	"github.com/HuskerMinion/techo5/echod/internal/feature/recipe"
	"github.com/HuskerMinion/techo5/echod/internal/feature/voice"
	"github.com/HuskerMinion/techo5/echod/internal/lib/llm"
)

// What a device paired with JustAI can do besides: the music's own buttons by voice, and a recipe to
// cook by.

func justTools() []tool {
	if !config.Get().Realtime.JustAI() {
		return nil
	}
	return slices.Concat(musicButtons(), recipeTools(), houseTools(), agendaTools(), reminderTools(), briefingTools(), announceTools(), pictureTools())
}

// The device's music, for the tests to stand in for.
var (
	pressMusic  = func(t media.Transport) { media.Get().Transport(t) }
	skipReaches = func() bool { return media.Get().SkipReaches() }
	nowPlaying  = func() home.Radio { return home.Get().Radio() }
)

func musicButtons() []tool {
	return []tool{
		{llm.Tool{Name: "music_control", Description: "Press a button of the music on this device: next or previous song, pause, or resume (go on with paused music). " +
			"To end the music use stop, to choose other music another tool. Afterwards say no more than a word or two, the music is playing.",
			Parameters: object(map[string]any{"action": map[string]any{"type": "string", "enum": []string{"next", "previous", "pause", "resume"}}}, "action")},
			func(a map[string]any) (string, error) { return musicButton(argString(a, "action")) }},
		{llm.Tool{Name: "now_playing", Description: "What music is playing on this device: the song, artist, album or radio station.",
			Parameters: object(map[string]any{})},
			func(map[string]any) (string, error) { return playingNow(nowPlaying()), nil }},
	}
}

func musicButton(action string) (string, error) {
	r := nowPlaying()
	switch action {
	case "next", "previous":
		if !r.Playing && !r.Paused {
			return "nothing is playing", nil
		}
		if !skipReaches() {
			return "this is a radio station or a stream, which has no next or previous song", nil
		}
		if action == "next" {
			pressMusic(media.TransportNext)
			return "skipped to the next song", nil
		}
		pressMusic(media.TransportPrevious)
		return "went back a song", nil
	case "pause":
		if !r.Playing {
			return "nothing is playing", nil
		}
		pressMusic(media.TransportPause)
		return "paused", nil
	case "resume":
		if !r.Playing && !r.Paused {
			return "there is no paused music; ask what to play", nil
		}
		pressMusic(media.TransportPlay)
		return "playing on", nil
	}
	return "", errors.New("action is next, previous, pause or resume")
}

func playingNow(r home.Radio) string {
	if !r.Playing && !r.Paused {
		return "nothing is playing"
	}
	var parts []string
	add := func(name, v string) {
		if v != "" {
			parts = append(parts, name+": "+v)
		}
	}
	add("title", r.Title)
	if !r.Stand {
		add("artist", r.Artist)
	}
	add("album", r.Album)
	if r.Now != "" && !strings.Contains(r.Now, r.Title) || r.Title == "" {
		add("from", r.Now)
	}
	if len(parts) == 0 {
		return "music is playing, but what it is called is not known"
	}
	if !r.Playing {
		parts = append(parts, "(paused)")
	}
	return strings.Join(parts, ", ")
}

// onScreen is whether there is a page to show a recipe on (lib/justui). Without one it is kept all the same, and read
// out a step at a time.
var onScreen = func() bool { return justPages && !config.Get().JustUI.Off }

func recipeTools() []tool {
	show := "Put a recipe on this device's screen to cook by. Use it whenever somebody asks for a recipe or how to cook or bake a dish. " +
		"Give all of it, in the language of the person. Do not read it out: afterwards say in one sentence that it is on the screen, and ask whether to begin with the first step."
	if !onScreen() {
		show = "Keep a recipe on this device to cook by, which has no screen. Use it whenever somebody asks for a recipe or how to cook or bake a dish. " +
			"Give all of it, in the language of the person. Do not read all of it out: afterwards name the dish and ask whether to begin with the ingredients."
	}
	step := map[string]any{"type": "object", "properties": map[string]any{
		"text":    str("What to do, in one to three short sentences, with the amounts."),
		"minutes": num("How long to wait, bake or cook in this step, when a timer is of use; else leave it out."),
	}, "required": []string{"text"}}
	return []tool{
		{llm.Tool{Name: "show_recipe", Description: show,
			Parameters: object(map[string]any{
				"title":       str("The dish."),
				"servings":    str("For how many, like \"4 Portionen\"."),
				"ingredients": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Each with its amount, like \"250 g Mehl\"."},
				"steps":       map[string]any{"type": "array", "items": step},
			}, "title", "ingredients", "steps")}, showRecipe},
		{llm.Tool{Name: "recipe_page", Description: "Turn the page of the recipe that is open: next or previous step (somebody cooking says \"next\", \"weiter\", \"back\"), " +
			"a step by its number, the ingredients, read the page again, or close it. Then read out the step it answers with, and nothing else.",
			Parameters: object(map[string]any{
				"to":     map[string]any{"type": "string", "enum": []string{"next", "previous", "step", "ingredients", "again", "close"}},
				"number": num("The step's number, for \"step\"."),
			}, "to")}, recipePage},
	}
}

func showRecipe(a map[string]any) (string, error) {
	r := recipe.Recipe{Title: argString(a, "title"), Servings: argString(a, "servings")}
	list, _ := a["ingredients"].([]any)
	for _, v := range list {
		if s, _ := v.(string); strings.TrimSpace(s) != "" {
			r.Ingredients = append(r.Ingredients, strings.TrimSpace(s))
		}
	}
	list, _ = a["steps"].([]any)
	for _, v := range list {
		var s recipe.Step
		switch v := v.(type) {
		case string: // a model that leaves out the object
			s.Text = strings.TrimSpace(v)
		case map[string]any:
			s.Text = argString(v, "text")
			if m, ok := argNumber(v, "minutes"); ok && m > 0 && m <= 24*60 {
				s.Wait = time.Duration(m * float64(time.Minute)).Round(time.Second)
			}
		}
		if s.Text != "" {
			r.Steps = append(r.Steps, s)
		}
	}
	if err := recipe.Show(r); err != nil {
		return "", err
	}
	where := "on the screen with its ingredients"
	if !onScreen() {
		where = "open at its ingredients"
	}
	return fmt.Sprintf("the recipe is %s, and has %d steps", where, len(r.Steps)), nil
}

func recipePage(a map[string]any) (string, error) {
	was, ok := recipe.Open()
	if !ok {
		return "no recipe is open", nil
	}
	r := was
	switch argString(a, "to") {
	case "next":
		if was.At == len(was.Steps) {
			return "that was the last step; the dish is done", nil
		}
		r, ok = recipe.Turn(1)
	case "previous":
		r, ok = recipe.Turn(-1)
	case "step":
		n, given := argNumber(a, "number")
		if !given || n < 1 || int(n) > len(was.Steps) {
			return "", fmt.Errorf("the steps are 1 to %d", len(was.Steps))
		}
		r, ok = recipe.Go(int(n))
	case "ingredients":
		r, ok = recipe.Go(0)
	case "again":
	case "close":
		recipe.Close()
		return "the recipe is put away", nil
	default:
		return "", errors.New("to is next, previous, step, ingredients, again or close")
	}
	if !ok {
		return "no recipe is open", nil
	}
	s, step := r.Now()
	if !step {
		return "the ingredients: " + strings.Join(r.Ingredients, "; "), nil
	}
	out := fmt.Sprintf("step %d of %d: %s", r.At, len(r.Steps), s.Text)
	if s.Wait > 0 {
		out += fmt.Sprintf(" (a timer of %s would be of use: offer to start it)", words(s.Wait))
	}
	return out, nil
}

// justInstructions are added for JustAI, which keeps the conversation and has tools of its own.
const justInstructions = " JustAI may give you more tools than this device's, such as a web search: use them for what changes or what you do not know. " +
	"To control the house, use the tools you have for it. " +
	"You remember the last minutes of the conversation. When you need to know something, ask one short question and end with it: the device then listens for the answer. " +
	"Do not ask whether there is anything else."

// cooking tells the model of the recipe on the screen, for "weiter" and for questions about it: the talk it
// was put up in is long forgotten by the time the dough has rested.
func cooking() string {
	r, ok := recipe.Open()
	if !ok {
		return ""
	}
	var s strings.Builder
	fmt.Fprintf(&s, "\n\nA recipe is open and somebody is cooking by it: %s", r.Title)
	if r.Servings != "" {
		fmt.Fprintf(&s, " (%s)", r.Servings)
	}
	fmt.Fprintf(&s, ". Ingredients: %s. Steps:", strings.Join(r.Ingredients, "; "))
	for i, step := range r.Steps {
		fmt.Fprintf(&s, " %d. %s", i+1, step.Text)
	}
	if r.At == 0 {
		s.WriteString(" The ingredients are up now.")
	} else {
		fmt.Fprintf(&s, " Step %d is up now.", r.At)
	}
	s.WriteString(" \"Next\" or \"weiter\" means recipe_page, unless they speak of the music.")
	return s.String()
}

// askPicture gets a picture; the tests have their own.
var askPicture = picture.Ask

func pictureTools() []tool {
	if !onScreen() {
		return nil
	}
	return []tool{{llm.Tool{Name: "show_picture", Description: "Put a picture beside your answer on this device's screen. Call it first, once, when the answer is about one person, animal, plant, place, building, work of art, planet or thing " +
		"that somebody would like to see (who is, what is, what does it look like). Not for the weather, music, recipes, the house, times or sums, and nothing unfit for children. Then answer as usual, without mentioning the picture.",
		Parameters: object(map[string]any{"of": str("Its name, as its Wikipedia article is called in the person's language, like Eiffelturm.")}, "of")},
		func(a map[string]any) (string, error) {
			of := strings.TrimSpace(argString(a, "of"))
			if of == "" {
				return "", errors.New("a picture of what?")
			}
			lang, _, _ := strings.Cut(strings.ToLower(config.Get().Screen.Language), "-")
			if len(lang) != 2 {
				lang = "en"
			}
			askPicture(lang, of)
			return "the picture is on its way to the screen; answer now", nil
		}}}
}

// What changes nothing is nothing to nod at.
func init() { voice.OnlyLooks = func(name string) bool { return allowedAfterWeb[name] } }
