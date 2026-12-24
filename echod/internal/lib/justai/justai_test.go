package justai

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAddress(t *testing.T) {
	for typed, want := range map[string]string{
		"justai.example.com":              "https://justai.example.com",
		" https://justai.example.com/c/1": "https://justai.example.com",
		"justai.example.com:8443":         "https://justai.example.com:8443",
		"http://justai.example.com":       "",
		"https://user:pw@example.com":     "",
		"":                                "",
	} {
		got, err := Address(typed)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("%q: %q %v", typed, got, err)
		}
	}
	if got := Realtime("https://justai.example.com"); got != "wss://justai.example.com/api/v1/devices/realtime" {
		t.Error(got)
	}
}

func TestPairing(t *testing.T) {
	asked := 0
	gone := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch r.URL.Path {
		case pairingPath:
			if body["softwareVersion"] != "v1" || body["model"] == "" {
				t.Errorf("%v", body)
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"deviceCode":"secret","userCode":"ABCD-EFGH","expiresIn":60,"interval":1}`))
		case tokenPath:
			asked++
			switch {
			case body["deviceCode"] != "secret":
				t.Errorf("%v", body)
			case gone:
				w.WriteHeader(http.StatusGone)
			case asked == 1:
				w.WriteHeader(http.StatusBadGateway) // out of reach for a moment
			case asked == 2:
				w.WriteHeader(http.StatusAccepted)
			default:
				_, _ = w.Write([]byte(`{"token":"jdv_x","name":"Kitchen"}`))
			}
		}
	}))
	defer srv.Close()
	p, err := Start(context.Background(), srv.URL, "v1")
	if err != nil || p.Code != "ABCD-EFGH" {
		t.Fatalf("%+v %v", p, err)
	}
	p.interval = 5 * time.Millisecond
	if token, err := p.Wait(context.Background()); err != nil || token != "jdv_x" {
		t.Fatalf("%q %v", token, err)
	}
	gone = true
	if _, err := p.Wait(context.Background()); !errors.Is(err, ErrExpired) {
		t.Fatal(err)
	}
}

func TestStartTellsTheServersReason(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":"x","message":"Voice is switched off."}`))
	}))
	defer s.Close()
	if _, err := Start(context.Background(), s.URL, "1"); err == nil || !strings.Contains(err.Error(), "Voice is switched off.") {
		t.Fatalf("the owner reads %v", err)
	}
}
