package voice

import (
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/activity"
	"github.com/HuskerMinion/techo5/echod/internal/feature/wakeword"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/mic"
	"github.com/HuskerMinion/techo5/echod/internal/lib/wake"
)

// JustAI answers through realtime voice (realtime.go), whose events its server speaks. What is its own is
// here: the wake word goes along to be checked a second time, so a conversation the small model on the
// device mistook for it is not answered, and listening after an answer is a setting of the server's.

// justAIFollowUp is how long to listen after an answer when the slot does not say.
const justAIFollowUp = 6 * time.Second

// justAIAnswerWithin is how long to listen after an answer that asked something back: whoever was asked
// has to think first. It does not wait for the server's setting, which is about every other answer.
const justAIAnswerWithin = 8 * time.Second

// justAIEndPause is the pause that ends what somebody says, in tenths of a second, when the device has no
// setting of its own: longer than TECHO5's, which took a breath in the middle of a question for its end.
const justAIEndPause = 9

// justAISettled is how much of an answer has to have been heard before the wake word takes it over. One
// this early is somebody who called again because the answer took its time, or the answer's own sound
// before the echo canceller has caught up with it; neither wants the answer gone.
const justAISettled = 1500 * time.Millisecond

// wakeCheck is the wake word that opened a turn. audio may wait for the end of the word, so it is called
// off the conversation's goroutine.
type wakeCheck struct {
	phrase string
	audio  func() []int16
}

// wakeCheckFor is what to send with a turn n opens in slot, or nil when no wake word opened it, or it
// cannot be judged: said over a reply, whose sound is in the recording too.
func (c *conversation) wakeCheckFor(n nextTurn, phrase string, slot int) *wakeCheck {
	if !config.Get().Realtime.JustAI() || !n.woke || n.followUp || n.asked || n.overTurn || phrase == "" || c.micBusy() {
		return nil
	}
	at, now := c.opened, c.now
	before := c.wakeAudioDuration(at, max(now().Sub(at), 0))
	if before <= 0 {
		return nil
	}
	take := func(tail time.Duration) []int16 {
		since := max(now().Sub(at), 0)
		_, pcm, unlisten := c.listenHistory("wake check", before+since)
		unlisten()
		if extra := samplesIn(since - tail); extra > 0 {
			pcm = pcm[:max(len(pcm)-extra, 0)]
		}
		if len(pcm) < samplesIn(wakeAudioMin) {
			return nil
		}
		return pcm
	}
	if holdsForTone(slot, n.followUp) {
		// The wake sound starts now and would drown the end of the word: what there is has to do.
		pcm := take(0)
		return &wakeCheck{phrase: phrase, audio: func() []int16 { return pcm }}
	}
	return &wakeCheck{phrase: phrase, audio: func() []int16 {
		if wait := wakeAudioTail - now().Sub(at); wait > 0 {
			waitWakeTail(wait)
		}
		return take(wakeAudioTail)
	}}
}

// followUpFor is how long slot listens after a reply, zero for not at all.
func (c *conversation) followUpFor(slot int) time.Duration {
	d := wakeword.FollowUp(slot)
	if !config.Get().Realtime.JustAI() || c.realtime == nil || !config.Get().RealtimeSlot(slot) {
		return d
	}
	if c.realtime.asked.Load() {
		return min(max(d, justAIAnswerWithin), mic.Held)
	}
	if !c.realtime.followUp.Load() {
		return 0
	}
	if d <= 0 {
		d = justAIFollowUp
	}
	return min(d, mic.Held)
}

// asksBack is whether an answer ends by asking something: with a question, or one and a few more words
// ("Which one? Just say the name.").
func asksBack(said string) bool {
	i := strings.LastIndex(said, "?")
	return i >= 0 && len([]rune(said[i+1:])) <= 40
}

// tooEarly is whether a wake word is heard so early in JustAI's answer that it does not end it.
func (c *conversation) tooEarly(n nextTurn) bool {
	if _, rt := c.be.(*rtBackend); !rt || !config.Get().Realtime.JustAI() || !n.woke || c.phase != phaseReplying {
		return false
	}
	return c.reply.began.IsZero() || c.now().Sub(c.reply.began) < justAISettled
}

// justAIStops are the ways to say no more than "stop".
var justAIStops = []string{
	"stop", "stopp", "stoppe", "stopp stopp", "stop stop", "halt", "halt stopp", "stopp bitte", "bitte stopp", "stop bitte",
	"hör auf", "hör bitte auf", "aufhören", "abbrechen", "abbruch", "schluss", "schluss jetzt", "genug", "es reicht", "das reicht",
	"sei still", "sei ruhig", "sei leise", "ruhe", "ruhe bitte", "still", "stop it", "stop please", "be quiet", "quiet", "cancel",
}

// onlyStop is whether all that was said is to stop, the wake word before it aside.
func onlyStop(text, wakePhrase string) bool {
	words := closingSplit(text)
	if wake := closingSplit(wakePhrase); len(wake) > 0 && len(words) > len(wake) && slices.Equal(words[:len(wake)], wake) {
		words = words[len(wake):]
	}
	return slices.Contains(justAIStops, strings.Join(words, " "))
}

// Ask puts a question to JustAI that nobody spoke, and has the answer said and shown as any other: the look
// at the day after an alarm. Nothing is asked while a turn is open.
func (v *Voice) Ask(text string) { v.turn.post(event{kind: evAsk, text: text}) }

// ask opens the turn of Ask, which begins where a spoken one has been heard. It reports whether it did.
func (c *conversation) ask(text string) bool {
	if text == "" || c.phase != phaseIdle || c.pending != nil || c.deciding != nil || c.watch != nil || micTaken() || !config.Get().Realtime.JustAI() {
		return false
	}
	rt, ok := c.backendFor(0).(*rtBackend)
	if !ok || !rt.Ready() {
		return false
	}
	c.be, c.slot = rt, 0
	c.followUp, c.woke, c.asked, c.followUps, c.opened = false, false, false, 0, c.now()
	c.lookHere, c.lateRun, c.closing, c.closingExact = false, false, false, false
	c.overRing, c.overVideo = false, videoRunning()
	c.hold(true)
	phrase, _ := c.phraseFor(0)
	c.turn = c.log.Begin(1, phrase, activity.Button)
	gen := rt.generation()
	c.send("start", func() error { return rt.startWith(gen, nil, text) })
	c.shown, c.reply = State{}, reply{}
	c.enter(phaseThinking)
	c.arm(wakeword.MaxThink(0))
	c.showPhase(wakeword.ThinkingEffect(0))
	slog.Info("asking JustAI by itself")
	return true
}

// How sure the device has to be of a wake word when JustAI answers, which hears it again and turns down what
// was none. The model of Hey Justy is slower to be sure than the others. In voices and rooms it was not trained
// on it heard 62 of 100 at 0.80 and 56 at 0.85, where Alexa's hears 56, and took one word an hour of talk
// without a pause for its own at 0.80, half as many at 0.85: few enough for JustAI's second look.
const (
	justAIThreshold = 0.90
	justyThreshold  = 0.80
)

func thresholdFor(id string) float64 {
	if id == wake.Justy {
		return justyThreshold
	}
	return justAIThreshold
}

// fitThreshold gives slot what its word needs, unless somebody has set it to something of their own.
func fitThreshold(slot int, id string) {
	c := config.Get()
	if id == "" || !c.Realtime.JustAI() {
		return
	}
	switch at := c.Wake.Slot(slot).Threshold; at {
	case config.DefaultThreshold, justAIThreshold, justyThreshold:
		if want := thresholdFor(id); at != want {
			if err := config.Set().Wake(slot).Threshold(want); err != nil {
				slog.Error("saving the wake threshold failed", "slot", slot+1, "err", err)
			}
		}
	}
}

// FitThresholds does it for every slot: the device has just been paired.
func FitThresholds() {
	for i, w := range config.Get().Wake.Words {
		id := w.ID
		if id == "" {
			id = wake.DefaultModel
		}
		fitThreshold(i, id)
	}
}

// spokenLanguage is the language the device is set to, as JustAI's transcription takes it: "de". English is
// the setting left alone as often as chosen, so the server is not told of it.
func spokenLanguage() string {
	lang, _, _ := strings.Cut(strings.ToLower(config.Get().Screen.Language), "-")
	if len(lang) != 2 || lang == "en" {
		return ""
	}
	return lang
}
