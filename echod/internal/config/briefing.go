package config

// Briefing is JustAI's look at the day: the weather, the calendar, reminders and the news.
type Briefing struct {
	// AfterAlarm says it once an alarm has been stopped in the morning. Off unless somebody turns it on.
	AfterAlarm bool `json:"after_alarm,omitempty"`
	// NoNews leaves the news out.
	NoNews bool `json:"no_news,omitempty"`
}

type BriefingWriter struct{ st *Store }

// Briefing is what is saved of the look at the day.
func (w Writer) Briefing() BriefingWriter { return BriefingWriter(w) }

func (w BriefingWriter) AfterAlarm(v bool) error {
	return w.st.Update(func(c *Config) { c.Briefing.AfterAlarm = v })
}

func (w BriefingWriter) News(v bool) error {
	return w.st.Update(func(c *Config) { c.Briefing.NoNews = !v })
}
