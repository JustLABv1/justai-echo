package home

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/lib/hass"
)

func TestPlainName(t *testing.T) {
	for in, want := range map[string]string{
		"Einkaufsliste (jemand@example.com)": "Einkaufsliste", "jemand@example.com To-do": "To-do",
		"Familie": "Familie", "a@b.c": "", "Haus - jemand@example.com": "Haus",
	} {
		if got := plainName(in); got != want {
			t.Errorf("%q is %q, not %q", in, got, want)
		}
	}
}

func TestShoppingFirst(t *testing.T) {
	got := shoppingFirst(map[string]string{"todo.a": "Aufgaben", "todo.e": "Einkaufsliste", "todo.b": "Bad"})
	if !slices.Equal(got, []string{"todo.e", "todo.a", "todo.b"}) {
		t.Fatal(got)
	}
}

func TestMatchItem(t *testing.T) {
	list := []hass.TodoItem{{Summary: "2 Liter Milch"}, {Summary: "Brot"}, {Summary: "Hafermilch"}, {Summary: "Eier"}}
	for want, i := range map[string]int{"Brot": 1, "milch": -1, "Hafermilch": 2, "Liter Milch": 0, "zehn Eier": 3, "Käse": -1, "": -1} {
		if got := matchItem(list, want); got != i {
			t.Errorf("%q is item %d, not %d", want, got, i)
		}
	}
}

func TestListsByVoice(t *testing.T) {
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/api/services/todo/get_items":
			_, _ = io.WriteString(w, `{"service_response":{"todo.e":{"items":[{"uid":"1","summary":"2 Liter Milch","status":"needs_action"},{"uid":"2","summary":"Brot","status":"needs_action"}]}}}`)
		case "/api/calendars":
			_, _ = io.WriteString(w, `[{"entity_id":"calendar.b","name":"Birthdays"},{"entity_id":"calendar.f","name":"Familie jemand@example.com"}]`)
		case "/api/states/calendar.b":
			_, _ = io.WriteString(w, `{"state":"off","attributes":{}}`)
		case "/api/states/calendar.f":
			_, _ = io.WriteString(w, `{"state":"off","attributes":{"supported_features":7}}`)
		default:
			calls = append(calls, strings.TrimPrefix(r.URL.Path, "/api/services/")+string(b))
			_, _ = io.WriteString(w, `[]`)
		}
	}))
	defer srv.Close()
	dir := t.TempDir()
	config.Use(filepath.Join(dir, "state.json"))
	was := hass.Path
	hass.Path = filepath.Join(dir, "hass.json")
	defer func() { hass.Path = was }()
	if err := hass.Get().Set(srv.URL, "token"); err != nil {
		t.Fatal(err)
	}
	_ = config.Set().Calendar().Sources([]string{"calendar.b", "calendar.f"})
	f := &Feature{}
	added, there, err := f.AddTodoItems("todo.e", []string{"brot", "Eier", "eier", " "})
	if err != nil || !slices.Equal(added, []string{"Eier"}) || !slices.Equal(there, []string{"brot", "eier"}) || len(calls) != 1 {
		t.Fatal(added, there, err, calls)
	}
	did, missed, err := f.FinishTodoItems("todo.e", []string{"Milch", "Käse"}, false)
	if err != nil || !slices.Equal(did, []string{"2 Liter Milch"}) || !slices.Equal(missed, []string{"Käse"}) || !strings.Contains(calls[1], `"item":"1"`) {
		t.Fatal(did, missed, err, calls)
	}
	at := time.Date(2026, 3, 13, 14, 30, 0, 0, time.Local)
	name, err := f.AddEvent("", hass.Event{Summary: "Zahnarzt", Start: at, End: at.Add(time.Hour)})
	if err != nil || name != "Familie" || !strings.Contains(calls[2], `calendar/create_event`) || !strings.Contains(calls[2], `calendar.f`) {
		t.Fatal(name, err, calls)
	}
	if _, err := f.AddEvent("Arbeit", hass.Event{Summary: "x", Start: at, End: at}); err == nil || !strings.Contains(err.Error(), "Familie") {
		t.Fatal(err)
	}
}
