package assistant

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
	"github.com/HuskerMinion/techo5/echod/internal/feature/page"
	"github.com/HuskerMinion/techo5/echod/internal/feature/recipe"
	"github.com/HuskerMinion/techo5/echod/internal/lib/hass"
	"github.com/HuskerMinion/techo5/echod/internal/lib/llm"
)

// Lists and the calendar for a device paired with JustAI: the ones Home Assistant has, by voice and on the
// screen.

// argStrings is a list of words, or one alone.
func argStrings(a map[string]any, k string) []string {
	var out []string
	switch v := a[k].(type) {
	case string:
		out = append(out, v)
	case []any:
		for _, x := range v {
			if s, _ := x.(string); strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
	}
	return out
}

func strs(desc string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": desc}
}

const whichList = "Which list, by its name; leave out for the shopping list."

func listTools() []tool {
	return []tool{
		{llm.Tool{Name: "add_todo", Description: "Put one or more things on a shopping or to-do list of the house. For somebody to be reminded at a time use a reminder instead.",
			Parameters: object(map[string]any{
				"items": strs("Each thing by itself, with its amount if one was said, like \"2 Liter Milch\"."),
				"list":  str(whichList),
			}, "items")},
			func(a map[string]any) (string, error) {
				entity, err := home.Get().PickList(argString(a, "list"))
				if err != nil {
					return "", err
				}
				return addTo(entity, argStrings(a, "items"))
			}},

		{llm.Tool{Name: "read_todo", Description: "What is still on a shopping or to-do list of the house. It is shown on the screen as well, if there is one: of a long list read out only how many and the first few.",
			Parameters: object(map[string]any{"list": str(whichList)})},
			func(a map[string]any) (string, error) {
				entity, err := home.Get().PickList(argString(a, "list"))
				if err != nil {
					return "", err
				}
				name := home.Get().TodoName(entity)
				items, err := hass.Get().TodoItems(entity)
				if err != nil {
					return "", err
				}
				showPage(page.Page{Kind: page.List, Entity: entity})
				if len(items) == 0 {
					return "nothing is left on the list " + name, nil
				}
				var words []string
				for _, i := range items[:min(len(items), 100)] {
					words = append(words, i.Summary)
				}
				return fmt.Sprintf("%d on the list %s: %s", len(items), name, strings.Join(words, "; ")), nil
			}},

		{llm.Tool{Name: "finish_todo", Description: "Tick things off a shopping or to-do list (bought, done), or take them off it when they were put there by mistake.",
			Parameters: object(map[string]any{
				"items":  strs("The things, as on the list or as said."),
				"list":   str(whichList),
				"remove": map[string]any{"type": "boolean", "description": "True to take them off without having done them."},
			}, "items")},
			func(a map[string]any) (string, error) {
				entity, err := home.Get().PickList(argString(a, "list"))
				if err != nil {
					return "", err
				}
				remove, _ := a["remove"].(bool)
				did, missed, err := home.Get().FinishTodoItems(entity, argStrings(a, "items"), remove)
				if err != nil {
					return "", err
				}
				out := "nothing was changed"
				if len(did) > 0 {
					out = "ticked off: " + strings.Join(did, "; ")
					if remove {
						out = "taken off: " + strings.Join(did, "; ")
					}
				}
				if len(missed) > 0 {
					out += ". Not found, or more than one like it: " + strings.Join(missed, "; ") + " (read_todo says what is on the list)"
				}
				return out, nil
			}},
	}
}

func addTo(entity string, items []string) (string, error) {
	if len(items) == 0 {
		return "", errors.New("nothing was named")
	}
	added, there, err := home.Get().AddTodoItems(entity, items[:min(len(items), 60)])
	name := home.Get().TodoName(entity)
	out := "nothing new for the list " + name
	if len(added) > 0 {
		out = "on the list " + name + " now: " + strings.Join(added, "; ")
	}
	if len(there) > 0 {
		out += ". Already on it: " + strings.Join(there, "; ")
	}
	if err != nil {
		return "", fmt.Errorf("%w; %s", err, out)
	}
	return out, nil
}

// showPage puts p on the screen of a device that has one.
func showPage(p page.Page) {
	if onScreen() {
		page.Show(p)
	}
}

// IngredientsToList puts the open recipe's ingredients on the shopping list, but for those in without.
func IngredientsToList(without []string) (string, error) {
	r, ok := recipe.Open()
	if !ok {
		return "no recipe is open", nil
	}
	entity := home.Get().ShoppingList()
	if entity == "" {
		return "", errors.New("the house has no shopping list")
	}
	return addTo(entity, leaveOut(r.Ingredients, without))
}

// leaveOut is items without those that have one of the words in without in them.
func leaveOut(items, without []string) []string {
	var out []string
next:
	for _, i := range items {
		for _, w := range without {
			if w = strings.ToLower(strings.TrimSpace(w)); w != "" && strings.Contains(strings.ToLower(i), w) {
				continue next
			}
		}
		out = append(out, i)
	}
	return out
}

func agendaTools() []tool {
	var out []tool
	if home.Get().ShoppingList() != "" {
		out = append(out, tool{llm.Tool{Name: "recipe_to_list", Description: "Put the ingredients of the recipe that is open on the shopping list.",
			Parameters: object(map[string]any{"without": strs("Ingredients to leave out, because they are in the house (salt, water).")})},
			func(a map[string]any) (string, error) { return IngredientsToList(argStrings(a, "without")) }})
	}
	calendars := len(home.Get().CalendarSources()) > 0
	if calendars {
		out = append(out, tool{llm.Tool{Name: "add_event", Description: "Write an appointment into the house's calendar. Say afterwards what was written, with day and time.",
			Parameters: object(map[string]any{
				"name":     str("What it is."),
				"date":     str("The day, YYYY-MM-DD."),
				"time":     str("When it begins, HH:MM in 24 hours. Leave out for a whole day."),
				"minutes":  num("How long it goes; an hour if not said."),
				"days":     num("For whole days: how many; one if not said."),
				"location": str("Where, if said."),
				"calendar": str("Which calendar, only if one was named."),
			}, "name", "date")}, addEvent})
	}
	if onScreen() {
		out = append(out, tool{llm.Tool{Name: "show_page", Description: "Put a page on this device's screen, or take it away: a list of the house, the appointments, or the weather here.",
			Parameters: object(map[string]any{
				"page": map[string]any{"type": "string", "enum": []string{"list", "calendar", "weather", "none"}, "description": "none takes the page away."},
				"list": str(whichList),
				"date": str("For the calendar: the first day, YYYY-MM-DD; today if left out."),
			}, "page")},
			func(a map[string]any) (string, error) {
				switch argString(a, "page") {
				case "list":
					entity, err := home.Get().PickList(argString(a, "list"))
					if err != nil {
						return "", err
					}
					showPage(page.Page{Kind: page.List, Entity: entity})
					return "the list " + home.Get().TodoName(entity) + " is on the screen", nil
				case "calendar":
					if !calendars {
						return "", errors.New("the house has no calendars")
					}
					p := page.Page{Kind: page.Agenda}
					if d := argString(a, "date"); d != "" {
						t, err := time.ParseInLocation(time.DateOnly, d, time.Local)
						if err != nil {
							return "", fmt.Errorf("%q is not a date as YYYY-MM-DD", d)
						}
						p.From = t
					}
					showPage(p)
					return "the appointments are on the screen", nil
				case "weather":
					showPage(page.Page{Kind: page.Weather})
					return "the weather is on the screen", nil
				case "none":
					page.Close()
					return "the page is gone", nil
				}
				return "", errors.New("page is list, calendar, weather or none")
			}})
	}
	return out
}

func addEvent(a map[string]any) (string, error) {
	e, err := eventFrom(a)
	if err != nil {
		return "", err
	}
	name, err := home.Get().AddEvent(argString(a, "calendar"), e)
	if err != nil {
		return "", err
	}
	when := e.Start.Format("Monday January 2 2006, 15:04")
	if e.AllDay {
		when = e.Start.Format("Monday January 2 2006, all day")
	}
	return fmt.Sprintf("written into the calendar %s: %s, %s", name, e.Summary, when), nil
}

func eventFrom(a map[string]any) (hass.Event, error) {
	e := hass.Event{Summary: argString(a, "name"), Location: argString(a, "location")}
	day, err := time.ParseInLocation(time.DateOnly, argString(a, "date"), time.Local)
	if err != nil {
		return e, errors.New("date is a day as YYYY-MM-DD")
	}
	at := argString(a, "time")
	if at == "" {
		days := 1
		if n, ok := argNumber(a, "days"); ok {
			days = int(max(1, min(n, 60)))
		}
		e.Start, e.End, e.AllDay = day, day.AddDate(0, 0, days), true
		return e, nil
	}
	h, m, err := clock(at)
	if err != nil {
		return e, err
	}
	minutes := 60.0
	if n, ok := argNumber(a, "minutes"); ok && n > 0 {
		minutes = min(n, 14*24*60)
	}
	e.Start = time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, time.Local)
	e.End = e.Start.Add(time.Duration(minutes) * time.Minute)
	return e, nil
}

// listsPrompt tells the model the names of the lists, so it need not ask for them.
func listsPrompt() string {
	lists := home.Get().TodoLists()
	if len(lists) == 0 {
		return ""
	}
	names := make([]string, len(lists))
	for i, l := range lists {
		names[i] = home.Get().TodoName(l)
	}
	s := " The house's lists: " + strings.Join(names, ", ") + "."
	if p, ok := page.Open(); ok && p.Kind == page.List {
		s += " On the screen now: " + home.Get().TodoName(p.Entity) + "; that list is meant when none is named."
	}
	return s
}
