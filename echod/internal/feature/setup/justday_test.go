package setup

import (
	"net/url"
	"strings"
	"testing"

	"github.com/HuskerMinion/techo5/echod/internal/config"
)

func TestTheLookAtTheDay(t *testing.T) {
	f, c := in(t)
	tabs := []string{"voice", "home", "alarms", "system", "screen", "justai", ""}
	card := func() string {
		for _, tab := range tabs {
			if body := get(f, "/setup?tab="+tab, c).Body.String(); strings.Contains(body, `id="sec-justday"`) {
				_, body, _ = strings.Cut(body, `id="sec-justday"`)
				body, _, _ = strings.Cut(body, "</details>")
				return body
			}
		}
		return ""
	}
	if card() != "" {
		t.Fatal("offered without JustAI")
	}
	_ = config.Set().Realtime().Set(config.JustAI, "wss://justai.example.com/api/v1/devices/realtime", "", "", 0)
	_ = config.Set().Realtime().SetKey("jdv_x")
	alarm, news := `name="alarm" value="1"`, `name="news" value="1"`
	if b := card(); !strings.Contains(b, alarm+">") || !strings.Contains(b, news+" checked>") {
		t.Fatalf("not offered as it stands: %s", b)
	}
	if p := post(t, f, c, url.Values{"what": {"justday"}, "alarm": {"1"}}).Query().Get("problem"); p != "" {
		t.Fatal(p)
	}
	if b := config.Get().Briefing; !b.AfterAlarm || !b.NoNews {
		t.Errorf("%+v", b)
	}
	if b := card(); !strings.Contains(b, alarm+" checked>") || !strings.Contains(b, news+">") {
		t.Errorf("not shown as saved: %s", b)
	}
}
