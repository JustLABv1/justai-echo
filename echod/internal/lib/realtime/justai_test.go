package realtime

import (
	"context"
	"testing"
)

func TestJustAITurn(t *testing.T) {
	f := &fakeServer{script: func(m map[string]any) []string {
		switch m["type"] {
		case "session.update":
			return []string{`{"type":"session.created","session":{"justai":{"followUp":true}}}`}
		case "input_audio_buffer.append":
			return []string{`{"type":"justai.wake_rejected"}`}
		}
		return nil
	}}
	// 100 whole milliseconds and a bit: the bit is not sent.
	s, err := Dial(context.Background(), Config{Provider: JustAI, Key: "jdv_x", Endpoint: f.start(t), DeviceModel: "Echo Show",
		Software: "v1", Language: "de", WakePhrase: "Okay Nabu", WakeAudio: func() []int16 { return make([]int16, 1607) }})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	evs := collect(t, s, Rejected)
	if len(evs) != 2 || evs[0].Kind != Settings || !evs[0].FollowUp {
		t.Fatalf("%+v", evs)
	}
	sent := f.sent()
	about := sent[0]["session"].(map[string]any)["justai"].(map[string]any)
	wake := about["wake"].(map[string]any)
	if about["model"] != "Echo Show" || about["softwareVersion"] != "v1" || about["language"] != "de" || wake["phrase"] != "Okay Nabu" || wake["audioMs"] != 100.0 {
		t.Errorf("%v", about)
	}
	if n := len(pcmFrom(sent[1]["audio"].(string))); n != 2400 {
		t.Errorf("%d samples of wake audio, not 2400", n)
	}
}

func TestOnlyJustAIIsToldOfTheWakeWord(t *testing.T) {
	c, _ := codecFor(OpenAI)
	setup := c.setup(Config{WakePhrase: "Okay Nabu", WakeAudio: func() []int16 { t.Error("asked for"); return nil }})
	if _, told := setup[0].(map[string]any)["session"].(map[string]any)["justai"]; told || len(setup) != 1 {
		t.Errorf("%v", setup)
	}
}
