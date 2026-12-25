package assistant

import (
	"errors"
	"strings"

	"github.com/HuskerMinion/techo5/echod/internal/feature/house"
	"github.com/HuskerMinion/techo5/echod/internal/lib/llm"
)

// The house by voice (feature/house), for a device paired with JustAI that is signed in to Home Assistant.

func houseTools() []tool {
	if !house.On() {
		return nil
	}
	choice := func(desc string, of ...string) map[string]any {
		return map[string]any{"type": "string", "enum": of, "description": desc}
	}
	names := map[string]any{"type": "array", "items": map[string]any{"type": "string"}}
	named := func(desc string) map[string]any { names["description"] = desc; return names }
	return []tool{
		{llm.Tool{Name: "house_control", Description: "Control the house: lights, sockets, blinds, heating, fans, TVs and speakers in other rooms, vacuum, scenes, locks. " +
			"Give either names, or a kind and a room for all of that kind in it. Everything asked for in one sentence that is told the same goes in one call. " +
			"For music on this device itself use its own music tools.",
			Parameters: object(map[string]any{
				"action": choice("turn_on also starts a scene or script. set needs value. up and down are brighter and darker, warmer and colder, louder and quieter, faster and slower. "+
					"color and mode need text. For blinds open, close, stop or set.", house.Actions...),
				"names": named("The things, by the names in the list of the house. Leave out to mean all of a kind in a room."),
				"kind":  choice("The kind, when no names are given, or when a name has several.", "light", "switch", "cover", "climate", "fan", "media", "vacuum", "scene", "script", "security"),
				"room":  str("The room. Leave out for the room this device is in; \"all\" for the whole house."),
				"value": num("For set: percent of brightness, volume, speed, or of how far a blind is open; degrees for heating. For up and down: by how much, if said."),
				"text":  str("For color: an English CSS color name, or warm white, neutral white, cold white. For mode: the mode, source or program."),
			}, "action")},
			func(a map[string]any) (string, error) {
				r := house.Request{Action: argString(a, "action"), Room: argString(a, "room"), Kind: argString(a, "kind"), Text: argString(a, "text")}
				r.Value, r.HasValue = argNumber(a, "value")
				switch v := a["names"].(type) {
				case string:
					r.Names = append(r.Names, v)
				case []any:
					for _, n := range v {
						if s, _ := n.(string); strings.TrimSpace(s) != "" {
							r.Names = append(r.Names, s)
						}
					}
				}
				return house.Do(r)
			}},

		{llm.Tool{Name: "house_state", Description: "How things are in the house: which lights are on, whether a window is open, how warm it is, whether a door is locked, which battery is low; or find a thing by a part of its name.",
			Parameters: object(map[string]any{
				"about": choice("What is asked about. Leave out to go by name, or for all of a room.", "light", "switch", "cover", "climate", "fan", "media", "vacuum", "security",
					"temperature", "humidity", "openings", "presence", "alarms", "battery", "power"),
				"room": str("The room; leave out for the whole house."),
				"name": str("A part of the name of one thing."),
			})},
			func(a map[string]any) (string, error) {
				about, room, name := argString(a, "about"), argString(a, "room"), argString(a, "name")
				if about == "" && room == "" && name == "" {
					return "", errors.New("give what it is about, a room or a name")
				}
				return house.Tell(about, room, name)
			}},

		{llm.Tool{Name: "house_room", Description: "Keep which room of the house this device stands in, when the person says so. It is meant when no room is named.",
			Parameters: object(map[string]any{"room": str("The room's name.")}, "room")},
			func(a map[string]any) (string, error) {
				r, err := house.SetRoom(argString(a, "room"))
				if err != nil {
					return "", err
				}
				return "kept: this device is in " + r, nil
			}},
	}
}
