package house

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
)

type attrs = map[string]any

func colors(m ...any) attrs { return attrs{"supported_color_modes": m} }

// village is a house with what real ones have: groups named after rooms, names that several things bear, pieces of
// light strips, and the many switches of an appliance.
func village() home {
	return home{Room: "Diele", Rooms: []string{"Küche", "Wohnzimmer", "Diele", "Büro", "Terrasse"}, Things: []Thing{
		{ID: "light.kuche", Name: "Küche", Room: "Küche", State: "off", Attrs: colors("color_temp", "xy")},
		{ID: "light.fensterbank", Name: "LED Küche Fensterbank", Room: "Küche", State: "on", Attrs: attrs{"supported_color_modes": []any{"rgb"}, "brightness": 128.0}},
		{ID: "light.schrank", Name: "Schrank", Room: "Küche", State: "off", Attrs: colors("onoff")},
		{ID: "light.kugel", Name: "Kugellampe", Room: "Wohnzimmer", State: "off", Attrs: colors("rgb")},
		{ID: "light.strip_1", Name: "LED TV Segment 1", Room: "Wohnzimmer", State: "off", Attrs: colors("rgb")},
		{ID: "light.weg", Name: "Wandlampe", Room: "Wohnzimmer", State: "unavailable"},
		{ID: "light.diele", Name: "Diele", State: "on", Attrs: attrs{"brightness": 255.0}},
		{ID: "media_player.kuche", Name: "Küche", Room: "Küche", State: "playing", Attrs: attrs{"volume_level": 0.4}},
		{ID: "media_player.tv", Name: "Fernseher", Room: "Wohnzimmer", State: "on", Attrs: attrs{"source_list": []any{"HDMI 1", "Netflix"}}},
		{ID: "cover.links", Name: "Rollladen links", Room: "Wohnzimmer", State: "open", Attrs: attrs{"device_class": "shutter", "current_position": 100.0}},
		{ID: "cover.rechts", Name: "Rollladen rechts", Room: "Wohnzimmer", State: "closed", Attrs: attrs{"device_class": "shutter"}},
		{ID: "cover.garage", Name: "Garage", State: "closed", Attrs: attrs{"device_class": "garage"}},
		{ID: "climate.buro", Name: "Büro", Room: "Büro", State: "heat", Attrs: attrs{"temperature": 20.5, "current_temperature": 19.0, "min_temp": 5.0, "max_temp": 25.0, "hvac_modes": []any{"off", "heat", "auto"}}},
		{ID: "lock.haustur", Name: "Haustür", State: "locked"},
		{ID: "switch.baum", Name: "Weihnachtsbaum", Device: "Weihnachtsbaum", Room: "Wohnzimmer", State: "on"},
		{ID: "switch.geschirr_lock", Name: "Geschirrspüler Child Lock", Device: "Geschirrspüler", Room: "Küche", State: "off"},
		{ID: "switch.router", Name: "Router", State: "on"},
		{ID: "scene.kino", Name: "Kino", Room: "Wohnzimmer", State: "2026-12-01T00:00:00"},
		{ID: "script.alles", Name: "Alles aus", State: "off"},
		{ID: "vacuum.dusty", Name: "Dusty", State: "docked", Attrs: attrs{"fan_speed_list": []any{"leise", "stark"}}},
		{ID: "alarm_control_panel.haus", Name: "Alarmanlage", State: "armed_away", Attrs: attrs{"code_format": "number", "code_arm_required": false}},
		{ID: "binary_sensor.fenster", Name: "Fenster Büro", Room: "Büro", State: "on", Attrs: attrs{"device_class": "window"}},
		{ID: "binary_sensor.tur", Name: "Terrassentür", Room: "Terrasse", State: "off", Attrs: attrs{"device_class": "door"}},
		{ID: "sensor.temp", Name: "Thermometer", Room: "Küche", State: "21.4499", Attrs: attrs{"device_class": "temperature", "unit_of_measurement": "°C"}},
		{ID: "sensor.akku", Name: "Fernbedienung Akku", State: "12", Attrs: attrs{"device_class": "battery", "unit_of_measurement": "%"}},
		{ID: "sensor.akku2", Name: "Melder Akku", State: "90", Attrs: attrs{"device_class": "battery", "unit_of_measurement": "%"}},
		{ID: "switch.kind", Name: "Kindersicherung", State: "on"},
		{ID: "switch.selbst", Name: "Dieses Display", State: "on", Mine: true},
	}}
}

// live stands in for Home Assistant and returns what it is told.
func live(t *testing.T) *[]string {
	t.Helper()
	t.Cleanup(config.UseWithRestore(filepath.Join(t.TempDir(), "state.json")))
	_ = config.Set().Realtime().Set(config.JustAI, "wss://justai.example.com/api/v1/devices/realtime", "", "", 0)
	_ = config.Set().Realtime().SetKey("jdv_x")
	s, r, c, p, a := signedIn, render, call, places, address
	t.Cleanup(func() {
		signedIn, render, call, places, address = s, r, c, p, a
		mu.Lock()
		kept, settings, placedAt = home{}, nil, time.Time{}
		mu.Unlock()
	})
	var told []string
	signedIn = func() bool { return true }
	address = func() string { return "48:78:5e:00:00:01" }
	places = func() (map[string]bool, error) { return map[string]bool{"switch.kind": true}, nil }
	render = func(q string) (string, error) {
		if !strings.Contains(q, "'48:78:5e:00:00:01'") {
			return "", errors.New("the template does not ask for this device")
		}
		b, _ := json.Marshal(village())
		return string(b), nil
	}
	call = func(domain, service string, data map[string]any) error {
		ids := data["entity_id"].([]string)
		delete(data, "entity_id")
		line := domain + "." + service + " " + strings.Join(ids, ",")
		if len(data) > 0 {
			line += " " + fmt.Sprint(data)
		}
		told = append(told, line)
		return nil
	}
	return &told
}

func TestControl(t *testing.T) {
	told := live(t)
	for _, c := range []struct {
		name string
		r    Request
		want []string
		says string
	}{
		{"a room's light is its group", Request{Action: "turn_on", Kind: "light", Room: "küche"}, []string{"light.turn_on light.kuche"}, "done: Küche"},
		{"off is every lamp that is on", Request{Action: "turn_off", Kind: "light", Room: "Küche"}, []string{"light.turn_off light.fensterbank"}, "done"},
		{"no room is this device's", Request{Action: "turn_off", Kind: "light"}, []string{"light.turn_off light.diele"}, "done"},
		{"the whole house", Request{Action: "turn_off", Kind: "light", Room: "all"}, []string{"light.turn_off light.fensterbank,light.diele"}, "done"},
		{"without a group all lamps, no segments", Request{Action: "turn_on", Kind: "light", Room: "Wohnzimmer"}, []string{"light.turn_on light.kugel"}, "not reachable, so nothing was done: Wandlampe"},
		{"darker means what is on", Request{Action: "down", Kind: "light", Room: "Küche"}, []string{"light.turn_on light.fensterbank map[brightness_pct:25]"}, "done"},
		{"percent", Request{Action: "set", Names: []string{"Fensterbank"}, Value: 40, HasValue: true}, []string{"light.turn_on light.fensterbank map[brightness_pct:40]"}, "done"},
		{"only on or off", Request{Action: "set", Names: []string{"Schrank"}, Value: 40, HasValue: true}, nil, "only be on or off"},
		{"warm white", Request{Action: "color", Names: []string{"Küche"}, Text: "warm white"}, []string{"light.turn_on light.kuche map[color_temp_kelvin:2700]"}, "done"},
		{"a color", Request{Action: "color", Names: []string{"Kugellampe"}, Text: "Royal Blue"}, []string{"light.turn_on light.kugel map[color_name:royalblue]"}, "done"},
		{"no color", Request{Action: "color", Names: []string{"Schrank"}, Text: "red"}, nil, "no colors"},
		{"a name many bear is the light", Request{Action: "turn_off", Names: []string{"Küche"}}, []string{"light.turn_off light.kuche"}, "done"},
		{"unless the kind is said", Request{Action: "turn_off", Names: []string{"Küche"}, Kind: "media"}, []string{"media_player.turn_off media_player.kuche"}, "done"},
		{"or only one can", Request{Action: "pause", Names: []string{"Küche"}}, []string{"media_player.media_pause media_player.kuche"}, "done"},
		{"louder", Request{Action: "up", Names: []string{"Küche"}, Kind: "media"}, []string{"media_player.volume_set media_player.kuche map[volume_level:0.5]"}, "done"},
		{"blinds", Request{Action: "close", Room: "Wohnzimmer"}, []string{"cover.close_cover cover.links,cover.rechts"}, "done"},
		{"half open", Request{Action: "set", Names: []string{"Rollladen links", "Rollladen rechts"}, Value: 50, HasValue: true}, []string{"cover.set_cover_position cover.links map[position:50]"}, "Rollladen rechts: it can only open and close"},
		{"warmer", Request{Action: "up", Kind: "climate", Room: "Büro"}, []string{"climate.set_temperature climate.buro map[temperature:21.5]"}, "done"},
		{"too warm", Request{Action: "set", Names: []string{"Büro"}, Value: 40, HasValue: true}, nil, "5 to 25 degrees"},
		{"a mode", Request{Action: "mode", Names: []string{"Büro"}, Text: "auto"}, []string{"climate.set_hvac_mode climate.buro map[hvac_mode:auto]"}, "done"},
		{"a source", Request{Action: "mode", Names: []string{"Fernseher"}, Text: "netflix"}, []string{"media_player.select_source media_player.tv map[source:Netflix]"}, "done"},
		{"a scene", Request{Action: "turn_on", Names: []string{"Kino"}}, []string{"scene.turn_on scene.kino"}, "done"},
		{"the vacuum goes home", Request{Action: "dock", Names: []string{"Dusty"}}, []string{"vacuum.return_to_base vacuum.dusty"}, "done"},
		{"two at once", Request{Action: "turn_off", Names: []string{"Weihnachtsbaum", "Fernseher"}}, []string{"switch.turn_off switch.baum", "media_player.turn_off media_player.tv"}, "done: Weihnachtsbaum, Fernseher"},
		// Doors.
		{"unlocking is not allowed", Request{Action: "unlock", Names: []string{"Haustür"}}, nil, "not allowed by voice"},
		{"nor opening the garage", Request{Action: "open", Names: []string{"Garage"}}, nil, "not allowed by voice"},
		{"nor a script", Request{Action: "turn_on", Names: []string{"Alles aus"}}, nil, "not allowed by voice"},
		{"locking always is", Request{Action: "lock", Names: []string{"Haustür"}}, []string{"lock.lock lock.haustur"}, "done"},
		{"closing too", Request{Action: "close", Names: []string{"Garage"}}, []string{"cover.close_cover cover.garage"}, "done"},
		{"the alarm wants its code", Request{Action: "disarm", Names: []string{"Alarmanlage"}}, nil, "not allowed"},
	} {
		*told = nil
		says, err := Do(c.r)
		if err != nil {
			says = err.Error()
		}
		if !slices.Equal(*told, c.want) || !strings.Contains(says, c.says) {
			t.Errorf("%s:\n told %q\n want %q\n says %q", c.name, *told, c.want, says)
		}
	}
}

func TestControlRefuses(t *testing.T) {
	told := live(t)
	for name, r := range map[string]Request{
		"all switches":        {Action: "turn_off", Kind: "switch", Room: "all"},
		"every lock":          {Action: "lock", Kind: "security", Room: "all"},
		"nothing named":       {Action: "turn_off"},
		"a name unknown":      {Action: "turn_on", Names: []string{"Sauna"}},
		"a room unknown":      {Action: "turn_on", Kind: "light", Room: "Keller"},
		"several to choose":   {Action: "open", Names: []string{"Rollladen"}},
		"this device itself":  {Action: "turn_off", Names: []string{"Dieses Display"}},
		"an entity's setting": {Action: "turn_off", Names: []string{"Kindersicherung"}},
		"an action unknown":   {Action: "explode", Names: []string{"Küche"}},
	} {
		if says, err := Do(r); err == nil {
			t.Errorf("%s: %s", name, says)
		}
	}
	if len(*told) != 0 {
		t.Errorf("told %q", *told)
	}
}

func TestWhatIsAllowed(t *testing.T) {
	told := live(t)
	if err := SetAllowed([]string{"light", "security"}, []string{"switch.router", "light.kuche"}); err != nil {
		t.Fatal(err)
	}
	if says, err := Do(Request{Action: "unlock", Names: []string{"Haustür"}}); err != nil || !slices.Equal(*told, []string{"lock.unlock lock.haustur"}) {
		t.Errorf("%q %v %q", says, err, *told)
	}
	*told = nil
	if says, _ := Do(Request{Action: "disarm", Names: []string{"Alarmanlage"}}); len(*told) != 0 || !strings.Contains(says, "code") {
		t.Errorf("%q %q", says, *told)
	}
	if says, _ := Do(Request{Action: "turn_off", Names: []string{"Weihnachtsbaum"}}); len(*told) != 0 || !strings.Contains(says, "not allowed") {
		t.Errorf("%q %q", says, *told)
	}
	if _, err := Do(Request{Action: "turn_off", Names: []string{"Router"}}); err == nil {
		t.Error("the router can be turned off though it is to be left alone")
	}
	if s, _ := Tell("", "", "Router"); !strings.Contains(s, "nothing") {
		t.Error("the router is told of:", s)
	}
	if s := Prompt(); strings.Contains(s, "Router") || !strings.Contains(s, "Not allowed by voice: switch") {
		t.Error(s)
	}
}

func TestTell(t *testing.T) {
	live(t)
	for _, c := range []struct{ about, room, name, want string }{
		{"light", "", "", "LED Küche Fensterbank: on at 50%; Diele: on at 100%; 3 others are off or have nothing to tell; 1 cannot be reached"},
		{"openings", "", "", "Fenster Büro: open; 2 others are closed"},
		{"temperature", "", "", "Büro: heat, set to 20.5 degrees, 19 degrees now; Thermometer (Küche): 21.4 °C"},
		{"battery", "", "", "Fernbedienung Akku: 12 %; 1 others are full enough"},
		{"security", "", "", "Haustür: locked; Alarmanlage: armed away; 1 others are off or have nothing to tell"},
		{"", "", "geschirr", "Geschirrspüler Child Lock (Küche): off"},
		{"", "Terrasse", "", "1 others are off or have nothing to tell"},
		{"humidity", "Büro", "", "nothing of that is known in Büro"},
	} {
		if got, err := Tell(c.about, c.room, c.name); err != nil || got != c.want {
			t.Errorf("%q %q %q:\n got %s (%v)\nwant %s", c.about, c.room, c.name, got, err, c.want)
		}
	}
}

func TestPrompt(t *testing.T) {
	live(t)
	if _, err := read(); err != nil {
		t.Fatal(err)
	}
	s := Prompt()
	for _, want := range []string{"in the room Diele", "Küche - light: Küche, LED Küche Fensterbank, Schrank. media: Küche.", "switch: Weihnachtsbaum", "\nNo room - ", "Not allowed by voice: script, security"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in %s", want, s)
		}
	}
	for _, wrong := range []string{"Segment", "Child Lock", "Alles aus", "Wandlampe", "Dieses Display", "Kindersicherung"} {
		if strings.Contains(s, wrong) {
			t.Errorf("%q is told", wrong)
		}
	}
	if r, err := SetRoom("wohnzimmer"); err != nil || r != "Wohnzimmer" || Room() != "Wohnzimmer" {
		t.Error(r, err)
	}
	if _, err := SetRoom("Mond"); err == nil {
		t.Error("the device is on the moon")
	}
	many := village()
	for i := range 500 {
		many.Things = append(many.Things, Thing{ID: fmt.Sprint("light.x", i), Name: fmt.Sprintf("Lampe Nummer %d", i), Room: "Büro", State: "on"})
	}
	mu.Lock()
	kept.Things = many.Things
	mu.Unlock()
	if s := Prompt(); len(s) > mostPrompt+500 || !strings.Contains(s, "left out here") {
		t.Errorf("%d characters", len(s))
	}
}
