package justai

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRemindersAndSpeech(t *testing.T) {
	var done, said string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer jdv_x" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.URL.Path == remindersPath && r.Method == http.MethodGet:
			if r.URL.Query().Get("version") != "v 1" {
				t.Error(r.URL)
			}
			_, _ = io.WriteString(w, `{"version":"v 2","reminders":[{"id":"a","message":"Müll","dueAt":"2026-03-01T12:00:00Z"}]}`)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/done"):
			done = r.URL.Path
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == speechPath:
			b, _ := io.ReadAll(r.Body)
			said = string(b)
			w.Header().Set("Content-Type", "audio/pcm;rate=24000")
			_, _ = w.Write(make([]byte, SpeechRate))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer s.Close()
	Insecure = true
	defer func() { Insecure = false }()
	a := On("ws"+strings.TrimPrefix(s.URL, "http")+realtimePath, "jdv_x")
	list, v, err := a.Reminders(context.Background(), "v 1")
	if err != nil || v != "v 2" || len(list) != 1 || list[0].Message != "Müll" || list[0].DueAt.Hour() != 12 {
		t.Fatal(list, v, err)
	}
	if err := a.Done(context.Background(), "a"); err != nil || done != remindersPath+"/a/done" {
		t.Fatal(done, err)
	}
	if pcm, err := a.Speech(context.Background(), "Hallo"); err != nil || len(pcm) != SpeechRate/2 || said != `{"text":"Hallo"}` {
		t.Fatal(len(pcm), said, err)
	}
	if _, err := (API{base: s.URL + "/old", token: "jdv_x"}).Speech(context.Background(), "x"); !errors.Is(err, ErrNotOffered) {
		t.Fatal(err)
	}
	if _, _, err := (API{}).Reminders(context.Background(), ""); err == nil {
		t.Fatal("asked nobody")
	}
}
