package voice

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/mic"
	"github.com/HuskerMinion/techo5/echod/internal/lib/realtime"
)

func useJustAI(t *testing.T) {
	t.Helper()
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	_ = config.Set().Realtime().Set(config.JustAI, "wss://justai.example.com/api/v1/devices/realtime", "", "", 0)
	_ = config.Set().Realtime().SetKey("jdv_x")
}

func TestJustAIAnswersEveryWakeWord(t *testing.T) {
	useJustAI(t)
	c := &conversation{direct: newDirect(func(event) {}), realtime: newRealtime(func(event) {})}
	for slot := range 2 {
		if _, rt := c.backendFor(slot).(*rtBackend); !rt || haAnswers(slot) {
			t.Errorf("slot %d is not JustAI's", slot)
		}
	}
	if !c.realtime.Ready() {
		t.Error("not ready")
	}
	// Another server or none: the token goes, and with it JustAI.
	_ = config.Set().Realtime().Set("", "", "", "", 0)
	if _, rt := c.backendFor(0).(*rtBackend); rt || config.Get().Realtime.Key != "" {
		t.Error("still JustAI's after it was disconnected")
	}
}

func TestJustAIFollowUpIsTheServersSetting(t *testing.T) {
	useJustAI(t)
	_ = config.Set().Wake(0).FollowUp(8)
	c := &conversation{realtime: newRealtime(func(event) {})}
	if d := c.followUpFor(0); d != 0 {
		t.Errorf("listens %v after a reply, unasked", d)
	}
	c.realtime.followUp.Store(true)
	if d := c.followUpFor(0); d != 8*time.Second {
		t.Errorf("%v", d)
	}
}

func TestJustAIWakeCheck(t *testing.T) {
	useJustAI(t)
	_ = config.Set().Microphone().Cancel(true)
	was := waitWakeTail
	t.Cleanup(func() { waitWakeTail = was })
	at := time.Unix(1000, 0)
	now := at.Add(100 * time.Millisecond)
	waitWakeTail = func(d time.Duration) { now = now.Add(d + 50*time.Millisecond) }
	var asked time.Duration
	c := &conversation{
		now: func() time.Time { return now }, opened: at, busy: func() bool { return false },
		listen: func(_ string, d time.Duration) (<-chan []int16, []int16, func()) {
			asked = d
			return nil, make([]int16, samplesIn(d)), func() {}
		},
	}
	w := c.wakeCheckFor(nextTurn{woke: true}, "Okay Nabu", 0)
	if w == nil || w.phrase != "Okay Nabu" {
		t.Fatalf("%+v", w)
	}
	// Two seconds up to the detection and the word's tail, not the 50 ms that came after it.
	if n := len(w.audio()); n != samplesIn(mic.Confirming+wakeAudioTail) || asked != mic.Confirming+350*time.Millisecond {
		t.Errorf("%d samples, of %v", n, asked)
	}
	for name, n := range map[string]nextTurn{
		"a button": {}, "a follow-up": {woke: true, followUp: true}, "over a reply": {woke: true, overTurn: true},
	} {
		if c.wakeCheckFor(n, "Okay Nabu", 0) != nil {
			t.Errorf("%s was sent for checking", name)
		}
	}
	_ = config.Set().Realtime().Set("openai", "", "", "", 0)
	if c.wakeCheckFor(nextTurn{woke: true}, "Okay Nabu", 0) != nil {
		t.Error("another provider was sent the wake word")
	}
}

func TestJustAITurnsAWakeDown(t *testing.T) {
	g := newRTRig(t)
	useJustAI(t)
	var got realtime.Config
	g.r.dial = func(_ context.Context, c realtime.Config) (rtSession, error) {
		got = c
		s := newFakeSession()
		g.sess = append(g.sess, s)
		g.dialed <- struct{}{}
		return s, nil
	}
	_ = g.r.startWoken(-1, &wakeCheck{phrase: "Okay Nabu", audio: func() []int16 { return nil }})
	s := g.waitDial(t)
	if got.WakePhrase != "Okay Nabu" || got.WakeAudio == nil || got.DeviceModel == "" {
		t.Errorf("%+v", got)
	}
	s.events <- realtime.Event{Kind: realtime.Settings, FollowUp: true}
	s.events <- realtime.Event{Kind: realtime.Rejected}
	g.waitPosted(t, evWakeRejected)
	if !g.r.followUp.Load() {
		t.Error("the server's follow-up setting was not kept")
	}
	_ = g.r.Stop()
	g.r.counting.Wait()
	if config.Get().Realtime.UsedSeconds != 0 {
		t.Error("the day's minutes were counted")
	}
}

func TestJustAIListensAfterAQuestion(t *testing.T) {
	useJustAI(t)
	for said, want := range map[string]bool{
		"Ich kann nur Olbernhau. Möchtest du das wissen?": true, "Welche Stadt? Sag einfach den Namen.": true,
		"Es regnet.": false, "": false,
		"Was ist Regen? Das ist Wasser, das aus Wolken fällt, wenn die Tropfen zu schwer werden.": false,
	} {
		if asksBack(said) != want {
			t.Errorf("%q: %v", said, !want)
		}
	}
	c := &conversation{realtime: newRealtime(func(event) {})}
	c.realtime.asked.Store(true)
	if d := c.followUpFor(0); d != justAIAnswerWithin {
		t.Errorf("listens %v after a question", d)
	}
	if !c.followsReply(0) {
		t.Error("the question is not listened for")
	}
}

func TestJustAIOnlyStop(t *testing.T) {
	for said, want := range map[string]bool{
		"Stopp.": true, "Stop!": true, "Alexa, stopp.": true, "Hör auf": true, "Alexa": false, "": false,
		"Stopp den Timer": false, "Wann hält der Bus?": false,
	} {
		if onlyStop(said, "Alexa") != want {
			t.Errorf("%q: %v", said, !want)
		}
	}
}

func TestJustAIAnswerIsNotTakenOverAtOnce(t *testing.T) {
	useJustAI(t)
	now := time.Unix(1000, 0)
	c := &conversation{now: func() time.Time { return now }, realtime: newRealtime(func(event) {}), phase: phaseReplying}
	c.be, c.reply.began = c.realtime, now.Add(-time.Second)
	if !c.tooEarly(nextTurn{woke: true}) {
		t.Error("a second in, the wake word ends the answer")
	}
	if c.tooEarly(nextTurn{}) {
		t.Error("a touch does not")
	}
	now = now.Add(time.Second)
	if c.tooEarly(nextTurn{woke: true}) {
		t.Error("two seconds in, it does not")
	}
}

func TestJustAIEndPause(t *testing.T) {
	useJustAI(t)
	if q := endpointSettings().Quiet; q != justAIEndPause {
		t.Errorf("%d", q)
	}
	_ = config.Set().Microphone().EndPause(6)
	if q := endpointSettings().Quiet; q != 6 {
		t.Errorf("the device's own setting is not kept: %d", q)
	}
}

func TestJustAIIsAskedByTheDevice(t *testing.T) {
	g := newRTRig(t)
	useJustAI(t)
	s := &askedSession{fakeSession: newFakeSession(), asked: make(chan string, 1)}
	g.r.dial = func(context.Context, realtime.Config) (rtSession, error) { return s, nil }
	_ = g.r.startWith(-1, nil, "Wie sieht mein Tag aus?")
	select {
	case q := <-s.asked:
		if q != "Wie sieht mein Tag aus?" {
			t.Error(q)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("nothing was asked")
	}
	if s.ended != 0 || s.audio != 0 {
		t.Error("speech was sent with it")
	}
	_ = g.r.Stop()
}

type askedSession struct {
	*fakeSession
	asked chan string
}

func (s *askedSession) Ask(q string) error { s.asked <- q; return nil }

func TestJustAIThresholds(t *testing.T) {
	useJustAI(t)
	_ = config.Set().Wake(0).Threshold(config.DefaultThreshold)
	for _, c := range []struct {
		id   string
		want float64
	}{{"alexa", 0.90}, {"hey_justy", 0.80}, {"alexa", 0.90}} {
		if fitThreshold(0, c.id); config.Get().Wake.Slot(0).Threshold != c.want {
			t.Errorf("%s at %v", c.id, config.Get().Wake.Slot(0).Threshold)
		}
	}
	_ = config.Set().Wake(0).Threshold(0.7)
	if fitThreshold(0, "hey_justy"); config.Get().Wake.Slot(0).Threshold != 0.7 {
		t.Error("somebody's own setting was changed")
	}
}

func TestSpokenLanguage(t *testing.T) {
	t.Cleanup(config.UseWithRestore(filepath.Join(t.TempDir(), "state.json")))
	for set, want := range map[string]string{"": "", "en": "", "de": "de", "pt-BR": "pt"} {
		_ = config.Set().Screen().Language(set)
		if got := spokenLanguage(); got != want {
			t.Errorf("%q: %q, not %q", set, got, want)
		}
	}
}
