package justui

import "time"

// Life is what Justy does while nobody is talking to him: he gets tired and falls asleep, wakes up, dances
// to music, is glad about an answer. It is given what the device knows (Signals) and says his mood; it reads
// no clock and no sensor, so a day of his can be told in a test.
type Life struct {
	begun  bool
	active time.Time // when somebody was last here

	short Mood // a mood that passes by itself
	until time.Time

	busy, spoke, near, dark, asleep, timer bool

	darkSince, nearAt, peeked, touched, stroked time.Time

	greet      bool
	greetUntil time.Time

	yawned bool      // he has, since he got tired
	whimAt time.Time // when he does the next thing for no reason, and how many he has done
	whims  int
}

// Signals is what the device knows this moment.
type Signals struct {
	Now time.Time

	Busy     bool // a turn is running, a bell rings, or the settings are open
	Speaking bool // the turn is being answered
	Failed   bool // the turn went wrong

	Night, Muted, Offline bool
	Music                 bool // music plays here
	Timer                 bool // a timer runs
	TimerEnds             bool // and is about to ring
	Cold                  bool // it freezes outside
	Rain, Storm, Sun      bool // and what else it does there
	Birthday              bool // it is somebody's

	Dark, LightKnown bool // the room's light
	Near             bool // the camera sees somebody, if it may
	Noise            bool // something loud, just now

	Touched, Stroked time.Time // the last finger, and the last one that went across him
}

const (
	tiredAfter  = 4 * time.Minute
	asleepAfter = 6 * time.Minute
	// In a dark room nobody is expected.
	darkFor         = 20 * time.Second
	tiredAfterDark  = 45 * time.Second
	asleepAfterDark = 90 * time.Second

	awayFor  = 5 * time.Minute // how long nobody was near for the next to be greeted
	greetFor = 6 * time.Second
	peekEach = 2 * time.Minute // a noisy evening does not have him blink all the time
)

var lasts = map[Mood]time.Duration{
	Waking: 1800 * time.Millisecond, Happy: 2400 * time.Millisecond, Loved: 3500 * time.Millisecond,
	Curious: 3 * time.Second, Peeking: 3 * time.Second,
	Yawning: 2800 * time.Millisecond, Sneezing: 2300 * time.Millisecond, Waving: 2600 * time.Millisecond,
	Looking: 3400 * time.Millisecond, Festive: 4 * time.Second,
}

func (l *Life) pass(m Mood, now time.Time) { l.short, l.until = m, now.Add(lasts[m]) }

// Mood is what he does now. While Busy it is not asked for: the turn has moods of its own.
func (l *Life) Mood(s Signals) Mood {
	if !l.begun {
		l.begun, l.active, l.touched, l.stroked = true, s.Now, s.Touched, s.Stroked
		l.near, l.nearAt, l.dark = s.Near, s.Now, s.LightKnown && s.Dark
		l.darkSince = s.Now
	}
	stirred := false // something that wakes him
	if s.Touched.After(l.touched) {
		l.touched, stirred = s.Touched, true
	}
	if s.Near {
		if !l.near && s.Now.Sub(l.nearAt) >= awayFor {
			stirred, l.greet = true, !s.Night && !s.Muted
		}
		l.active, l.nearAt = s.Now, s.Now
	}
	l.near = s.Near
	dark := s.LightKnown && s.Dark
	switch {
	case dark && !l.dark:
		l.darkSince = s.Now
	case !dark && l.dark && s.LightKnown && s.Now.Sub(l.darkSince) >= darkFor:
		stirred = true
	}
	l.dark = dark

	if s.Busy {
		l.busy, l.spoke = true, s.Speaking && !s.Failed
		l.active, l.short, l.asleep, l.greet = s.Now, Resting, false, false
		return Resting
	}
	if l.busy {
		l.busy = false
		if l.spoke {
			l.pass(Happy, s.Now)
		}
	}
	if stirred || s.Music {
		l.active = s.Now
	}
	if s.TimerEnds != l.timer {
		if l.timer = s.TimerEnds; l.timer {
			l.active = s.Now
		}
	}
	if s.Night || s.Muted {
		// By night the screen is a night light, and with the microphone off he hears nothing: he sleeps
		// whatever goes on.
		l.short, l.asleep, l.greet = Resting, true, false
		return Asleep
	}
	if stirred && l.asleep {
		l.asleep = false
		l.pass(Waking, s.Now)
	}
	if s.Stroked.After(l.stroked) {
		l.stroked, l.asleep = s.Stroked, false
		l.pass(Loved, s.Now)
	}
	if l.greet && (l.short == Resting || !s.Now.Before(l.until)) {
		l.greet, l.greetUntil = false, s.Now.Add(greetFor)
		l.pass(Waving, s.Now)
	}
	if l.short != Resting && s.Now.Before(l.until) {
		return l.short
	}
	l.short = Resting

	quiet, tired, asleep := s.Now.Sub(l.active), tiredAfter, asleepAfter
	if dark && s.Now.Sub(l.darkSince) >= darkFor {
		tired, asleep = tiredAfterDark, asleepAfterDark
	}
	if l.asleep = quiet >= asleep && !s.Timer; l.asleep {
		if s.Noise && s.Now.Sub(l.peeked) >= peekEach {
			l.peeked = s.Now
			l.pass(Peeking, s.Now)
			return Peeking
		}
		return Asleep
	}
	if quiet < tired {
		l.yawned = false
	}
	switch {
	case s.TimerEnds:
		return Excited
	case s.Offline:
		return Worried
	case s.Music:
		return Dancing
	case quiet >= tired && !s.Timer:
		if !l.yawned {
			l.yawned = true
			l.pass(Yawning, s.Now)
			return Yawning
		}
		return Drowsy
	case s.Noise && s.Now.Sub(l.peeked) >= peekEach:
		l.peeked = s.Now
		l.pass(Curious, s.Now)
		return Curious
	}
	if m, ok := l.whim(s); ok {
		l.pass(m, s.Now)
		return m
	}
	switch {
	case s.Storm:
		return Stormy
	case s.Rain:
		return Rainy
	case s.Cold:
		return Cold
	case s.Sun:
		return Sunny
	}
	return Resting
}

// whims are the little things he does for no reason, one after the other.
var whims = []Mood{Looking, Sneezing, Waving, Looking, Yawning}

// whim is one of them, about once a minute while he is awake.
func (l *Life) whim(s Signals) (Mood, bool) {
	if l.whimAt.IsZero() || s.Now.Sub(l.whimAt) > 5*time.Second { // he was busy with something else
		l.whimAt = s.Now.Add(l.pause())
	}
	if s.Now.Before(l.whimAt) {
		return Resting, false
	}
	m := whims[l.whims%len(whims)]
	if s.Birthday && l.whims%2 == 0 {
		m = Festive
	}
	l.whims++
	l.whimAt = s.Now.Add(l.pause())
	return m, true
}

func (l *Life) pause() time.Duration {
	return 40*time.Second + time.Duration(40*orbHash(l.whims))*time.Second
}

// Greets is whether he is saying hello to somebody who came.
func (l *Life) Greets(now time.Time) bool { return now.Before(l.greetUntil) && !l.asleep }

// greeting is how he does.
func (v View) greeting() string {
	switch h := v.Now.Hour(); {
	case h >= 4 && h < 11:
		return v.say("Guten Morgen!", "Good morning!")
	case h >= 18 || h < 4:
		return v.say("Guten Abend!", "Good evening!")
	}
	return v.say("Hallo!", "Hello!")
}
