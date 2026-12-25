// Package justlink is what a device paired with JustAI has from its server besides conversations: the
// reminders its owner has set in JustAI, wherever they set them, which are said and shown here until
// somebody has dealt with them, and JustAI's voice for everything else the device says by itself.
//
// The reminders are kept here as they come, so one is said on time while the server is out of reach.
package justlink

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/component"
	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/media"
	"github.com/HuskerMinion/techo5/echod/internal/feature/remind"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/speaker"
	"github.com/HuskerMinion/techo5/echod/internal/lib/justai"
	"github.com/HuskerMinion/techo5/echod/internal/lib/safe"
)

const (
	// late is how long after its time a reminder is still said, by a device that was off.
	late = time.Hour
	// oldServer is how long until a server that knows none of this is asked again.
	oldServer = 10 * time.Minute
	// Snooze is how long "later" puts a reminder off.
	Snooze = 10 * time.Minute
)

// again is when a reminder nobody has dealt with is said again, after its time.
var again = []time.Duration{3 * time.Minute, 10 * time.Minute, 30 * time.Minute}

// Reminder is one that is due here and not dealt with.
type Reminder struct {
	ID, Label string
	At        time.Time
}

type entry struct {
	justai.Reminder
	next time.Time // when it is said next, zero for not again
	said int       // how often it has been
}

type Link struct {
	mu   sync.Mutex
	list map[string]*entry
	acks map[string]bool // dealt with here, and the server not told yet
	old  time.Time       // the server had no speech: not asked before then

	wake chan struct{}

	// Replaced in tests.
	now    func() time.Time
	show   func(r remind.Reminder, quiet bool)
	down   func(id string)
	quiet  func() bool
	screen func() bool
}

var shared = newLink()

func newLink() *Link {
	return &Link{list: map[string]*entry{}, acks: map[string]bool{}, wake: make(chan struct{}, 1), now: time.Now,
		show: func(r remind.Reminder, quiet bool) { remind.Get().Put(r, quiet) }, down: func(id string) { remind.Get().TakeDown(id) },
		quiet: config.Quiet, screen: func() bool { _, up := remind.Get().Showing(); return up }}
}

func Get() *Link { return shared }

func init() {
	remind.SetVoice(shared.Speak)
	component.Register(component.Network, shared, component.Order(87))
}

func (l *Link) Name() string { return "justai link" }

func api() (justai.API, bool) {
	rt := config.Get().Realtime
	return justai.On(rt.Endpoint, rt.Key), rt.JustAI()
}

// Run says what comes due until ctx ends.
func (l *Link) Run(ctx context.Context) error {
	safe.Go("justai reminders", func() { l.follow(ctx) })
	for {
		wait := l.tick()
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return nil
		case <-t.C:
		case <-l.wake:
			t.Stop()
		}
	}
}

func (l *Link) nudge() {
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

// follow keeps the reminders as the server has them.
func (l *Link) follow(ctx context.Context) {
	version, failed, from := "", 0, justai.API{}
	pause := func(d time.Duration) {
		select {
		case <-ctx.Done():
		case <-time.After(d):
		}
	}
	for ctx.Err() == nil {
		a, paired := api()
		if a != from {
			// Another server, or none: the reminders were its owner's.
			from, version = a, ""
			l.take(nil)
		}
		if !paired {
			pause(5 * time.Second)
			continue
		}
		l.tell(ctx, a)
		list, v, err := a.Reminders(ctx, version)
		switch {
		case errors.Is(err, justai.ErrNotOffered):
			slog.Info("justai: this server has no reminders for devices")
			pause(oldServer)
		case err != nil:
			failed++
			if failed == 3 {
				slog.Warn("justai: the reminders cannot be read", "err", err)
			}
			pause(time.Duration(min(failed*failed, 12)) * 10 * time.Second)
		default:
			failed, version = 0, v
			l.take(list)
			pause(time.Second) // a server that answers at once is not asked without a breath
		}
	}
}

// tell says what was dealt with here to the server, which tells the others.
func (l *Link) tell(ctx context.Context, a justai.API) {
	l.mu.Lock()
	var ids []string
	for id := range l.acks {
		ids = append(ids, id)
	}
	l.mu.Unlock()
	for _, id := range ids {
		if err := a.Done(ctx, id); err != nil && !errors.Is(err, justai.ErrNotOffered) {
			slog.Info("justai: a reminder's end not told yet", "err", err)
			return
		}
		l.mu.Lock()
		delete(l.acks, id)
		l.mu.Unlock()
	}
}

// take replaces the list by the server's. One that is gone from it has been dealt with elsewhere.
func (l *Link) take(list []justai.Reminder) {
	now := l.now()
	l.mu.Lock()
	next := map[string]*entry{}
	for _, r := range list {
		r.Message = strings.TrimSpace(r.Message)
		if r.ID == "" || r.Message == "" || l.acks[r.ID] || now.Sub(r.DueAt) > late {
			continue
		}
		if had := l.list[r.ID]; had != nil && had.DueAt.Equal(r.DueAt) {
			had.Message = r.Message
			next[r.ID] = had
			continue
		}
		next[r.ID] = &entry{Reminder: r, next: r.DueAt}
	}
	var gone []string
	for id, e := range l.list {
		if next[id] != e && e.said > 0 {
			gone = append(gone, id)
		}
	}
	l.list = next
	l.mu.Unlock()
	for _, id := range gone {
		l.down(id)
	}
	if len(gone) > 0 {
		l.showNext()
	}
	l.nudge()
}

// tick says what is due, one at a time, and returns how long until the next.
func (l *Link) tick() time.Duration {
	now := l.now()
	l.mu.Lock()
	var due *entry
	for _, e := range l.list {
		if !e.next.IsZero() && !e.next.After(now) && (due == nil || e.DueAt.Before(due.DueAt)) {
			due = e
		}
	}
	if due == nil {
		wait := time.Minute // the clock may be set
		for _, e := range l.list {
			if !e.next.IsZero() {
				wait = min(wait, e.next.Sub(now))
			}
		}
		l.mu.Unlock()
		return max(wait, 10*time.Millisecond)
	}
	first := due.said == 0
	due.next = time.Time{}
	if due.said < len(again) {
		due.next = now.Add(again[due.said])
	}
	due.said++
	r := l.card(due)
	l.mu.Unlock()

	// It was set for this time on purpose; saying it again is the device's own idea, and not at night.
	l.show(r, !first && l.quiet())
	return 8 * time.Second // another one waits for the words of this one
}

// card is e for the screen; with l.mu held.
func (l *Link) card(e *entry) remind.Reminder {
	id := e.ID
	return remind.Reminder{ID: id, Label: e.Message, At: e.DueAt, Done: func() { l.Done(id) }}
}

// showNext puts up another one that is due, without a sound: it has been heard.
func (l *Link) showNext() {
	if l.screen() {
		return
	}
	l.mu.Lock()
	var next *entry
	for _, e := range l.list {
		if e.said > 0 && (next == nil || e.DueAt.After(next.DueAt)) {
			next = e
		}
	}
	if next == nil {
		l.mu.Unlock()
		return
	}
	r := l.card(next)
	l.mu.Unlock()
	l.show(r, true)
}

// Due are the reminders that have been said and not dealt with, the newest first.
func (l *Link) Due() []Reminder { return l.pick(func(e *entry) bool { return e.said > 0 }, true) }

// Coming are those still to come until end, in order.
func (l *Link) Coming(end time.Time) []Reminder {
	return l.pick(func(e *entry) bool { return e.said == 0 && e.DueAt.Before(end) }, false)
}

func (l *Link) pick(want func(*entry) bool, newest bool) []Reminder {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []Reminder
	for _, e := range l.list {
		if want(e) {
			out = append(out, Reminder{e.ID, e.Message, e.DueAt})
		}
	}
	slices.SortFunc(out, func(a, b Reminder) int {
		if newest {
			return b.At.Compare(a.At)
		}
		return a.At.Compare(b.At)
	})
	return out
}

// Done is a reminder dealt with: gone here at once, and everywhere once the server knows.
func (l *Link) Done(id string) {
	l.mu.Lock()
	_, have := l.list[id]
	delete(l.list, id)
	if have {
		l.acks[id] = true
	}
	l.mu.Unlock()
	l.down(id)
	l.showNext()
	if a, paired := api(); have && paired {
		safe.Go("justai reminder done", func() { l.tell(context.Background(), a) })
	}
}

// Later has a reminder said again after d, and takes it off the screen until then.
func (l *Link) Later(id string, d time.Duration) bool {
	l.mu.Lock()
	e := l.list[id]
	if e != nil {
		e.next, e.said = l.now().Add(d), 0
	}
	l.mu.Unlock()
	if e == nil {
		return false
	}
	l.down(id)
	l.showNext()
	l.nudge()
	return true
}

// Voice is words said in JustAI's voice, at the rate speech is played at here.
func (l *Link) Voice(words string) ([]int16, error) {
	a, paired := api()
	if !paired {
		return nil, errors.New("not paired with JustAI")
	}
	l.mu.Lock()
	wait := l.now().Before(l.old)
	l.mu.Unlock()
	if wait {
		return nil, justai.ErrNotOffered
	}
	pcm, err := a.Speech(context.Background(), words)
	if errors.Is(err, justai.ErrNotOffered) {
		l.mu.Lock()
		l.old = l.now().Add(oldServer)
		l.mu.Unlock()
	}
	if err != nil {
		return nil, err
	}
	return media.ToVoiceRate(pcm, justai.SpeechRate), nil
}

// Speak has the device say words, and reports whether it does: it returns as they begin.
func (l *Link) Speak(words string) bool {
	if strings.TrimSpace(words) == "" {
		return false
	}
	if _, paired := api(); !paired {
		return false
	}
	pcm, err := l.Voice(words)
	if err != nil {
		slog.Info("justai: words left to Home Assistant's voice", "err", err)
		return false
	}
	speaker.Sound().ClaimSpeech("justai says", func(_ context.Context, p *speaker.Player) error {
		p.PlayVoice(pcm)
		return nil
	})
	return true
}
