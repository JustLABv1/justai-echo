package house

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/HuskerMinion/techo5/echod/internal/config"
)

// Topics are what can be asked about besides the kinds.
var Topics = map[string][]string{
	"temperature": {"temperature"},
	"humidity":    {"humidity"},
	"openings":    {"door", "window", "opening", "garage_door"},
	"presence":    {"motion", "occupancy", "presence"},
	"alarms":      {"smoke", "gas", "moisture", "carbon_dioxide", "carbon_monoxide"},
	"battery":     {"battery"},
	"power":       {"power"},
}

const mostTold = 40

// Tell says how things are: those of a kind or topic, in a room, or by a part of their name.
func Tell(about, room, name string) (string, error) {
	h, err := now()
	if err != nil {
		return "", err
	}
	where := ""
	if room != "" && !whole(room) {
		r, ok := findRoom(room, h.Rooms)
		if !ok {
			return "", fmt.Errorf("there is no room %q; the rooms are: %s", room, strings.Join(h.Rooms, ", "))
		}
		where = r
	}
	never := config.Get().House.Never
	classes, topic := Topics[about]
	var list []Thing
	for _, t := range h.Things {
		sensor := t.Domain() == "sensor" || t.Domain() == "binary_sensor"
		switch {
		case slices.Contains(never, t.ID), name == "" && segment.MatchString(t.Name), where != "" && t.Room != where, name != "" && !holds(plain(t.Name+" "+t.Device), plain(name)):
			continue
		case topic && sensor && slices.Contains(classes, t.class()):
		case about == "temperature" && t.Domain() == "climate":
		case about == "openings" && t.Domain() == "cover" && kindOf(t) == "security":
		case !topic && about != "" && !sensor && kindOf(t) == about:
		case about == "" && (name != "" || where != "" && kindOf(t) != "scene" && kindOf(t) != "script"):
		default:
			continue
		}
		list = append(list, t)
	}
	if len(list) == 0 {
		return "nothing of that is known in " + orHouse(where), nil
	}
	// Of a whole house only what somebody would say is told: what is on, open or low, and how many are not.
	var out []string
	quiet, away := 0, 0
	for _, t := range list {
		switch {
		case !t.Reachable() || t.State == "unknown" && kindOf(t) != "script":
			away++
			if name != "" || len(list) == 1 {
				out = append(out, t.Name+": not reachable")
			}
			continue
		case name == "" && !worthTelling(t, about):
			quiet++
			continue
		}
		out = append(out, words(t))
	}
	more := len(out) - mostTold
	if more > 0 {
		out = append(out[:mostTold], fmt.Sprintf("and %d more", more))
	}
	if quiet > 0 {
		out = append(out, fmt.Sprintf("%d others are %s", quiet, still(about)))
	}
	if away > 0 && name == "" {
		out = append(out, fmt.Sprintf("%d cannot be reached", away))
	}
	return strings.Join(out, "; "), nil
}

func worthTelling(t Thing, about string) bool {
	switch t.class() {
	case "battery":
		v, ok := percentOf(t)
		return t.Domain() == "binary_sensor" && t.State == "on" || ok && v <= 20
	case "power":
		v, ok := percentOf(t)
		return about == "power" && ok && v >= 1
	}
	switch t.Domain() {
	case "binary_sensor", "light", "switch", "input_boolean", "fan", "humidifier", "siren":
		return t.State == "on"
	case "media_player":
		return t.State == "playing" || t.State == "on" || t.State == "paused"
	case "cover", "valve":
		return t.State != "closed"
	}
	return true
}

func percentOf(t Thing) (float64, bool) {
	var v float64
	_, err := fmt.Sscan(t.State, &v)
	return v, err == nil
}

func still(about string) string {
	switch about {
	case "openings", "cover":
		return "closed"
	case "battery":
		return "full enough"
	case "presence", "alarms":
		return "quiet"
	}
	return "off or have nothing to tell"
}

// words is one thing as it is now.
func words(t Thing) string {
	name := t.Name
	if t.Room != "" && !strings.Contains(plain(name), plain(t.Room)) {
		name += " (" + t.Room + ")"
	}
	state := strings.ReplaceAll(t.State, "_", " ")
	if len(state) > 60 {
		state = state[:60]
	}
	switch t.Domain() {
	case "sensor":
		if v, ok := percentOf(t); ok {
			state = fmt.Sprintf("%g", math.Round(v*10)/10)
		}
		if u, _ := t.Attrs["unit_of_measurement"].(string); u != "" {
			state += " " + u
		}
	case "binary_sensor":
		on := t.State == "on"
		say := func(yes, no string) {
			state = no
			if on {
				state = yes
			}
		}
		switch t.class() {
		case "door", "window", "opening", "garage_door":
			say("open", "closed")
		case "lock":
			say("unlocked", "locked")
		case "motion", "occupancy", "presence":
			say("something there", "nothing there")
		case "battery":
			say("battery is low", "battery is fine")
		default:
			say("alarm: "+strings.ReplaceAll(t.class(), "_", " "), "fine")
		}
	case "light":
		if b, ok := t.number("brightness"); ok && t.State == "on" {
			state += fmt.Sprintf(" at %.0f%%", b/255*100)
		}
	case "cover", "valve":
		if p, ok := t.number("current_position"); ok && p > 0 && p < 100 {
			state += fmt.Sprintf(", %.0f%% open", p)
		}
	case "fan":
		if p, ok := t.number("percentage"); ok && t.State == "on" {
			state += fmt.Sprintf(" at %.0f%%", p)
		}
	case "climate", "water_heater":
		if v, ok := t.number("temperature"); ok {
			state += fmt.Sprintf(", set to %g degrees", v)
		}
		if v, ok := t.number("current_temperature"); ok {
			state += fmt.Sprintf(", %g degrees now", v)
		}
	case "button", "input_button", "scene":
		state = kindOf(t)
	}
	return name + ": " + state
}

const mostPrompt = 7000

// Prompt tells the model of the house before anything is said, so that a light goes on with one call: its rooms
// and what is in them, by name.
func Prompt() string {
	if !On() {
		return ""
	}
	h := lately()
	if len(h.Things) == 0 {
		return ""
	}
	var s strings.Builder
	s.WriteString("\n\nThe house, from Home Assistant. Control it with house_control, in one call, with the names below exactly as they are written; ask how things are with house_state. " +
		"For the light of a room give the room and kind light, not the lamps. Without a room it is this device's. " +
		"More things than these exist: look for one by a part of its name with house_state before saying there is none. " +
		"After controlling something say only \"Okay\" or two or three words; say more when something was not done.")
	if r := Room(); r != "" {
		fmt.Fprintf(&s, " This device is in the room %s.", r)
	} else {
		s.WriteString(" Which room this device is in is not known: ask when it matters, and keep the answer with house_room.")
	}
	var no []string
	for _, k := range Kinds {
		if !Allowed(k.Name) {
			no = append(no, k.Name)
		}
	}
	if len(no) > 0 {
		fmt.Fprintf(&s, " Not allowed by voice: %s. Closing and locking always is.", strings.Join(no, ", "))
	}
	never := config.Get().House.Never
	rooms := append(slices.Clone(h.Rooms), "")
	for _, room := range rooms {
		byKind := map[string][]string{}
		for _, t := range h.Things {
			k := kindOf(t)
			if k == "" || t.Room != room || !Allowed(k) && k != "security" || slices.Contains(never, t.ID) || !main(t) {
				continue
			}
			if !slices.Contains(byKind[k], t.Name) {
				byKind[k] = append(byKind[k], t.Name)
			}
		}
		if len(byKind) == 0 {
			continue
		}
		line := "\n" + room + " - "
		if room == "" {
			line = "\nNo room - "
		}
		for _, k := range Kinds {
			if n := byKind[k.Name]; len(n) > 0 {
				line += k.Name + ": " + strings.Join(n, ", ") + ". "
			}
		}
		if s.Len()+len(line) > mostPrompt {
			s.WriteString("\nThe other rooms are left out here: " + strings.Join(h.Rooms, ", "))
			break
		}
		s.WriteString(strings.TrimRight(line, " "))
	}
	return s.String()
}

// main is whether a thing is one somebody would name, not one of the many switches of another device, the
// piece of a light strip, or what has only an address for a name.
func main(t Thing) bool {
	if !t.Reachable() && t.Domain() != "climate" || segment.MatchString(t.Name) || strings.HasPrefix(t.Name, "0x") {
		return false
	}
	switch t.Domain() {
	case "switch":
		return t.Device == "" || t.class() == "outlet" || plain(t.Name) == plain(t.Device)
	case "button":
		return t.Device == "" || plain(t.Name) == plain(t.Device)
	}
	return true
}
