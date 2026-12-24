package house

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/HuskerMinion/techo5/echod/internal/config"
)

// Actions are what a thing can be told to do.
var Actions = []string{"turn_on", "turn_off", "toggle", "set", "up", "down", "color", "mode", "open", "close", "stop",
	"start", "pause", "dock", "next", "previous", "lock", "unlock", "arm_home", "arm_away", "arm_night", "disarm"}

// Request is something to be done, as it was asked for.
type Request struct {
	Action string
	// Names are the things by name. Without any it is all of one Kind in Room.
	Names []string
	// Room is a room's name, empty for the device's own, or "all" for the whole house.
	Room string
	Kind string
	// Value is the percent, or the degrees of a heating, when HasValue.
	Value    float64
	HasValue bool
	// Text is a color or a mode.
	Text string
}

// whole is the words for every room.
func whole(room string) bool {
	switch plain(room) {
	case "all", "alle", "everywhere", "ueberall", "house", "haus", "whole house", "ganzes haus", "zuhause", "home":
		return true
	}
	return false
}

var segment = regexp.MustCompile(`(?i) segment \d+$`)

// Do does what was asked for and says what came of it, in words for the model.
func Do(r Request) (string, error) {
	if !slices.Contains(Actions, r.Action) {
		return "", fmt.Errorf("there is no action %q", r.Action)
	}
	h, err := now()
	if err != nil {
		return "", err
	}
	chosen, err := choose(h, r)
	if err != nil {
		return "", err
	}
	return carryOut(chosen, r)
}

// choose is the things a request means.
func choose(h home, r Request) ([]Thing, error) {
	never := config.Get().House.Never
	var can []Thing
	for _, t := range h.Things {
		if k := kindOf(t); k != "" && !slices.Contains(never, t.ID) && (r.Kind == "" || r.Kind == k) && does(t, r.Action) {
			can = append(can, t)
		}
	}
	if len(r.Names) > 0 {
		var out []Thing
		for _, n := range r.Names {
			found, err := named(h, can, n, r)
			if err != nil {
				return nil, err
			}
			for _, t := range found {
				if !slices.ContainsFunc(out, func(o Thing) bool { return o.ID == t.ID }) {
					out = append(out, t)
				}
			}
		}
		return out, nil
	}
	if r.Kind == "" {
		r.Kind = meant(r.Action)
	}
	switch r.Kind {
	case "light", "cover", "climate", "fan", "media":
	case "":
		return nil, errors.New("say which things by name, or the kind")
	default:
		return nil, fmt.Errorf("things of the kind %s are controlled one at a time, by name", r.Kind)
	}
	room := ""
	if !whole(r.Room) {
		room = r.Room
		if room == "" {
			if room = config.Get().House.Room; room == "" {
				room = h.Room
			}
			if room == "" {
				return nil, errors.New("no room was named, and which room this device is in is not known: ask for the room")
			}
		}
		found, ok := findRoom(room, h.Rooms)
		if !ok {
			return nil, fmt.Errorf("there is no room %q; the rooms are: %s", room, strings.Join(h.Rooms, ", "))
		}
		room = found
	}
	var out []Thing
	for _, t := range can {
		if kindOf(t) == r.Kind && (room == "" || t.Room == room) {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("there is nothing of the kind %s in %s", r.Kind, orHouse(room))
	}
	if r.Kind != "light" {
		return out, nil
	}
	lit := slices.DeleteFunc(slices.Clone(out), func(t Thing) bool { return t.State != "on" })
	switch r.Action {
	case "turn_off":
		return lit, nil // none when it is dark already
	case "up", "down", "set", "color":
		if len(lit) > 0 {
			return lit, nil // brighter means the lamps that are on
		}
	}
	// "The light in the kitchen" is the group of that name where there is one, not every lamp and strip.
	for _, t := range out {
		if room != "" && plain(t.Name) == plain(room) && t.Reachable() {
			return []Thing{t}, nil
		}
	}
	return slices.DeleteFunc(out, func(t Thing) bool { return segment.MatchString(t.Name) }), nil
}

func orHouse(room string) string {
	if room == "" {
		return "the house"
	}
	return room
}

// meant is the kind an action speaks of when none was named.
func meant(action string) string {
	switch action {
	case "color":
		return "light"
	case "open", "close":
		return "cover"
	}
	return ""
}

// named is the things a name means.
func named(h home, can []Thing, name string, r Request) ([]Thing, error) {
	want := plain(name)
	if want == "" {
		return nil, errors.New("a name is empty")
	}
	room := r.Room
	if whole(room) {
		room = ""
	}
	if found, ok := findRoom(room, h.Rooms); ok {
		room = found
	}
	var same, part []Thing
	for _, t := range can {
		if t.ID == name {
			return []Thing{t}, nil
		}
		p := plain(t.Name)
		switch {
		case p == want || (t.Room != "" && p == plain(t.Room)+" "+want && (room == "" || t.Room == room)):
			same = append(same, t)
		case holds(p, want):
			part = append(part, t)
		}
	}
	for _, list := range [][]Thing{same, part} {
		if len(list) == 0 {
			continue
		}
		list = narrow(list, func(t Thing) bool { return t.Room == room })
		list = narrow(list, Thing.Reachable)
		// "Kitchen on" is its light, though its heating and a speaker bear the name as well.
		for _, k := range []string{"light", "switch", "cover"} {
			list = narrow(list, func(t Thing) bool { return kindOf(t) == k })
		}
		list = narrow(list, func(t Thing) bool { return Allowed(kindOf(t)) || safely(t, r.Action) })
		alike := !slices.ContainsFunc(list, func(t Thing) bool { return plain(t.Name) != plain(list[0].Name) || t.Domain() != list[0].Domain() })
		if len(list) == 1 || alike {
			return list, nil
		}
		return nil, fmt.Errorf("%q could be one of these, ask which: %s", name, someNames(list))
	}
	if near := similar(h, want); near != "" {
		return nil, fmt.Errorf("there is nothing called %q that can do that; there is: %s", name, near)
	}
	return nil, fmt.Errorf("there is nothing called %q that can do that", name)
}

// narrow keeps what is so, unless that leaves nothing.
func narrow(list []Thing, so func(Thing) bool) []Thing {
	var out []Thing
	for _, t := range list {
		if so(t) {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		return list
	}
	return out
}

// holds is whether every word of want is in name.
func holds(name, want string) bool {
	for _, w := range strings.Fields(want) {
		if !strings.Contains(name, w) {
			return false
		}
	}
	return true
}

func similar(h home, want string) string {
	var out []Thing
	for _, t := range h.Things {
		if kindOf(t) != "" && slices.ContainsFunc(strings.Fields(want), func(w string) bool { return len(w) > 3 && strings.Contains(plain(t.Name), w) }) {
			out = append(out, t)
		}
	}
	return someNames(out)
}

func someNames(list []Thing) string {
	var out []string
	for _, t := range list[:min(len(list), 10)] {
		n := t.Name
		if t.Room != "" && !strings.Contains(plain(n), plain(t.Room)) {
			n += " (" + t.Room + ")"
		}
		n += " [" + kindOf(t) + "]"
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	if len(list) > 10 {
		out = append(out, "and more")
	}
	return strings.Join(out, "; ")
}

// does is whether a thing knows an action at all.
func does(t Thing, action string) bool {
	_, _, _, err := order(t, Request{Action: action, HasValue: true, Value: 50, Text: "?"})
	return !errors.Is(err, errNotIts)
}

var errNotIts = errors.New("it cannot do that")

// order is the Home Assistant service, and its data, that has t do what r asks.
func order(t Thing, r Request) (domain, service string, data map[string]any, err error) {
	d := t.Domain()
	plainly := func(service string) (string, string, map[string]any, error) { return d, service, nil, nil }
	with := func(service, k string, v any) (string, string, map[string]any, error) {
		return d, service, map[string]any{k: v}, nil
	}
	fail := func(format string, a ...any) (string, string, map[string]any, error) {
		return "", "", nil, fmt.Errorf(format, a...)
	}
	percent := math.Round(max(0, min(100, r.Value)))
	if r.Action == "set" && !r.HasValue {
		return fail("a value is needed")
	}
	switch d {
	case "light":
		now, _ := t.number("brightness")
		now = now / 255 * 100
		switch r.Action {
		case "turn_on", "turn_off", "toggle":
			return plainly(r.Action)
		case "set", "up", "down":
			if !dims(t) {
				return fail("this light can only be on or off")
			}
			switch {
			case r.Action == "set" && percent == 0, r.Action == "down" && t.State != "on":
				return plainly("turn_off")
			case r.Action == "set":
			case r.Action == "up":
				percent = min(100, now+step(r))
			default:
				percent = max(5, now-step(r))
			}
			return with("turn_on", "brightness_pct", math.Round(percent))
		case "color":
			return light(t, r.Text)
		}
	case "switch", "input_boolean":
		switch r.Action {
		case "turn_on", "turn_off", "toggle":
			return plainly(r.Action)
		}
	case "fan":
		now, _ := t.number("percentage")
		switch r.Action {
		case "turn_on", "turn_off", "toggle":
			return plainly(r.Action)
		case "set":
			return with("set_percentage", "percentage", percent)
		case "up":
			return with("set_percentage", "percentage", min(100, math.Round(now+step(r))))
		case "down":
			return with("set_percentage", "percentage", max(1, math.Round(now-step(r))))
		case "mode":
			return pick(t, r.Text, "preset_modes", "set_preset_mode", "preset_mode")
		}
	case "humidifier":
		switch r.Action {
		case "turn_on", "turn_off", "toggle":
			return plainly(r.Action)
		case "set":
			return with("set_humidity", "humidity", percent)
		}
	case "cover", "valve":
		switch r.Action {
		case "open", "up", "turn_on":
			return plainly("open_" + d)
		case "close", "down", "turn_off":
			return plainly("close_" + d)
		case "stop":
			return plainly("stop_" + d)
		case "set":
			if _, ok := t.number("current_position"); !ok {
				return fail("it can only open and close, not go part of the way")
			}
			return with("set_"+d+"_position", "position", percent)
		}
	case "climate", "water_heater":
		now, known := t.number("temperature")
		low, high := 5.0, 30.0
		if v, ok := t.number("min_temp"); ok {
			low = v
		}
		if v, ok := t.number("max_temp"); ok {
			high = v
		}
		switch r.Action {
		case "turn_on", "turn_off":
			return plainly(r.Action)
		case "set":
			if r.Value < low || r.Value > high {
				return fail("it takes %g to %g degrees", low, high)
			}
			return with("set_temperature", "temperature", r.Value)
		case "up", "down":
			if !known {
				return fail("it has no temperature set to go up or down from")
			}
			by := 1.0
			if r.HasValue && r.Value > 0 && r.Value <= 5 {
				by = r.Value
			}
			if r.Action == "down" {
				by = -by
			}
			return with("set_temperature", "temperature", max(low, min(high, now+by)))
		case "mode":
			if d == "climate" && slices.Contains(t.list("hvac_modes"), strings.ToLower(strings.TrimSpace(r.Text))) {
				return with("set_hvac_mode", "hvac_mode", strings.ToLower(strings.TrimSpace(r.Text)))
			}
			if d == "climate" {
				_, s, data, err := pick(t, r.Text, "preset_modes", "set_preset_mode", "preset_mode")
				if err != nil {
					err = fmt.Errorf("its modes are: %s", strings.Join(append(t.list("hvac_modes"), t.list("preset_modes")...), ", "))
				}
				return d, s, data, err
			}
		}
	case "media_player":
		now, _ := t.number("volume_level")
		by := 0.1
		if r.HasValue && r.Value > 0 {
			by = min(r.Value, 50) / 100
		}
		switch r.Action {
		case "turn_on", "turn_off", "toggle":
			return plainly(r.Action)
		case "set":
			return with("volume_set", "volume_level", percent/100)
		case "up":
			return with("volume_set", "volume_level", min(1, math.Round((now+by)*100)/100))
		case "down":
			return with("volume_set", "volume_level", max(0, math.Round((now-by)*100)/100))
		case "start":
			return plainly("media_play")
		case "pause":
			return plainly("media_pause")
		case "stop":
			return plainly("media_stop")
		case "next":
			return plainly("media_next_track")
		case "previous":
			return plainly("media_previous_track")
		case "mode":
			return pick(t, r.Text, "source_list", "select_source", "source")
		}
	case "vacuum":
		switch r.Action {
		case "start", "turn_on":
			return plainly("start")
		case "pause", "stop":
			return plainly(r.Action)
		case "dock", "turn_off":
			return plainly("return_to_base")
		case "mode":
			return pick(t, r.Text, "fan_speed_list", "set_fan_speed", "fan_speed")
		}
	case "lawn_mower":
		switch r.Action {
		case "start", "turn_on":
			return plainly("start_mowing")
		case "pause", "stop":
			return plainly("pause")
		case "dock", "turn_off":
			return plainly("dock")
		}
	case "scene", "script":
		switch r.Action {
		case "turn_on", "start", "mode":
			return plainly("turn_on")
		case "turn_off", "stop":
			if d == "script" {
				return plainly("turn_off")
			}
		}
	case "button", "input_button":
		switch r.Action {
		case "turn_on", "start":
			return plainly("press")
		}
	case "lock":
		switch r.Action {
		case "lock", "unlock", "open":
			return plainly(r.Action)
		}
	case "siren":
		switch r.Action {
		case "turn_on", "turn_off":
			return plainly(r.Action)
		}
	case "alarm_control_panel":
		switch r.Action {
		case "arm_home", "arm_away", "arm_night", "disarm":
			_, code := t.Attrs["code_format"].(string)
			if needs, _ := t.Attrs["code_arm_required"].(bool); code && (needs || r.Action == "disarm") {
				return fail("it wants its code, which is not said aloud: this is done in Home Assistant")
			}
			return plainly("alarm_" + r.Action)
		}
	}
	return "", "", nil, errNotIts
}

func step(r Request) float64 {
	if r.HasValue && r.Value > 0 {
		return min(r.Value, 100)
	}
	return 25
}

// dims is whether a light has a brightness.
func dims(t Thing) bool {
	modes := t.list("supported_color_modes")
	return len(modes) == 0 || slices.ContainsFunc(modes, func(m string) bool { return m != "onoff" })
}

var whites = map[string]int{"warm white": 2700, "warm": 2700, "candle": 2200, "neutral white": 4000, "neutral": 4000, "white": 4000,
	"cold white": 6000, "cool white": 6000, "cold": 6000, "daylight": 6500}

var colorName = regexp.MustCompile(`^[a-z]{3,24}$`)

// light has a lamp take a color: a white by its warmth where the lamp has that, or a color by its CSS name.
func light(t Thing, text string) (string, string, map[string]any, error) {
	modes := t.list("supported_color_modes")
	colored := slices.ContainsFunc(modes, func(m string) bool { return slices.Contains([]string{"hs", "rgb", "rgbw", "rgbww", "xy"}, m) })
	want := strings.ToLower(strings.TrimSpace(text))
	if k, ok := whites[want]; ok {
		if slices.Contains(modes, "color_temp") {
			return "light", "turn_on", map[string]any{"color_temp_kelvin": k}, nil
		}
		if colored {
			rgb := map[bool][]int{true: {255, 180, 107}, false: {255, 255, 255}}[k < 3500]
			return "light", "turn_on", map[string]any{"rgb_color": rgb}, nil
		}
		return "", "", nil, errors.New("this light has only one white")
	}
	if !colored && want != "?" {
		return "", "", nil, errors.New("this light has no colors")
	}
	want = strings.ReplaceAll(want, " ", "")
	if want != "?" && !colorName.MatchString(want) {
		return "", "", nil, errors.New("the color is an English CSS color name, or warm white, neutral white or cold white")
	}
	return "light", "turn_on", map[string]any{"color_name": want}, nil
}

// pick is a service that sets one of the choices a thing offers in an attribute.
func pick(t Thing, text, offered, service, key string) (string, string, map[string]any, error) {
	choices := t.list(offered)
	if len(choices) == 0 {
		return "", "", nil, errors.New("it has no modes to choose from")
	}
	for _, c := range choices {
		if plain(c) == plain(text) {
			return t.Domain(), service, map[string]any{key: c}, nil
		}
	}
	return "", "", nil, fmt.Errorf("it offers: %s", strings.Join(choices[:min(len(choices), 25)], ", "))
}

const notAllowed = "is not allowed by voice. Say so plainly; the owner can allow it on this device's setup page, on the card for the house, and nowhere else"

// carryOut has the things do it, those that are told the same in one call.
func carryOut(list []Thing, r Request) (string, error) {
	if len(list) == 0 {
		return "nothing to do: they are off already", nil
	}
	type told struct {
		domain, service, data string
	}
	var (
		done, away, failed []string
		orders             []told
		ids                = map[told][]string{}
		datas              = map[told]map[string]any{}
		names              = map[string]string{}
		refused            string
	)
	for _, t := range list {
		if k := kindOf(t); !Allowed(k) && !safely(t, r.Action) {
			refused = fmt.Sprintf("%s: controlling this kind (%s) %s", t.Name, k, notAllowed)
			continue
		}
		if !t.Reachable() {
			away = append(away, t.Name)
			continue
		}
		domain, service, data, err := order(t, r)
		if err != nil {
			failed = append(failed, t.Name+": "+err.Error())
			continue
		}
		o := told{domain, service, fmt.Sprint(data)}
		if _, ok := ids[o]; !ok {
			orders = append(orders, o)
		}
		ids[o], datas[o], names[t.ID] = append(ids[o], t.ID), data, t.Name
	}
	for _, o := range orders {
		data := map[string]any{"entity_id": ids[o]}
		for k, v := range datas[o] {
			data[k] = v
		}
		err := call(o.domain, o.service, data)
		slog.Info("house: told", "service", o.domain+"."+o.service, "count", len(ids[o]), "err", err)
		for _, id := range ids[o] {
			if err != nil {
				failed = append(failed, names[id]+": Home Assistant could not do it")
			} else {
				done = append(done, names[id])
			}
		}
	}
	var out []string
	if len(done) > 0 {
		out = append(out, "done: "+few(done))
	}
	if len(away) > 0 {
		out = append(out, "not reachable, so nothing was done: "+few(away))
	}
	if len(failed) > 0 {
		out = append(out, "failed: "+few(failed))
	}
	if refused != "" {
		out = append(out, refused)
	}
	return strings.Join(out, ". "), nil
}

func few(list []string) string {
	if len(list) > 8 {
		return strings.Join(list[:6], ", ") + fmt.Sprintf(" and %d more", len(list)-6)
	}
	return strings.Join(list, ", ")
}
