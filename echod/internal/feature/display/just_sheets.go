//go:build !dot && !spot

package display

import (
	"slices"
	"strings"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
	"github.com/HuskerMinion/techo5/echod/internal/feature/page"
	"github.com/HuskerMinion/techo5/echod/internal/lib/hass"
	"github.com/HuskerMinion/techo5/echod/internal/lib/justui"
)

// The lists, the appointments and the weather on JustAI's screen (feature/page), from what feature/home keeps of them.

// justDays is how far ahead the appointments go, and justMost how many there are.
const (
	justDays = 14
	justMost = 60
)

// justUp is whether JustAI's page has the screen.
func (d *Display) justUp() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.just.zones != nil && justOn()
}

// justSheet puts the page that is open in v.
func (d *Display) justSheet(v *justui.View, now time.Time) {
	p, ok := page.Open()
	if !ok {
		return
	}
	h := home.Get()
	switch p.Kind {
	case page.List:
		items, read := h.TodoItems(p.Entity)
		l := &justui.List{Title: h.TodoName(p.Entity), At: p.At, Lists: len(h.TodoLists()), Read: read}
		if len(h.CalendarSources()) > 0 {
			l.Lists++ // the appointments come after the last
		}
		if hasSky() {
			l.Lists++ // and then the weather
		}
		for _, i := range items {
			l.Items = append(l.Items, justui.Item{ID: i.UID, Text: i.Summary})
		}
		v.List = l
	case page.Weather:
		v.Forecast = justForecast(p, now, v.German)
	case page.Agenda:
		from := now
		if p.From.After(now) {
			from = p.From
		}
		events, _, read := h.CalendarUpcoming(from, justDays, justMost)
		v.Agenda = &justui.Agenda{Days: agendaOf(events, from, now, v.German), At: p.At, Read: read}
	}
}

// agendaOf is events by day, from the day from is on. One that began before stands on the first.
func agendaOf(events []hass.Event, from, now time.Time, german bool) []justui.Day {
	var days []justui.Day
	last := time.Time{}
	for _, e := range events {
		day := e.Start.Local()
		if day.Before(from) {
			day = from
		}
		day = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.Local)
		if len(days) == 0 || !day.Equal(last) {
			days, last = append(days, justui.Day{Title: dayName(day, now, german)}), day
		}
		when := clockText(e.Start.Local())
		if e.AllDay {
			when = "ganztägig"
			if !german {
				when = "all day"
			}
		}
		at := &days[len(days)-1]
		at.Events = append(at.Events, justui.Event{When: when, Text: strings.TrimSpace(e.Summary), Over: !e.AllDay && e.End.Before(now)})
	}
	return days
}

func dayName(day, now time.Time, german bool) string {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	switch {
	case day.Equal(today):
		if german {
			return "Heute"
		}
		return "Today"
	case day.Equal(today.AddDate(0, 0, 1)):
		if german {
			return "Morgen"
		}
		return "Tomorrow"
	}
	return justui.Date(day, german)
}

// nextWithin is how far ahead an appointment is on the clock's page.
const nextWithin = 12 * time.Hour

// nextEvent is the next appointment in a line, "" when none is near. A birthday is there all day.
func (d *Display) nextEvent(now time.Time, german bool) string {
	h := home.Get()
	key := now.Format("2006-01-02 15:04") + string(rune('0'+h.CalendarVersion()%64)) + screenLang()
	if key == d.just.nextKey {
		return d.just.next
	}
	h.TodoLists() // their names are there by the time somebody swipes for them
	line := ""
	if events, _, ok := h.CalendarUpcoming(now, 2, 20); ok {
		line = nextOf(events, now, german)
		d.just.birthday = birthdayIn(events, now)
	}
	d.just.next, d.just.nextKey = line, key
	return line
}

func nextOf(events []hass.Event, now time.Time, german bool) string {
	allDay := ""
	for _, e := range events {
		title := strings.TrimSpace(e.Summary)
		switch {
		case title == "":
		case e.AllDay:
			if allDay == "" && !e.Start.After(now) && e.End.After(now) {
				allDay = title
			}
		case e.Start.After(now) && e.Start.Sub(now) <= nextWithin:
			return clockText(e.Start.Local()) + "  " + title
		case !e.Start.After(now) && now.Sub(e.Start) < 10*time.Minute && e.End.After(now):
			return clockText(e.Start.Local()) + "  " + title
		}
	}
	if allDay != "" {
		if german {
			return "Heute  " + allDay
		}
		return "Today  " + allDay
	}
	return ""
}

// firstSheet is a swipe to the left on the clock: the shopping list, or what there is.
func (d *Display) firstSheet() {
	h := home.Get()
	switch lists := h.TodoLists(); {
	case h.ShoppingList() != "":
		page.Show(page.Page{Kind: page.List, Entity: h.ShoppingList()})
	case len(lists) > 0:
		page.Show(page.Page{Kind: page.List, Entity: lists[0]})
	case len(h.CalendarSources()) > 0:
		page.Show(page.Page{Kind: page.Agenda})
	case hasSky():
		page.Show(page.Page{Kind: page.Weather})
	}
}

// hasSky is whether the weather here is known.
func hasSky() bool { return home.Get().Weather().Condition != "" }

// turnSheet goes from a list to the one after it, from the last to the appointments and then to the weather, or the other way.
// Back from the first is the clock. It reports whether there was somewhere to go.
func turnSheet(by int) bool {
	p, ok := page.Open()
	if !ok {
		return false
	}
	h := home.Get()
	var all []page.Page
	for _, l := range h.TodoLists() {
		all = append(all, page.Page{Kind: page.List, Entity: l})
	}
	if len(h.CalendarSources()) > 0 {
		all = append(all, page.Page{Kind: page.Agenda})
	}
	if hasSky() || p.Kind == page.Weather {
		all = append(all, page.Page{Kind: page.Weather})
	}
	to := sheetAfter(all, p, by)
	switch {
	case to >= 0 && to < len(all):
		page.Show(all[to])
	case to < 0:
		page.Close()
	default:
		return false
	}
	return true
}

// sheetAfter is where among all the page by steps from p is; one that is not among them is before the first.
func sheetAfter(all []page.Page, p page.Page, by int) int {
	return slices.IndexFunc(all, func(o page.Page) bool {
		return o.Kind == p.Kind && (o.Kind != page.List || o.Entity == p.Entity)
	}) + by
}
