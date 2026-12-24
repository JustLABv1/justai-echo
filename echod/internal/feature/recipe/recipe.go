// Package recipe is the recipe being cooked: the assistant puts it here (feature/assistant), the screen shows
// it and turns its pages (feature/display). One at a time, and none is kept over a restart.
package recipe

import (
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/lib/hook"
)

// forgotten is how long after somebody last turned a page it is put away.
const forgotten = 3 * time.Hour

// Step is one thing to do, and how long it takes when that is worth a timer.
type Step struct {
	Text string
	Wait time.Duration
}

// Recipe is one as it is shown. At is the page: 0 the ingredients, then the steps from 1.
type Recipe struct {
	Title, Servings string
	Ingredients     []string
	Steps           []Step
	At              int
}

// Now is the step on the screen, false on the ingredients.
func (r Recipe) Now() (Step, bool) {
	if r.At < 1 || r.At > len(r.Steps) {
		return Step{}, false
	}
	return r.Steps[r.At-1], true
}

// Changed fires when a recipe is put up or away or a page is turned. Listeners must not block.
var Changed hook.Hook[struct{}]

var (
	mu   sync.Mutex
	open *Recipe
	used time.Time
	now  = time.Now
)

// Show puts up r at its ingredients, in place of another.
func Show(r Recipe) error {
	if r.Title == "" || len(r.Ingredients) == 0 || len(r.Steps) == 0 {
		return errors.New("a recipe has a title, ingredients and steps")
	}
	r.At, r.Ingredients, r.Steps = 0, slices.Clone(r.Ingredients), slices.Clone(r.Steps)
	mu.Lock()
	open, used = &r, now()
	mu.Unlock()
	Changed.Emit(struct{}{})
	return nil
}

// Open is the recipe that is up.
func Open() (Recipe, bool) {
	mu.Lock()
	defer mu.Unlock()
	if open == nil {
		return Recipe{}, false
	}
	if now().Sub(used) > forgotten {
		open = nil
		return Recipe{}, false
	}
	return *open, true
}

// Go turns to a page, the first or the last for one beyond them. It answers what is up then.
func Go(at int) (Recipe, bool) { return turn(func(int) int { return at }) }

// Turn goes by pages on or back.
func Turn(by int) (Recipe, bool) { return turn(func(at int) int { return at + by }) }

func turn(to func(at int) int) (Recipe, bool) {
	if _, ok := Open(); !ok {
		return Recipe{}, false
	}
	mu.Lock()
	if open == nil {
		mu.Unlock()
		return Recipe{}, false
	}
	open.At, used = min(max(to(open.At), 0), len(open.Steps)), now()
	r := *open
	mu.Unlock()
	Changed.Emit(struct{}{})
	return r, true
}

// Close puts it away, and reports whether one was up.
func Close() bool {
	_, was := Open()
	mu.Lock()
	open = nil
	mu.Unlock()
	if was {
		Changed.Emit(struct{}{})
	}
	return was
}
