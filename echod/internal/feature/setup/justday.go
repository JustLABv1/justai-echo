package setup

import (
	"fmt"
	"html"
	"net/http"

	"github.com/HuskerMinion/techo5/echod/internal/config"
)

func init() { saves["justday"] = saveJustDay }

// justDaySection is when JustAI's look at the day is said, and what is in it (feature/assistant).
func justDaySection(w http.ResponseWriter, token string) {
	if !config.Get().Realtime.JustAI() {
		return
	}
	b := config.Get().Briefing
	summary := jt("day_asked")
	if b.AfterAlarm {
		summary = jt("day_alarm")
	}
	sectionOpen(w, "justday", jt("day"), summary)
	fmt.Fprintf(w, `<p class="note">%s</p><form method="post" action="/setup/save">`, html.EscapeString(jt("day_intro")))
	hidden(w, token, "justday")
	box := func(name, label string, on bool) {
		fmt.Fprintf(w, `<p style="margin:.3rem 0"><label><input type="checkbox" name="%s" value="1"%s> %s</label></p>`,
			name, checked(on), html.EscapeString(label))
	}
	box("alarm", jt("day_after"), b.AfterAlarm)
	box("news", jt("day_news"), !b.NoNews)
	fmt.Fprintf(w, `<p><button type="submit">%s</button></p></form>`, tr("web_save"))
	sectionClose(w)
}

func saveJustDay(r *http.Request) string {
	err := config.Set().Briefing().AfterAlarm(r.PostFormValue("alarm") != "")
	if err == nil {
		err = config.Set().Briefing().News(r.PostFormValue("news") != "")
	}
	if err != nil {
		return fmt.Sprintf(jt("not_saved"), err)
	}
	return ""
}
