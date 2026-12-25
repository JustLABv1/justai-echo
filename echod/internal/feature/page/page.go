// Package page is the page somebody asked for on the screen of a device paired with JustAI: a list, the
// days to come or the weather. The assistant puts it up (feature/assistant), the screen draws it (feature/display). One at
// a time, and it goes by itself.
package page

import (
	"sync"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/lib/hass"
	"github.com/HuskerMinion/techo5/echod/internal/lib/hook"
)

type Kind string

const (
	List    Kind = "list"
	Agenda  Kind = "agenda"
	Weather Kind = "weather"
)

// Page is what is up. Entity is the list's, From the first day of an agenda, and At how many pages it has
// been turned.
type Page struct {
	Kind   Kind
	Entity string
	From   time.Time
	At     int
	There  *There // the weather of a place that is not this one
}

// There is the weather somewhere else, as it was asked for.
type There struct {
	Place, Condition, Temp string
	Days                   []hass.Day
}

// forgotten is how long after somebody last touched it a page goes: a list is carried through the kitchen
// longer than a calendar is looked at.
var forgotten = map[Kind]time.Duration{List: 10 * time.Minute, Agenda: 2 * time.Minute, Weather: time.Minute}

// Changed fires when a page is put up, turned or taken away. Listeners must not block.
var Changed hook.Hook[struct{}]

var (
	mu   sync.Mutex
	up   *Page
	used time.Time
	now  = time.Now
)

func Show(p Page) {
	mu.Lock()
	up, used = &p, now()
	mu.Unlock()
	Changed.Emit(struct{}{})
}

// Open is the page that is up.
func Open() (Page, bool) {
	mu.Lock()
	defer mu.Unlock()
	if up == nil || now().Sub(used) > forgotten[up.Kind] {
		up = nil
		return Page{}, false
	}
	return *up, true
}

// Turn goes by pages on or back, never before the first.
func Turn(by int) {
	mu.Lock()
	if up != nil {
		up.At, used = max(0, up.At+by), now()
	}
	mu.Unlock()
	Changed.Emit(struct{}{})
}

// Touched keeps the page up for longer.
func Touched() {
	mu.Lock()
	used = now()
	mu.Unlock()
}

func Close() {
	mu.Lock()
	up = nil
	mu.Unlock()
	Changed.Emit(struct{}{})
}
