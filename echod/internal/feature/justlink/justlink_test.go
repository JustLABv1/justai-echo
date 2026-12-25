package justlink

import (
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/remind"
	"github.com/HuskerMinion/techo5/echod/internal/lib/justai"
)

type shown struct {
	id    string
	quiet bool
}

func rig(at time.Time) (*Link, *time.Time, *[]shown, *string) {
	l, now, calls, up := newLink(), at, []shown{}, ""
	l.now = func() time.Time { return now }
	l.show = func(r remind.Reminder, quiet bool) { calls = append(calls, shown{r.ID, quiet}); up = r.ID }
	l.down = func(id string) {
		if up == id {
			up = ""
		}
	}
	l.quiet = func() bool { return false }
	l.screen = func() bool { return up != "" }
	return l, &now, &calls, &up
}

var noon = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

func TestAReminderIsSaidOnTimeAndAgain(t *testing.T) {
	l, now, calls, up := rig(noon)
	l.take([]justai.Reminder{{ID: "a", Message: "Müll", DueAt: noon.Add(30 * time.Second)}, {ID: "old", Message: "x", DueAt: noon.Add(-2 * time.Hour)}})
	if d := l.tick(); d != 30*time.Second || len(*calls) != 0 {
		t.Fatalf("waits %v, said %v", d, *calls)
	}
	*now = noon.Add(30 * time.Second)
	l.tick()
	if len(*calls) != 1 || len(l.Due()) != 1 {
		t.Fatalf("said %v, due %v", *calls, l.Due())
	}
	l.tick()
	if len(*calls) != 1 {
		t.Fatal("said twice at once")
	}
	// The same list again changes nothing.
	l.take([]justai.Reminder{{ID: "a", Message: "Müll", DueAt: noon.Add(30 * time.Second)}})
	l.quiet = func() bool { return true }
	*now = now.Add(3 * time.Minute)
	l.tick()
	if len(*calls) != 2 || !(*calls)[1].quiet {
		t.Fatalf("again: %v", *calls)
	}
	l.Done("a")
	if *up != "" || len(l.Due()) != 0 {
		t.Fatal("still there once done")
	}
	// The server does not know yet: it does not come back.
	l.take([]justai.Reminder{{ID: "a", Message: "Müll", DueAt: noon.Add(30 * time.Second)}})
	l.tick()
	if len(*calls) != 2 {
		t.Fatal("came back")
	}
}

func TestDoneElsewhereAndTheNextOne(t *testing.T) {
	l, now, calls, up := rig(noon)
	both := []justai.Reminder{{ID: "a", Message: "eins", DueAt: noon}, {ID: "b", Message: "zwei", DueAt: noon.Add(time.Second)}}
	l.take(both)
	l.tick()
	*now = noon.Add(9 * time.Second)
	l.tick()
	if *up != "b" || len(*calls) != 2 {
		t.Fatalf("up %q after %v", *up, *calls)
	}
	l.take(both[:1])
	if *up != "a" || !(*calls)[2].quiet {
		t.Fatalf("up %q after %v", *up, *calls)
	}
	if !l.Later("a", Snooze) || *up != "" || len(l.Due()) != 0 {
		t.Fatal("not put off")
	}
	*now = now.Add(Snooze)
	l.tick()
	if *up != "a" || (*calls)[3].quiet {
		t.Fatalf("not said after being put off: %v", *calls)
	}
}
