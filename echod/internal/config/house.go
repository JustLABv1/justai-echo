package config

// House is what may be done in the house by voice (feature/house).
type House struct {
	// Deny is the kinds that are allowed unless turned off here, and Allow those that are not until turned
	// on, each by the name feature/house gives them.
	Deny  []string `json:"deny,omitempty"`
	Allow []string `json:"allow,omitempty"`
	// Never is the entities that voice leaves alone and does not name.
	Never []string `json:"never,omitempty"`
	// Room is the room the device stands in, by the name Home Assistant has for it; empty is the area the
	// device itself is in there.
	Room string `json:"room,omitempty"`
}

type HouseWriter struct{ st *Store }

// House is what is saved of controlling the house by voice.
func (w Writer) House() HouseWriter { return HouseWriter(w) }

func (w HouseWriter) Permissions(deny, allow, never []string) error {
	return w.st.Update(func(c *Config) { c.House.Deny, c.House.Allow, c.House.Never = deny, allow, never })
}

func (w HouseWriter) Room(v string) error {
	return w.st.Update(func(c *Config) { c.House.Room = v })
}
