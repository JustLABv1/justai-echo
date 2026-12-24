package page

import (
	"testing"
	"time"
)

func TestAPageGoesByItself(t *testing.T) {
	at := time.Now()
	now = func() time.Time { return at }
	defer func() { now = time.Now }()
	Show(Page{Kind: Agenda})
	Turn(-1)
	Turn(2)
	if p, ok := Open(); !ok || p.At != 2 {
		t.Fatal(p, ok)
	}
	at = at.Add(3 * time.Minute)
	if _, ok := Open(); ok {
		t.Fatal("still up")
	}
}
