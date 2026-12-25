package justui

import (
	"image"
	"strconv"
	"strings"
)

// Reminder is one that is due: what it says and when it was for.
type Reminder struct {
	Text, At string
}

// List is a list of the house's. At is the page of it that is up, and Lists how many lists there are.
type List struct {
	Title string
	Items []Item
	At    int
	Lists int
	Read  bool // it has been read
}

type Item struct {
	ID, Text string
}

// Agenda is the days to come, those with something on them.
type Agenda struct {
	Days []Day
	At   int
	Read bool
}

type Day struct {
	Title  string // "Heute", "Freitag, 13. März"
	Events []Event
}

type Event struct {
	When, Text string
	Over       bool
}

// What the zones of these pages do. Tick is followed by the item's ID.
const (
	ReminderDone  = "reminder-done"
	ReminderLater = "reminder-later"
	OpenAgenda    = "agenda"
	ClosePage     = "close-page"
	Forward       = "forward"
	Backward      = "backward"
	NextList      = "next-list"
	Tick          = "tick:"
)

// These pages stay up while nobody talks to him; a turn has the screen for as long as it goes.
func (v View) calm() bool { return v.Mood.home() && v.Ring == nil && v.Settings == nil }

func (v View) reminding() bool { return v.Reminder != nil && v.calm() }
func (v View) listing() bool   { return v.List != nil && v.calm() && !v.reminding() && !v.cooking() }
func (v View) planning() bool {
	return v.Agenda != nil && v.calm() && !v.reminding() && !v.cooking() && !v.listing()
}

// aside is him at the side of a page, where a finger starts a turn.
func (u *UI) aside(v View) {
	to, size := u.place(v)
	half := int(size / 2)
	u.zones = append(u.zones, Zone{image.Rect(int(to.x)-half, int(to.y)-half, int(to.x)+half, int(to.y)+half), Talk})
}

func (u *UI) reminderPage(v View) {
	x, w := u.s(64), u.w-u.s(64)-u.s(330)
	head := v.say("Erinnerung", "Reminder")
	if v.Reminder.At != "" {
		head += "  ·  " + v.Reminder.At
	}
	text(u.page, u.face(medium, 38), head, x, u.s(100), 0, blue)
	text(u.page, u.face(regular, 38), v.Clock, u.w-u.s(64), u.s(100), 2, soft)
	y0, y1 := u.h-u.s(176), u.h-u.s(56)
	u.step(v.Reminder.Text, image.Rect(x, u.s(140), x+w, y0-u.s(30)))
	u.aside(v)
	f, half := u.face(medium, 46), (u.w-u.s(128)-u.s(32))/2
	later := image.Rect(x, y0, x+half, y1)
	done := image.Rect(u.w-u.s(64)-half, y0, u.w-u.s(64), y1)
	pill(u.page, later, later.Dy()/2, panel)
	text(u.page, f, v.say("In 10 Minuten", "In 10 minutes"), (later.Min.X+later.Max.X)/2, (y0+y1)/2+u.s(16), 1, white)
	pill(u.page, done, done.Dy()/2, white)
	text(u.page, f, v.say("Erledigt", "Done"), (done.Min.X+done.Max.X)/2, (y0+y1)/2+u.s(16), 1, black)
	u.zones = append(u.zones, Zone{later, ReminderLater}, Zone{done, ReminderDone})
}

// pageHead is the title, the button that closes the page, and him. It returns where the page's own begins
// and how wide it is.
func (u *UI) pageHead(v View, title, sub string) (x, y, w int) {
	x, w = u.s(64), u.w-u.s(64)-u.s(330)
	head, small := u.face(medium, 46), u.face(regular, 34)
	title = clip(head, title, w-u.s(200))
	text(u.page, head, title, x, u.s(94), 0, white)
	text(u.page, small, sub, x+width(head, title)+u.s(24), u.s(92), 0, soft)
	shut := image.Rect(u.w-u.s(64)-u.s(210), u.s(36), u.w-u.s(64), u.s(104))
	pill(u.page, shut, shut.Dy()/2, panel)
	text(u.page, u.face(medium, 32), v.say("Schließen", "Close"), (shut.Min.X+shut.Max.X)/2, u.s(81), 1, white)
	u.aside(v)
	u.zones = append(u.zones, Zone{shut.Inset(-u.s(20)), ClosePage})
	return x, u.s(140), w
}

// turner is the buttons that turn a page of at and pages, at the right under him.
func (u *UI) turner(at, pages int) {
	if pages < 2 {
		return
	}
	f := u.face(medium, 44)
	y0, y1 := u.h-u.s(136), u.h-u.s(40)
	x1 := u.w - u.s(64)
	button := func(x0, x1 int, s, id string, on bool) {
		ink := white
		if !on {
			ink = faint
		}
		r := image.Rect(x0, y0, x1, y1)
		pill(u.page, r, r.Dy()/2, panel)
		text(u.page, f, s, (x0+x1)/2, (y0+y1)/2+u.s(15), 1, ink)
		if on {
			u.zones = append(u.zones, Zone{r.Inset(-u.s(6)), id})
		}
	}
	button(x1-u.s(216), x1-u.s(116), "‹", Backward, at > 0)
	button(x1-u.s(100), x1, "›", Forward, at < pages-1)
	text(u.page, u.face(regular, 28), strconv.Itoa(at+1)+" / "+strconv.Itoa(pages), x1-u.s(108), y0-u.s(20), 1, soft)
}

// rowsOnList is how many things of a list are on one page.
const rowsOnList = 6

func (u *UI) listPage(v View) {
	l := v.List
	sub := ""
	if len(l.Items) > 0 {
		sub = strconv.Itoa(len(l.Items))
	}
	x, y, w := u.pageHead(v, l.Title, sub)
	if l.Lists > 1 {
		// The name goes on to the next list.
		u.zones = append(u.zones, Zone{image.Rect(0, 0, x+w-u.s(120), u.s(124)), NextList})
		text(u.page, u.face(medium, 46), "›", x+w-u.s(150), u.s(94), 0, faint)
	}
	if len(l.Items) == 0 {
		s := v.say("Hier steht nichts mehr", "Nothing left here")
		if !l.Read {
			s = v.say("Einen Moment …", "One moment …")
		}
		text(u.page, u.face(regular, 42), s, x, u.h/2+u.s(14), 0, soft)
		return
	}
	pages := (len(l.Items) + rowsOnList - 1) / rowsOnList
	at := min(l.At, pages-1)
	f, tall := u.face(regular, 42), (u.h-y-u.s(36))/rowsOnList
	for i, it := range l.Items[at*rowsOnList : min(len(l.Items), (at+1)*rowsOnList)] {
		r := image.Rect(x, y+i*tall, x+w, y+(i+1)*tall)
		if i > 0 {
			pill(u.page, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+max(1, u.s(2))), 0, panel)
		}
		cy := float64(r.Min.Y + tall/2)
		dot(u.page, float64(x+u.s(22)), cy, float64(u.s(21)), soft, 1)
		dot(u.page, float64(x+u.s(22)), cy, float64(u.s(18)), black, 1)
		text(u.page, f, clip(f, it.Text, w-u.s(80)), x+u.s(68), r.Min.Y+tall/2+u.s(15), 0, white)
		u.zones = append(u.zones, Zone{r, Tick + it.ID})
	}
	u.turner(at, pages)
}

func (u *UI) agendaPage(v View) {
	a := v.Agenda
	x, y, w := u.pageHead(v, v.say("Termine", "Appointments"), "")
	if len(a.Days) == 0 {
		s := v.say("In den nächsten Tagen steht nichts an", "Nothing in the next days")
		if !a.Read {
			s = v.say("Einen Moment …", "One moment …")
		}
		text(u.page, u.face(regular, 42), s, x, u.h/2+u.s(14), 0, soft)
		return
	}
	// Rows are days' titles and events. A title never stands alone at a page's foot, and a day that goes on
	// overleaf has its title there again.
	type row struct {
		title string
		e     Event
	}
	room := 8
	var pages [][]row
	var page []row
	for _, d := range a.Days {
		if len(page)+2 > room {
			pages, page = append(pages, page), nil
		}
		page = append(page, row{title: d.Title})
		for _, e := range d.Events {
			if len(page) == room {
				pages, page = append(pages, page), []row{{title: d.Title}}
			}
			page = append(page, row{e: e})
		}
	}
	pages = append(pages, page)
	at := min(a.At, len(pages)-1)
	tall := (u.h - y - u.s(30)) / room
	small, f := u.face(medium, 32), u.face(regular, 38)
	for i, r := range pages[at] {
		base := y + i*tall + tall/2 + u.s(14)
		if r.title != "" {
			text(u.page, small, r.title, x, base+u.s(4), 0, blue)
			continue
		}
		ink, when := white, soft
		if r.e.Over {
			ink, when = faint, faint
		}
		text(u.page, f, r.e.When, x, base, 0, when)
		text(u.page, f, clip(f, strings.TrimSpace(r.e.Text), w-u.s(210)), x+u.s(210), base, 0, ink)
	}
	u.turner(at, len(pages))
}
