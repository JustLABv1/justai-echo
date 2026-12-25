package house

import (
	"slices"

	"github.com/HuskerMinion/techo5/echod/internal/config"
)

// Kind is a group of things that voice is allowed to control or not, together.
type Kind struct {
	Name string
	// Careful is one that has to be allowed first: a mistake opens the house, or does something nobody
	// can tell from its name.
	Careful bool
}

// Kinds are the groups, in the order they are chosen in.
var Kinds = []Kind{
	{Name: "light"}, {Name: "switch"}, {Name: "cover"}, {Name: "climate"}, {Name: "fan"}, {Name: "media"},
	{Name: "vacuum"}, {Name: "scene"}, {Name: "script", Careful: true}, {Name: "security", Careful: true},
}

// kindOf is a thing's group, empty for what can only be read.
func kindOf(t Thing) string {
	switch t.Domain() {
	case "light", "scene":
		return t.Domain()
	case "switch", "input_boolean":
		return "switch"
	case "cover":
		switch t.class() {
		case "garage", "gate", "door", "window": // the windows of a car, too
			return "security"
		}
		return "cover"
	case "climate", "water_heater":
		return "climate"
	case "fan", "humidifier":
		return "fan"
	case "media_player":
		return "media"
	case "vacuum", "lawn_mower":
		return "vacuum"
	case "script", "button", "input_button":
		return "script"
	case "lock", "valve", "alarm_control_panel", "siren":
		return "security"
	}
	return ""
}

// Allowed is whether voice may control a group.
func Allowed(kind string) bool {
	h := config.Get().House
	for _, k := range Kinds {
		if k.Name == kind {
			if k.Careful {
				return slices.Contains(h.Allow, kind)
			}
			return !slices.Contains(h.Deny, kind)
		}
	}
	return false
}

// SetAllowed keeps which groups voice may control, and which entities it never may.
func SetAllowed(allowed, never []string) error {
	var deny, allow []string
	for _, k := range Kinds {
		switch on := slices.Contains(allowed, k.Name); {
		case k.Careful && on:
			allow = append(allow, k.Name)
		case !k.Careful && !on:
			deny = append(deny, k.Name)
		}
	}
	return config.Set().House().Permissions(deny, allow, never)
}

// safely is an action on a thing of the security group that leaves the house safer than before, and so needs
// nobody's leave: locking, closing, arming.
func safely(t Thing, action string) bool {
	switch t.Domain() {
	case "lock":
		return action == "lock"
	case "cover", "valve":
		return action == "close" || action == "stop"
	case "alarm_control_panel":
		return action == "arm_home" || action == "arm_away" || action == "arm_night"
	case "siren":
		return action == "turn_off"
	}
	return false
}
