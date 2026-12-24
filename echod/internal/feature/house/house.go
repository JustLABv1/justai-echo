// Package house is the lights, blinds, heating and the rest of the house by voice, for a device paired with
// JustAI: what Home Assistant has, by the names and rooms somebody would say, and what may be done with it.
//
// It goes by the device's own sign-in to Home Assistant (lib/hass). What voice may do is decided here and not
// by the model: a kind that is not allowed (config.House) is refused whatever it was asked with.
package house

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/component"
	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/layout"
	"github.com/HuskerMinion/techo5/echod/internal/lib/hass"
	"github.com/HuskerMinion/techo5/echod/internal/lib/safe"
)

const (
	// keptFor is how long the house is kept before it is read again in the background.
	keptFor = 5 * time.Minute

	// placesFor is how long what is a setting and what is hidden is kept, which changes far less often.
	placesFor = 30 * time.Minute
)

// Thing is one entity that can be asked about or told to do something.
type Thing struct {
	ID    string         `json:"id"`
	Name  string         `json:"name"`
	Room  string         `json:"room"`
	State string         `json:"state"`
	Attrs map[string]any `json:"a"`
	// Device is the name of the device it belongs to, and Mine whether that is this one.
	Device string `json:"device"`
	Mine   bool   `json:"mine"`
}

// Domain is the kind Home Assistant files it under.
func (t Thing) Domain() string {
	d, _, _ := strings.Cut(t.ID, ".")
	return d
}

// Reachable is whether Home Assistant hears from it.
func (t Thing) Reachable() bool { return t.State != "unavailable" }

func (t Thing) class() string { s, _ := t.Attrs["device_class"].(string); return s }

func (t Thing) number(k string) (float64, bool) { v, ok := t.Attrs[k].(float64); return v, ok }

func (t Thing) list(k string) []string {
	var out []string
	all, _ := t.Attrs[k].([]any)
	for _, v := range all {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// The domains that can be told something, and the kinds of sensor somebody asks after.
const (
	controlled = "'light','switch','input_boolean','cover','climate','water_heater','fan','humidifier','media_player','vacuum','lawn_mower','scene','script','button','input_button','lock','valve','alarm_control_panel','siren'"
	sensed     = "'temperature','humidity','door','window','opening','garage_door','lock','motion','occupancy','presence','smoke','gas','moisture','carbon_dioxide','carbon_monoxide','battery','power','illuminance'"
	attributes = "'device_class','brightness','supported_color_modes','temperature','current_temperature','target_temp_step','min_temp','max_temp','hvac_modes','hvac_action','preset_modes','current_position','percentage','fan_speed','fan_speed_list','unit_of_measurement','humidity','volume_level','source_list','code_arm_required','code_format','entity_id'"
)

// houseTemplate lists everything, with the attributes that matter. %s is this device's address.
const houseTemplate = `{%- set me = namespace(d='') -%}
{%- for s in states.media_player if ('mac', '%s') in (device_attr(s.entity_id, 'connections') or []) -%}{%- set me.d = device_id(s.entity_id) -%}{%- endfor -%}
{%- set ns = namespace(l=[]) -%}
{%- for s in states if (s.domain in [` + controlled + `] or (s.domain in ['sensor','binary_sensor'] and s.attributes.device_class in [` + sensed + `])) and not is_hidden_entity(s.entity_id) -%}
{%- set at = namespace(a={}) -%}
{%- for k in [` + attributes + `] if s.attributes[k] is defined and s.attributes[k] is not none -%}{%- set at.a = dict(at.a, **{k: s.attributes[k]}) -%}{%- endfor -%}
{%- set d = device_id(s.entity_id) -%}
{%- set ns.l = ns.l + [dict(id=s.entity_id, name=s.name, room=area_name(s.entity_id) or '', state=s.state, a=at.a, device=(device_attr(d,'name_by_user') or device_attr(d,'name') or '') if d else '', mine=(d is not none and d == me.d))] -%}
{%- endfor -%}
{{ dict(room=(area_name(me.d) or '') if me.d else '', rooms=areas()|map('area_name')|list, things=ns.l)|to_json }}`

// home is the house as last read.
type home struct {
	Room   string   `json:"room"`
	Rooms  []string `json:"rooms"`
	Things []Thing  `json:"things"`
	at     time.Time
}

var (
	mu       sync.Mutex
	kept     home
	reading  bool
	settings map[string]bool // entities that are a setting or a diagnosis, or hidden
	placedAt time.Time
)

// keeper keeps the house at hand, so that the first thing said finds it there.
type keeper struct{}

func init() { component.Register(component.Device, keeper{}, component.Order(86)) }

func (keeper) Name() string { return "house" }

func (keeper) Run(ctx context.Context) error {
	for {
		wait := keptFor
		if !On() {
			wait = 15 * time.Second
		} else if _, err := read(); err != nil {
			slog.Warn("house: reading Home Assistant failed", "err", err)
			wait = time.Minute
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
	}
}

// On is whether the house can be controlled: the device is paired with JustAI and signed in to Home Assistant.
func On() bool { return config.Get().Realtime.JustAI() && signedIn() }

// ask is Home Assistant, for the tests to stand in for.
var (
	signedIn = func() bool { return hass.Get().Ready() }
	render   = func(t string) (string, error) { return hass.Get().Render(t) }
	call     = func(domain, service string, data map[string]any) error { return hass.Get().Call(domain, service, data) }
	places   = func() (map[string]bool, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		l, err := hass.Get().OpenLive(ctx)
		if err != nil {
			return nil, err
		}
		defer l.Close()
		list, err := l.DisplayListing(ctx)
		if err != nil {
			return nil, err
		}
		out := map[string]bool{}
		for _, r := range list {
			if r.Hidden || r.Category != nil {
				out[r.ID] = true
			}
		}
		return out, nil
	}
	address = func() string { m, _ := layout.FactoryMAC(); return strings.ToLower(m) }
)

var macForm = regexp.MustCompile(`^[0-9a-f:]{17}$`)

func read() (home, error) {
	mu.Lock()
	old, known := time.Since(placedAt) > placesFor, settings
	mu.Unlock()
	if old {
		// Without it the list is only longer than it need be.
		if s, err := places(); err == nil {
			known = s
			mu.Lock()
			settings, placedAt = s, time.Now()
			mu.Unlock()
		} else {
			slog.Warn("house: which entities are settings is not known", "err", err)
		}
	}
	mac := address()
	if !macForm.MatchString(mac) {
		mac = ""
	}
	out, err := render(strings.Replace(houseTemplate, "%s", mac, 1))
	if err != nil {
		return home{}, err
	}
	var h home
	if err := json.Unmarshal([]byte(out), &h); err != nil {
		return home{}, fmt.Errorf("the house could not be understood: %w", err)
	}
	h.Things = slices.DeleteFunc(h.Things, func(t Thing) bool { return known[t.ID] || t.Mine })
	for i := range h.Things {
		h.Things[i].Name = strings.Join(strings.Fields(h.Things[i].Name), " ")
		if h.Things[i].Room == "" {
			h.Things[i].Room = roomIn(h.Things[i].Name, h.Rooms)
		}
	}
	h.at = time.Now()
	mu.Lock()
	kept = h
	mu.Unlock()
	return h, nil
}

// roomIn is the room a name begins with, for what has none in Home Assistant: a lamp group called "Bad Unten".
func roomIn(name string, rooms []string) string {
	best := ""
	for _, r := range rooms {
		if len(r) > len(best) && (plain(name) == plain(r) || strings.HasPrefix(plain(name), plain(r)+" ")) {
			best = r
		}
	}
	return best
}

// now is the house as it is at this moment, and lately as it was within the last minutes.
func now() (home, error) {
	if !On() {
		return home{}, errors.New("Home Assistant is not connected to this device")
	}
	return read()
}

func lately() home {
	mu.Lock()
	defer mu.Unlock()
	if time.Since(kept.at) > keptFor+time.Minute && !reading && On() {
		reading = true
		safe.Go("house read", func() {
			_, err := read()
			mu.Lock()
			reading = false
			mu.Unlock()
			if err != nil {
				slog.Warn("house: reading Home Assistant failed", "err", err)
			}
		})
	}
	return kept
}

// Room is the room this device stands in, empty when nobody has said.
func Room() string {
	if r := config.Get().House.Room; r != "" {
		return r
	}
	return lately().Room
}

// Rooms is the house's rooms.
func Rooms() []string { return lately().Rooms }

// SetRoom keeps the room the device stands in.
func SetRoom(name string) (string, error) {
	h, err := now()
	if err != nil {
		return "", err
	}
	r, ok := findRoom(name, h.Rooms)
	if !ok {
		return "", fmt.Errorf("there is no room %q; the rooms are: %s", name, strings.Join(h.Rooms, ", "))
	}
	return r, config.Set().House().Room(r)
}

// plain is a name as it is compared: small letters, no punctuation, umlauts spelled one way.
func plain(s string) string {
	s = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss").Replace(strings.ToLower(s))
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return !('a' <= r && r <= 'z' || '0' <= r && r <= '9' || r > 127) }), " ")
}

func findRoom(name string, rooms []string) (string, bool) {
	want := plain(name)
	if want == "" {
		return "", false
	}
	var part []string
	for _, r := range rooms {
		switch p := plain(r); {
		case p == want:
			return r, true
		case strings.Contains(p, want) || strings.Contains(want, p):
			part = append(part, r)
		}
	}
	if len(part) == 1 {
		return part[0], true
	}
	return "", false
}

// Things is what voice could control, for the setup page to choose from.
func Things() []Thing {
	var out []Thing
	for _, t := range lately().Things {
		if kindOf(t) != "" {
			out = append(out, t)
		}
	}
	slices.SortStableFunc(out, func(a, b Thing) int { return strings.Compare(plain(a.Name), plain(b.Name)) })
	return out
}
