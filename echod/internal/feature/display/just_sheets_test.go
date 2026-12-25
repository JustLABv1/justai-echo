//go:build !dot && !spot

package display

import (
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/page"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/touch"
	"github.com/HuskerMinion/techo5/echod/internal/lib/hass"
)

func TestAgendaByDay(t *testing.T) {
	config.Use(t.TempDir() + "/state.json")
	now := time.Date(2026, 3, 11, 12, 0, 0, 0, time.Local)
	at := func(d, h int) time.Time { return time.Date(2026, 3, d, h, 0, 0, 0, time.Local) }
	events := []hass.Event{
		{Summary: "Urlaub", Start: at(9, 0), End: at(12, 0), AllDay: true},
		{Summary: "Frühstück", Start: at(11, 9), End: at(11, 10)},
		{Summary: "Zahnarzt", Start: at(11, 15), End: at(11, 16)},
		{Summary: "Oma", Start: at(12, 0), End: at(13, 0), AllDay: true},
		{Summary: "Sport", Start: at(13, 18), End: at(13, 19)},
	}
	days := agendaOf(events, now, now, true)
	if len(days) != 3 || days[0].Title != "Heute" || days[1].Title != "Morgen" || days[2].Title != "Freitag, 13. März" {
		t.Fatalf("%+v", days)
	}
	if e := days[0].Events; len(e) != 3 || e[0].When != "ganztägig" || !e[1].Over || e[2].Over {
		t.Fatalf("%+v", e)
	}
	if n := nextOf(events, now, true); n != clockText(at(11, 15))+"  Zahnarzt" {
		t.Error(n)
	}
	if n := nextOf(events, at(11, 17), true); n != "Heute  Urlaub" {
		t.Error(n)
	}
	if n := nextOf(events[4:], now, true); n != "" {
		t.Error("too far ahead:", n)
	}
}

func TestSheetsInARow(t *testing.T) {
	list := func(e string) page.Page { return page.Page{Kind: page.List, Entity: e} }
	all := []page.Page{list("todo.a"), list("todo.b"), {Kind: page.Agenda}, {Kind: page.Weather}}
	for _, c := range []struct {
		from page.Page
		by   int
		want int
	}{{list("todo.a"), 1, 1}, {list("todo.b"), 1, 2}, {page.Page{Kind: page.Agenda, From: time.Now()}, -1, 1},
		{page.Page{Kind: page.Agenda}, 1, 3}, {page.Page{Kind: page.Weather}, -1, 2}, {list("todo.a"), -1, -1}, {list("todo.gone"), 1, 0}} {
		if got := sheetAfter(all, c.from, c.by); got != c.want {
			t.Errorf("%+v by %d: %d, want %d", c.from, c.by, got, c.want)
		}
	}
}

func TestOneStrokeTurnsOnePage(t *testing.T) {
	d := &Display{}
	up := touch.Gesture{Kind: touch.SwipeUp, X: 300, Y: 600}
	if d.sameStroke(up) || !d.sameStroke(up) || d.sameStroke(touch.Gesture{Kind: touch.SwipeUp, X: 310, Y: 600}) {
		t.Fatal("the notches of one swipe are one, another finger is another")
	}
	left := touch.Gesture{Kind: touch.SwipeLeft, X: 300, Y: 600}
	if d.sameStroke(left) || d.sameStroke(left) {
		t.Fatal("a sideways swipe comes once")
	}
}
