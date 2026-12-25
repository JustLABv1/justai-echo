package home

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/lib/hass"
)

// Lists and calendars for a device paired with JustAI: named as people name them, ticked off, taken off
// and written in by voice.

// shoppingNames are what a shopping list has in its name.
var shoppingNames = []string{"einkauf", "shopping", "grocer", "lebensmittel"}

func isShopping(name string) bool {
	name = strings.ToLower(name)
	return slices.ContainsFunc(shoppingNames, func(w string) bool { return strings.Contains(name, w) })
}

// shoppingFirst is the lists by entity in the order of their names, shopping lists before the others.
func shoppingFirst(names map[string]string) []string {
	ids := slices.Collect(maps.Keys(names))
	slices.SortFunc(ids, func(a, b string) int {
		sa, sb := isShopping(names[a]+a), isShopping(names[b]+b)
		if sa != sb {
			if sa {
				return -1
			}
			return 1
		}
		return strings.Compare(names[a]+a, names[b]+b)
	})
	return ids
}

// plainName is a list's or a calendar's name without the account it belongs to: some services put a mail
// address in it, which nobody wants read out or on the wall.
func plainName(name string) string {
	var kept []string
	for _, w := range strings.Fields(name) {
		if !strings.Contains(w, "@") {
			kept = append(kept, w)
		}
	}
	return strings.Trim(strings.Join(kept, " "), " -–:·|,()[]")
}

// ShoppingList is the list shopping goes on, "" when none can be told: the one named for it, or the only one.
func (f *Feature) ShoppingList() string {
	lists := f.TodoLists()
	for _, l := range lists {
		if isShopping(f.TodoName(l) + l) {
			return l
		}
	}
	if len(lists) == 1 {
		return lists[0]
	}
	return ""
}

// PickList is the list asked for by name, the shopping list when none was named.
func (f *Feature) PickList(asked string) (string, error) {
	entity, err := f.pickList(asked)
	if err != nil && (isShopping(asked) || strings.TrimSpace(listWords.Replace(strings.ToLower(asked))) == "") {
		if s := f.ShoppingList(); s != "" {
			return s, nil
		}
	}
	return entity, err
}

// AddTodoItems adds items to the list, leaving out those already on it, and says which were added.
func (f *Feature) AddTodoItems(entity string, items []string) (added, there []string, err error) {
	have, err := hass.Get().TodoItems(entity)
	if err != nil {
		return nil, nil, err
	}
	on := map[string]bool{}
	for _, i := range have {
		on[strings.ToLower(strings.TrimSpace(i.Summary))] = true
	}
	defer f.stale(entity)
	for _, item := range items {
		item = capRunes(strings.TrimSpace(item), todoTextRunes)
		key := strings.ToLower(item)
		switch {
		case item == "":
			continue
		case on[key]:
			there = append(there, item)
			continue
		}
		if err := hass.Get().AddTodo(entity, item); err != nil {
			return added, there, err
		}
		on[key] = true
		added = append(added, item)
	}
	return added, there, nil
}

// stale has a list read again at its next look.
func (f *Feature) stale(entity string) {
	todo.Lock()
	if l := todo.lists[entity]; l != nil {
		l.at = time.Time{}
	}
	todo.Unlock()
	f.Changed.Emit(struct{}{})
}

// FinishTodoItems ticks items off the list, or takes them off it, each named as somebody says it. It says
// which it did and which it did not find.
func (f *Feature) FinishTodoItems(entity string, items []string, remove bool) (did, missed []string, err error) {
	have, err := hass.Get().TodoItems(entity)
	if err != nil {
		return nil, nil, err
	}
	defer f.stale(entity)
	for _, want := range items {
		i := matchItem(have, want)
		if i < 0 {
			missed = append(missed, want)
			continue
		}
		if remove {
			err = hass.Get().Call("todo", "remove_item", map[string]any{"entity_id": entity, "item": have[i].UID})
		} else {
			err = hass.Get().CompleteTodo(entity, have[i].UID)
		}
		if err != nil {
			return did, missed, err
		}
		did = append(did, have[i].Summary)
		have = slices.Delete(have, i, i+1)
	}
	return did, missed, nil
}

// matchItem is the item want means, -1 for none: the one that says just that, else the only one that has
// it in it ("Milch" for "2 Liter Milch").
func matchItem(items []hass.TodoItem, want string) int {
	want = strings.ToLower(strings.TrimSpace(want))
	if want == "" {
		return -1
	}
	found := -1
	for i, it := range items {
		have := strings.ToLower(strings.TrimSpace(it.Summary))
		if have == want {
			return i
		}
		if strings.Contains(have, want) || len(have) > 3 && strings.Contains(want, have) {
			if found >= 0 {
				return -1 // more than one: not a guess
			}
			found = i
		}
	}
	return found
}

// CalendarName is a calendar's name as people say it.
func (f *Feature) CalendarName(id string) string {
	for _, c := range f.Calendars() {
		if c.ID == id {
			if n := plainName(c.Name); n != "" {
				return n
			}
		}
	}
	return todoNameFrom(strings.TrimPrefix(id, "calendar."))
}

// createsEvents is the bit of a calendar's supported_features that says events can be written into it.
const createsEvents = 1

// AddEvent writes an event into the calendar asked for, or the first that takes one, and says which.
func (f *Feature) AddEvent(asked string, e hass.Event) (string, error) {
	if e.Summary = capRunes(strings.TrimSpace(e.Summary), titleRunes); e.Summary == "" {
		return "", errors.New("an event has a name")
	}
	if !hass.Get().Ready() {
		return "", errors.New("Home Assistant is not connected")
	}
	list, err := hass.Get().Calendars()
	if err != nil {
		return "", err
	}
	shown := f.CalendarSources()
	asked = strings.ToLower(strings.TrimSpace(asked))
	var takes []string
	for _, c := range list {
		s, err := hass.Get().State(c.ID)
		if err != nil {
			continue
		}
		if v, _ := s.Attributes["supported_features"].(float64); int(v)&createsEvents == 0 {
			continue
		}
		name := plainName(c.Name)
		takes = append(takes, name)
		if asked != "" && !strings.Contains(strings.ToLower(name), asked) || asked == "" && !slices.Contains(shown, c.ID) {
			continue
		}
		data := map[string]any{"entity_id": c.ID, "summary": e.Summary}
		if e.Location != "" {
			data["location"] = capRunes(e.Location, titleRunes)
		}
		if e.AllDay {
			data["start_date"], data["end_date"] = e.Start.Format(time.DateOnly), e.End.Format(time.DateOnly)
		} else {
			data["start_date_time"], data["end_date_time"] = e.Start.Format(time.RFC3339), e.End.Format(time.RFC3339)
		}
		if err := hass.Get().Call("calendar", "create_event", data); err != nil {
			return "", err
		}
		calendar.Lock()
		for _, m := range calendar.months {
			m.at = time.Time{}
		}
		calendar.Unlock()
		f.Changed.Emit(struct{}{})
		return name, nil
	}
	if len(takes) == 0 {
		return "", errors.New("none of the house's calendars can be written to")
	}
	return "", fmt.Errorf("no such calendar; those that can be written to are: %s", strings.Join(takes, ", "))
}
