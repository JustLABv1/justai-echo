package assistant

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/alarm"
	"github.com/HuskerMinion/techo5/echod/internal/feature/announce"
	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
	"github.com/HuskerMinion/techo5/echod/internal/feature/justlink"
	"github.com/HuskerMinion/techo5/echod/internal/feature/voice"
	"github.com/HuskerMinion/techo5/echod/internal/lib/llm"
	"github.com/HuskerMinion/techo5/echod/internal/lib/safe"
)

// The reminders set in JustAI, the look at the day, and words for the other devices of the house, for a
// device paired with JustAI.

func reminderTools() []tool {
	return []tool{{llm.Tool{Name: "reminder_done", Description: "The reminder this device has just said is dealt with (\"erledigt\", \"danke, mache ich\", \"ok\"), or is to come again later (\"später\", \"in zehn Minuten nochmal\"). " +
		"New reminders are set with another tool.",
		Parameters: object(map[string]any{
			"later": num("To be reminded again: in how many minutes; 10 if not said. Leave out when it is done."),
			"about": str("What it was about, when several are up; leave out for the one on the screen."),
		})},
		func(a map[string]any) (string, error) {
			due := justlink.Get().Due()
			if len(due) == 0 {
				return "no reminder is up on this device", nil
			}
			r := due[0]
			if about := strings.ToLower(argString(a, "about")); about != "" {
				for _, d := range due {
					if strings.Contains(strings.ToLower(d.Label), about) {
						r = d
						break
					}
				}
			}
			if m, ok := argNumber(a, "later"); ok && m > 0 {
				d := time.Duration(min(m, 24*60) * float64(time.Minute))
				justlink.Get().Later(r.ID, d)
				return fmt.Sprintf("%q comes again in %s", r.Label, words(d)), nil
			}
			justlink.Get().Done(r.ID)
			return fmt.Sprintf("%q is done", r.Label), nil
		}}}
}

// reminding tells the model of the reminders that are up, which "erledigt" is about.
func reminding() string {
	due := justlink.Get().Due()
	if len(due) == 0 {
		return ""
	}
	var s []string
	for _, r := range due {
		s = append(s, fmt.Sprintf("%q", r.Label))
	}
	return "\n\nThis device has said a reminder that nobody has dealt with yet: " + strings.Join(s, ", ") +
		". When somebody says it is done, or thanks for it, call reminder_done."
}

func briefingTools() []tool {
	return []tool{
		{llm.Tool{Name: "briefing", Description: "Everything for a look at the day: weather, appointments, reminders and lists. Use it when somebody says good morning, or asks for their day, an overview or a briefing.",
			Parameters: object(map[string]any{})},
			func(map[string]any) (string, error) { return briefing(time.Now()), nil }},
		{llm.Tool{Name: "briefing_settings", Description: "Turn on or off that this device says the look at the day by itself after the morning's alarm, and whether the news are part of it.",
			Parameters: object(map[string]any{
				"after_alarm": map[string]any{"type": "boolean"},
				"news":        map[string]any{"type": "boolean"},
			})},
			func(a map[string]any) (string, error) {
				after, okAfter := a["after_alarm"].(bool)
				news, okNews := a["news"].(bool)
				if !okAfter && !okNews {
					return "", errors.New("give after_alarm or news")
				}
				if okAfter {
					if err := config.Set().Briefing().AfterAlarm(after); err != nil {
						return "", err
					}
				}
				if okNews {
					if err := config.Set().Briefing().News(news); err != nil {
						return "", err
					}
				}
				b := config.Get().Briefing
				return fmt.Sprintf("kept: after the alarm %v, with news %v", b.AfterAlarm, !b.NoNews), nil
			}},
	}
}

func briefing(now time.Time) string {
	var s strings.Builder
	fmt.Fprintf(&s, "It is %s. ", now.Format("Monday January 2, 15:04"))
	h := home.Get()
	if w := h.Weather(); w.Condition != "" {
		fmt.Fprintf(&s, "Weather now: %s, %s. ", home.ConditionWords(w.Condition), w.Temp)
	}
	if days := h.Forecast(); len(days) > 0 {
		d := days[0]
		fmt.Fprintf(&s, "Today: %s, high %.0f, low %.0f", home.ConditionWords(d.Condition), d.High, d.Low)
		if d.Rain >= 0 {
			fmt.Fprintf(&s, ", %d%% chance of rain or snow", d.Rain)
		}
		s.WriteString(". ")
	}
	if len(h.CalendarSources()) > 0 {
		for i, name := range []string{"today", "tomorrow"} {
			evs, read := h.EventsOn(now.AddDate(0, 0, i))
			var items []string
			for _, e := range evs {
				switch {
				case e.AllDay:
					items = append(items, "all day "+e.Summary)
				case e.End.After(now):
					items = append(items, e.Start.Format("15:04")+" "+e.Summary)
				}
			}
			switch {
			case !read:
				fmt.Fprintf(&s, "Appointments %s: not read yet. ", name)
			case len(items) == 0:
				fmt.Fprintf(&s, "Appointments %s: none. ", name)
			default:
				fmt.Fprintf(&s, "Appointments %s: %s. ", name, strings.Join(items, "; "))
			}
		}
	}
	night := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
	var left []string
	for _, r := range justlink.Get().Due() {
		left = append(left, r.Label+" (due since "+r.At.Local().Format("15:04")+")")
	}
	for _, r := range justlink.Get().Coming(night) {
		left = append(left, r.At.Local().Format("15:04")+" "+r.Label)
	}
	if len(left) > 0 {
		fmt.Fprintf(&s, "Reminders: %s. ", strings.Join(left, "; "))
	}
	for _, l := range h.TodoLists() {
		if items, read := h.TodoItems(l); read && len(items) > 0 {
			fmt.Fprintf(&s, "On the list %s: %d. ", h.TodoName(l), len(items))
		}
	}
	s.WriteString("\nSay this as a friendly look at the day, in five sentences at most: what matters today and what to wear or take along. " +
		"Leave out what there is none of, and tomorrow unless it is early or needs something done today.")
	if !config.Get().Briefing.NoNews {
		s.WriteString(" If you have a web search, look up today's news first and end with the two or three most important, in one sentence each.")
	}
	return s.String()
}

var briefed struct {
	sync.Mutex
	day string
}

func init() { alarm.Stopped.Listen(func(string) { briefAfterAlarm(time.Now()) }) }

// briefAfterAlarm says the look at the day once a morning, after the first alarm that was stopped.
func briefAfterAlarm(now time.Time) {
	c := config.Get()
	if !c.Briefing.AfterAlarm || !c.Realtime.JustAI() || now.Hour() < 4 || now.Hour() >= 12 {
		return
	}
	briefed.Lock()
	defer briefed.Unlock()
	if briefed.day == now.Format(time.DateOnly) {
		return
	}
	briefed.day = now.Format(time.DateOnly)
	safe.Go("briefing", func() {
		// Read what is needed while somebody sits up, and wait out a "stop" that was spoken.
		home.Get().EventsOn(now)
		time.Sleep(3 * time.Second)
		for end := time.Now().Add(time.Minute); voice.Get().Busy(); time.Sleep(500 * time.Millisecond) {
			if time.Now().After(end) {
				slog.Info("no look at the day: somebody is talking to the device")
				return
			}
		}
		q := "Good morning! What does my day look like?"
		if strings.HasPrefix(c.Screen.Language, "de") {
			q = "Guten Morgen! Wie sieht mein Tag aus?"
		}
		voice.Get().Ask(q)
	})
}

// announceTools are the other devices of the house: words for them, and calls (call_device).
func announceTools() []tool {
	if config.Get().Home.HouseWord == "" {
		return nil
	}
	var names []string
	for _, p := range announce.Peers() {
		names = append(names, p.Name)
	}
	if len(names) == 0 {
		return nil
	}
	return []tool{{llm.Tool{Name: "announce", Description: "Say something on the other devices in the house (\"sag allen, das Essen ist fertig\"). They are: " + strings.Join(names, ", ") + ". To talk back and forth use call_device.",
		Parameters: object(map[string]any{
			"text": str("What is said there, as it is to be said."),
			"to":   strs("The devices, by name; leave out for all of them."),
		}, "text")},
		func(a map[string]any) (string, error) {
			text := argString(a, "text")
			if text == "" {
				return "", errors.New("there is nothing to say")
			}
			to, err := devicesNamed(argStrings(a, "to"), names)
			if err != nil {
				return "", err
			}
			m := announce.Message{From: config.Get().Device.Name, Text: clipRunes(text, 160)}
			// Without JustAI's voice the words go alone, and each device has them said as it can.
			if v, err := justlink.Get().Voice(text); err == nil {
				m.Voice = v
			} else {
				slog.Info("announcing without a voice", "err", err)
			}
			announce.Get().SendTo(to, m)
			if to == nil {
				return "said on all the other devices", nil
			}
			return "said on: " + strings.Join(to, ", "), nil
		}}}
}

func clipRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// devicesNamed are the devices of names that asked means, nil for all.
func devicesNamed(asked, names []string) ([]string, error) {
	var out []string
	for _, w := range asked {
		w = strings.ToLower(strings.TrimSpace(w))
		if w == "" || w == "all" || w == "alle" {
			return nil, nil
		}
		found := ""
		for _, n := range names {
			if l := strings.ToLower(n); l == w {
				found = n
				break
			} else if found == "" && (strings.Contains(l, w) || strings.Contains(w, l)) {
				found = n
			}
		}
		if found == "" {
			return nil, fmt.Errorf("no device is called %q; they are: %s", w, strings.Join(names, ", "))
		}
		out = append(out, found)
	}
	return out, nil
}
