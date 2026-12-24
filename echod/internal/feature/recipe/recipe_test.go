package recipe

import (
	"testing"
	"time"
)

func TestPages(t *testing.T) {
	t.Cleanup(func() { Close(); now = time.Now })
	if _, ok := Turn(1); ok || Close() {
		t.Error("a recipe where there is none")
	}
	if Show(Recipe{Title: "Nichts"}) == nil {
		t.Error("a recipe of nothing is shown")
	}
	r := Recipe{Title: "Pfannkuchen", Ingredients: []string{"Mehl"}, Steps: []Step{{Text: "Rühren"}, {Text: "Backen", Wait: 2 * time.Minute}}}
	if err := Show(r); err != nil {
		t.Fatal(err)
	}
	if got, _ := Open(); got.At != 0 {
		t.Errorf("opens at %d", got.At)
	}
	Turn(1)
	got, _ := Turn(1)
	if s, ok := got.Now(); !ok || s.Text != "Backen" {
		t.Errorf("%+v", s)
	}
	if got, _ = Turn(1); got.At != 2 {
		t.Errorf("past the last step: %d", got.At)
	}
	if got, _ = Go(-4); got.At != 0 {
		t.Errorf("before the first page: %d", got.At)
	}
	now = func() time.Time { return time.Now().Add(4 * time.Hour) }
	if _, ok := Open(); ok {
		t.Error("still up hours later")
	}
}
