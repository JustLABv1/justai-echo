// Package picture is the picture that goes with the answer being given. The assistant asks for it, the screen
// shows it, and it is gone with the next question.
package picture

import (
	"context"
	"errors"
	"image"
	"log/slog"
	"sync"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
	"github.com/HuskerMinion/techo5/echod/internal/lib/hook"
	"github.com/HuskerMinion/techo5/echod/internal/lib/safe"
	"github.com/HuskerMinion/techo5/echod/internal/lib/wiki"
)

// Picture is one that is there to be shown.
type Picture struct {
	Name  string
	Image *image.RGBA
	URL   string
}

// lasts is how long one is kept if nobody asks anything else.
const lasts = 2 * time.Minute

// width is how wide a picture is fetched, in pixels: a size Wikipedia has ready.
const width = 960

// Changed fires when a picture is there or gone. Listeners must not block.
var Changed hook.Hook[struct{}]

var (
	mu    sync.Mutex
	up    *Picture
	at    time.Time
	asked int

	// find is where pictures come from; the tests have their own.
	find = func(ctx context.Context, lang, name string) (*Picture, error) {
		p, err := wiki.Find(ctx, lang, name, width)
		if errors.Is(err, wiki.ErrNone) && lang != "en" {
			p, err = wiki.Find(ctx, "en", name, width)
		}
		if err != nil {
			return nil, err
		}
		m, err := home.FetchPicture(ctx, p.URL, width, width)
		if err != nil {
			return nil, err
		}
		return &Picture{Name: p.Title, Image: m, URL: p.URL}, nil
	}
)

// Ask gets the picture of name, which is shown once it is there. It does not wait: the answer does not either.
func Ask(lang, name string) {
	mu.Lock()
	asked++
	mine := asked
	up = nil
	mu.Unlock()
	safe.Go("picture", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		p, err := find(ctx, lang, name)
		if err != nil {
			slog.Info("no picture for the answer", "err", err)
			return
		}
		mu.Lock()
		if mine == asked {
			up, at = p, time.Now()
		}
		mu.Unlock()
		Changed.Emit(struct{}{})
	})
}

// Clear takes it away, and one that is still on its way.
func Clear() {
	mu.Lock()
	defer mu.Unlock()
	asked++
	up = nil
}

// Now is the picture that is there.
func Now() (Picture, bool) {
	mu.Lock()
	defer mu.Unlock()
	if up == nil || time.Since(at) > lasts {
		up = nil
		return Picture{}, false
	}
	return *up, true
}
