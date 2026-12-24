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
	"github.com/HuskerMinion/techo5/echod/internal/layout"
	"github.com/HuskerMinion/techo5/echod/internal/lib/justai"
	"github.com/HuskerMinion/techo5/echod/internal/lib/safe"
	"github.com/HuskerMinion/techo5/echod/internal/update"
)

func init() { saves["justai"] = saveJustAI }

// justAIThreshold is the least a wake word has to score once JustAI answers, for a slot still at the
// default: fewer conversations taken for it, at the cost of saying it a little more clearly.
const justAIThreshold = 0.90

// justAIWords are the card's words, here and not in lib/locale, whose catalogs are upstream's and have to
// be whole in every language.
var justAIWords = map[string]map[string]string{
	"en": {
		"off":       "Not connected",
		"on":        "Connected",
		"intro":     "JustAI answers what you say after the wake word. Everything else about the device is set in JustAI, under Profile, Voice devices.",
		"address":   "Address of your JustAI",
		"connect":   "Connect",
		"code":      "Enter this code in JustAI under Profile, Voice devices:",
		"cancel":    "Cancel",
		"to":        "Connected to %s.",
		"leave":     "Disconnect",
		"bad":       "that is not an address like justai.example.com",
		"no_answer": "JustAI does not answer there: %s",
		"expired":   "The code has expired. Connect again for a new one.",
		"not_saved": "could not save it: %s",
		"done":      "JustAI is connected.",
	},
	"de": {
		"off":       "Nicht verbunden",
		"on":        "Verbunden",
		"intro":     "JustAI beantwortet, was du nach dem Aktivierungswort sagst. Alles Weitere stellst du in JustAI unter Profil, Sprachgeräte ein.",
		"address":   "Adresse deines JustAI",
		"connect":   "Verbinden",
		"code":      "Gib diesen Code in JustAI unter Profil, Sprachgeräte ein:",
		"cancel":    "Abbrechen",
		"to":        "Verbunden mit %s.",
		"leave":     "Trennen",
		"bad":       "das ist keine Adresse wie justai.example.com",
		"no_answer": "JustAI antwortet dort nicht: %s",
		"expired":   "Der Code ist abgelaufen. Verbinde erneut, um einen neuen zu bekommen.",
		"not_saved": "konnte nicht gespeichert werden: %s",
		"done":      "JustAI ist verbunden.",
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
	for i, word := range config.Get().Wake.Words {
		if word.Threshold == config.DefaultThreshold {
			if err := config.Set().Wake(i).Threshold(justAIThreshold); err != nil {
				return err
			}
		}
	}
	return nil
}
