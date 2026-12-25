package assistant

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
)

func TestEventFrom(t *testing.T) {
	e, err := eventFrom(map[string]any{"name": "Zahnarzt", "date": "2026-03-13", "time": "14:30", "minutes": 45.0})
	if err != nil || e.AllDay || e.Start.Format("2006-01-02 15:04") != "2026-03-13 14:30" || e.End.Sub(e.Start) != 45*time.Minute {
		t.Fatalf("%+v %v", e, err)
	}
	e, err = eventFrom(map[string]any{"name": "Urlaub", "date": "2026-03-13", "days": 3.0})
	if err != nil || !e.AllDay || e.End.Format(time.DateOnly) != "2026-03-16" {
		t.Fatalf("%+v %v", e, err)
	}
	for _, bad := range []map[string]any{{"name": "x", "date": "morgen"}, {"name": "x", "date": "2026-03-13", "time": "halb drei"}} {
		if _, err := eventFrom(bad); err == nil {
			t.Error("taken:", bad)
		}
	}
}

func TestLeaveOut(t *testing.T) {
	got := leaveOut([]string{"250 g Mehl", "1 Prise Salz", "Wasser"}, []string{"salz", " wasser ", ""})
	if !slices.Equal(got, []string{"250 g Mehl"}) {
		t.Fatal(got)
	}
}

func TestDevicesNamed(t *testing.T) {
	names := []string{"Küche", "Bad oben", "Bad"}
	for _, c := range []struct {
		asked, want []string
		bad         bool
	}{
		{nil, nil, false}, {[]string{"alle"}, nil, false}, {[]string{"bad"}, []string{"Bad"}, false},
		{[]string{"die Küche", "Bad oben"}, []string{"Küche", "Bad oben"}, false}, {[]string{"Keller"}, nil, true},
	} {
		got, err := devicesNamed(c.asked, names)
		if !slices.Equal(got, c.want) || (err != nil) != c.bad {
			t.Errorf("%v: %v %v", c.asked, got, err)
		}
	}
}

func TestBriefing(t *testing.T) {
	t.Cleanup(config.UseWithRestore(filepath.Join(t.TempDir(), "state.json")))
	at := time.Date(2026, 3, 13, 7, 5, 0, 0, time.Local)
	if s := briefing(at); !strings.Contains(s, "Friday March 13, 07:05") || !strings.Contains(s, "news") {
		t.Error(s)
	}
	if _, err := briefingTools()[1].Run(map[string]any{"news": false, "after_alarm": true}); err != nil {
		t.Fatal(err)
	}
	if b := config.Get().Briefing; !b.AfterAlarm || !b.NoNews {
		t.Errorf("%+v", b)
	}
	if strings.Contains(briefing(at), "today's news") {
		t.Error("news all the same")
	}
}

func TestNoReminderIsUp(t *testing.T) {
	if reminding() != "" {
		t.Error("told of a reminder that is not there")
	}
	if s, err := reminderTools()[0].Run(nil); err != nil || !strings.HasPrefix(s, "no reminder") {
		t.Error(s, err)
	}
}
