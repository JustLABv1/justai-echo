package config

// JustUI is the screen of a device paired with JustAI (lib/justui).
type JustUI struct {
	// Off is TECHO5's own screen all the same.
	Off bool `json:"off,omitempty"`
	// Figure is who is on it: "justy", or JustAI's orb for "orb" and nothing.
	Figure string `json:"figure,omitempty"`
}

// Shown is the figure on the screen.
func (j JustUI) Shown() string {
	if j.Figure == "justy" {
		return j.Figure
	}
	return "orb"
}

type JustUIWriter struct{ st *Store }

// JustUI is what is saved of JustAI's screen.
func (w Writer) JustUI() JustUIWriter { return JustUIWriter(w) }

func (w JustUIWriter) Figure(v string) error {
	return w.st.Update(func(c *Config) { c.JustUI.Figure = v })
}

func (w JustUIWriter) Off(v bool) error {
	return w.st.Update(func(c *Config) { c.JustUI.Off = v })
}
