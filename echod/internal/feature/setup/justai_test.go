package setup

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HuskerMinion/techo5/echod/internal/config"
)

func postJustAI(v url.Values) string {
	r := httptest.NewRequest(http.MethodPost, "/setup/save", strings.NewReader(v.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return saves["justai"](r)
}

func drawJustAI() string {
	w := httptest.NewRecorder()
	justAISection(w, "token")
	return w.Body.String()
}

func TestJustAICard(t *testing.T) {
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	if postJustAI(url.Values{"action": {"connect"}, "address": {"http://justai.example.com"}}) == "" {
		t.Error("a plain http address was taken")
	}
	if !strings.Contains(drawJustAI(), `name="address"`) {
		t.Error("no address to type")
	}
	_ = config.Set().Wake(0).Threshold(config.DefaultThreshold)
	if err := keepJustAI("https://justai.example.com", "jdv_secret"); err != nil {
		t.Fatal(err)
	}
	c := config.Get()
	if !c.Realtime.JustAI() || c.Wake.Words[0].Threshold != justAIThreshold {
		t.Fatalf("%+v", c.Realtime)
	}
	body := drawJustAI()
	if strings.Contains(body, "jdv_secret") || !strings.Contains(body, "Connected to justai.example.com") {
		t.Error(body)
	}
	if p := postJustAI(url.Values{"action": {"leave"}}); p != "" || config.Get().Realtime.Key != "" {
		t.Errorf("still connected: %s", p)
	}
}

func TestJustAIWordsAreWhole(t *testing.T) {
	for key := range justAIWords["en"] {
		if justAIWords["de"][key] == "" {
			t.Errorf("%s is not in German", key)
		}
	}
}
