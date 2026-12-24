package setup

import (
	"context"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/firmware"
	"github.com/HuskerMinion/techo5/echod/internal/feature/notify"
	"github.com/HuskerMinion/techo5/echod/internal/feature/voice"
	"github.com/HuskerMinion/techo5/echod/internal/layout"
	"github.com/HuskerMinion/techo5/echod/internal/lib/justai"
	"github.com/HuskerMinion/techo5/echod/internal/lib/safe"
	"github.com/HuskerMinion/techo5/echod/internal/update"
)

func init() { saves["justai"] = saveJustAI }

// justAIWords are the card's words, here and not in lib/locale, whose catalogs are upstream's and have to
// be whole in every language.
var justAIWords = map[string]map[string]string{
	"en": {
		"off":                 "Not connected",
		"on":                  "Connected",
		"intro":               "JustAI answers what you say after the wake word. Everything else about the device is set in JustAI, under Profile, Voice devices.",
		"address":             "Address of your JustAI",
		"connect":             "Connect",
		"code":                "Enter this code in JustAI under Profile, Voice devices:",
		"cancel":              "Cancel",
		"to":                  "Connected to %s.",
		"leave":               "Disconnect",
		"bad":                 "that is not an address like justai.example.com",
		"no_answer":           "JustAI does not answer there: %s",
		"expired":             "The code has expired. Connect again for a new one.",
		"not_saved":           "could not save it: %s",
		"done":                "JustAI is connected.",
		"day":                 "Look at the day",
		"day_intro":           "Say \"good morning\" and JustAI tells you the weather, your appointments, reminders and the news.",
		"day_after":           "Say it by itself after the first alarm of the morning",
		"day_news":            "With news",
		"day_asked":           "When asked",
		"day_alarm":           "After the alarm",
		"house":               "Your home",
		"house_intro":         "Lights, blinds, heating and more by voice, over Home Assistant. What is allowed is chosen here and cannot be changed by voice.",
		"house_no_ha":         "This device is not signed in to Home Assistant yet. You do that on the Network tab.",
		"house_may":           "Allowed by voice",
		"house_careful":       "Only if you want it",
		"house_careful_note":  "Anyone in the room can say these, or call them through a window. Locking doors and closing gates always works.",
		"house_light":         "Lights",
		"house_switch":        "Switches and sockets",
		"house_cover":         "Blinds and shutters",
		"house_climate":       "Heating and air conditioning",
		"house_fan":           "Fans and air cleaners",
		"house_media":         "TVs and speakers",
		"house_vacuum":        "Vacuum and mower",
		"house_scene":         "Scenes",
		"house_script":        "Scripts and buttons",
		"house_security":      "Unlock doors, open garage and gates, turn off the alarm",
		"house_room":          "This device is in",
		"house_room_auto":     "the room it has in Home Assistant",
		"house_never":         "Leave alone (%d)",
		"house_never_note":    "Voice never controls or names what is ticked here, for example a feeder or the router.",
		"house_with_doors":    "Allowed, doors too",
		"house_without_doors": "Allowed, except doors",
	},
	"de": {
		"off":                 "Nicht verbunden",
		"on":                  "Verbunden",
		"intro":               "JustAI beantwortet, was du nach dem Aktivierungswort sagst. Alles Weitere stellst du in JustAI unter Profil, Sprachgeräte ein.",
		"address":             "Adresse deines JustAI",
		"connect":             "Verbinden",
		"code":                "Gib diesen Code in JustAI unter Profil, Sprachgeräte ein:",
		"cancel":              "Abbrechen",
		"to":                  "Verbunden mit %s.",
		"leave":               "Trennen",
		"bad":                 "das ist keine Adresse wie justai.example.com",
		"no_answer":           "JustAI antwortet dort nicht: %s",
		"expired":             "Der Code ist abgelaufen. Verbinde erneut, um einen neuen zu bekommen.",
		"not_saved":           "konnte nicht gespeichert werden: %s",
		"done":                "JustAI ist verbunden.",
		"day":                 "Überblick am Morgen",
		"day_intro":           "Sag „Guten Morgen“, und JustAI erzählt dir Wetter, Termine, Erinnerungen und Nachrichten.",
		"day_after":           "Von selbst nach dem ersten Wecker am Morgen",
		"day_news":            "Mit Nachrichten",
		"day_asked":           "Auf Nachfrage",
		"day_alarm":           "Nach dem Wecker",
		"house":               "Dein Zuhause",
		"house_intro":         "Licht, Rollläden, Heizung und mehr per Sprache, über Home Assistant. Was erlaubt ist, legst du hier fest. Per Sprache lässt es sich nicht ändern.",
		"house_no_ha":         "Dieses Gerät ist noch nicht bei Home Assistant angemeldet. Das machst du unter Netzwerk.",
		"house_may":           "Per Sprache erlaubt",
		"house_careful":       "Nur, wenn du es willst",
		"house_careful_note":  "Das kann jede Person im Raum sagen oder durchs Fenster rufen. Türen abschließen und Tore schließen geht immer.",
		"house_light":         "Lichter",
		"house_switch":        "Schalter und Steckdosen",
		"house_cover":         "Rollläden und Jalousien",
		"house_climate":       "Heizung und Klimaanlage",
		"house_fan":           "Ventilatoren und Luftreiniger",
		"house_media":         "Fernseher und Lautsprecher",
		"house_vacuum":        "Saug- und Mähroboter",
		"house_scene":         "Szenen",
		"house_script":        "Skripte und Tasten",
		"house_security":      "Türen aufschließen, Garage und Tore öffnen, Alarm ausschalten",
		"house_room":          "Dieses Gerät steht in",
		"house_room_auto":     "dem Raum aus Home Assistant",
		"house_never":         "Nicht anfassen (%d)",
		"house_never_note":    "Was hier angehakt ist, steuert und nennt die Sprache nie, zum Beispiel der Kühlschrank oder der Router.",
		"house_with_doors":    "Erlaubt, auch Türen",
		"house_without_doors": "Erlaubt, außer Türen",
	},
}

func jt(key string) string {
	if s, ok := justAIWords[pageLang()][key]; ok {
		return s
	}
	return justAIWords["en"][key]
}

// justAIPairing is the pairing under way, and how the last one ended.
var justAIPairing struct {
	mu      sync.Mutex
	code    string
	expired bool
	cancel  context.CancelFunc
}

func justAISection(w http.ResponseWriter, token string) {
	rt := config.Get().Realtime
	justAIPairing.mu.Lock()
	code, expired := justAIPairing.code, justAIPairing.expired
	justAIPairing.mu.Unlock()
	on := rt.JustAI()
	summary := jt("off")
	if on {
		summary = jt("on")
	}
	button := func(action, label string) {
		fmt.Fprintf(w, `<p><button type="submit" name="action" value="%s">%s</button></p>`, action, html.EscapeString(label))
	}
	sectionOpen(w, "justai", "JustAI", summary)
	fmt.Fprint(w, `<form method="post" action="/setup/save">`)
	hidden(w, token, "justai")
	fmt.Fprintf(w, `<p class="note">%s</p>`, html.EscapeString(jt("intro")))
	switch {
	case code != "":
		fmt.Fprintf(w, `<p>%s</p><p><strong style="font-size:1.6em;letter-spacing:.1em">%s</strong></p>`,
			html.EscapeString(jt("code")), html.EscapeString(code))
		button("cancel", jt("cancel"))
	case on:
		fmt.Fprintf(w, `<p>%s</p>`, html.EscapeString(fmt.Sprintf(jt("to"), justai.Server(rt.Endpoint))))
		button("leave", jt("leave"))
	default:
		if expired {
			fmt.Fprintf(w, `<p class="note">%s</p>`, html.EscapeString(jt("expired")))
		}
		fmt.Fprintf(w, `<label for="jaddr">%s</label><input id="jaddr" name="address" inputmode="url" placeholder="justai.example.com" autocomplete="off">`,
			html.EscapeString(jt("address")))
		button("connect", jt("connect"))
	}
	fmt.Fprint(w, `</form>`)
	sectionClose(w)
}

func saveJustAI(r *http.Request) string {
	switch r.PostFormValue("action") {
	case "cancel":
		stopJustAIPairing(false)
	case "leave":
		stopJustAIPairing(false)
		if !config.Get().Realtime.JustAI() {
			return ""
		}
		if err := config.Set().Realtime().Set("", "", "", "", 0); err != nil {
			return fmt.Sprintf(jt("not_saved"), err)
		}
		slog.Info("setup page: disconnected from JustAI")
	default:
		return startJustAIPairing(r.Context(), r.PostFormValue("address"))
	}
	return ""
}

func startJustAIPairing(ctx context.Context, typed string) string {
	server, err := justai.Address(typed)
	if err != nil {
		return jt("bad")
	}
	p, err := justai.Start(ctx, server, layout.Version)
	if err != nil {
		slog.Warn("setup page: JustAI gave no code", "err", err)
		return fmt.Sprintf(jt("no_answer"), html.EscapeString(strings.TrimPrefix(err.Error(), "justai: ")))
	}
	stopJustAIPairing(false)
	waiting, cancel := context.WithCancel(context.Background())
	justAIPairing.mu.Lock()
	justAIPairing.code, justAIPairing.cancel = p.Code, cancel
	justAIPairing.mu.Unlock()
	notify.Get().NoteFor("JustAI", jt("code")+" "+p.Code, time.Until(p.Expires))
	safe.Go("justai pairing", func() {
		defer cancel()
		token, err := p.Wait(waiting)
		if waiting.Err() != nil {
			return // canceled, or another has taken its place
		}
		if err == nil {
			err = keepJustAI(server, token)
		}
		stopJustAIPairing(err != nil)
		if err != nil {
			slog.Warn("setup page: pairing with JustAI ended", "err", err)
			return
		}
		slog.Info("setup page: paired with JustAI", "server", server)
		notify.Get().NoteFor("JustAI", jt("done"), 10*time.Second)
	})
	return ""
}

// stopJustAIPairing ends the pairing under way, if there is one, and takes its code off the screen.
func stopJustAIPairing(expired bool) {
	justAIPairing.mu.Lock()
	cancel, had := justAIPairing.cancel, justAIPairing.code != ""
	justAIPairing.code, justAIPairing.cancel, justAIPairing.expired = "", nil, expired
	justAIPairing.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if had {
		notify.Get().Note("", "")
	}
}

func keepJustAI(server, token string) error {
	rt := config.Set().Realtime()
	if err := rt.Set(config.JustAI, justai.Realtime(server), "", "", 0); err != nil {
		return err
	}
	if err := rt.SetKey(token); err != nil {
		return err
	}
	// As the first-run pages do: new releases install overnight while the device is quiet. The switch is on the
	// Updates card, on the System tab.
	if update.Published() && !firmware.Get().AutoInstall() {
		firmware.Get().SetAutoInstall(true)
	}
	voice.FitThresholds()
	return nil
}
