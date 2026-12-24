package voice

import (
	"slices"
	"strings"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/wakeword"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/mic"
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
