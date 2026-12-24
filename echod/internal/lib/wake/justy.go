package wake

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
)

// "Hey Justy" comes in the program, not in the image: a device that takes this program over the air has the
// word as well. It is kept beside the others as a word of the owner's own is, which is how it runs on the
// exact front end it was trained for.

// Justy is its ID.
const Justy = "hey_justy"

//go:embed own/hey_justy.tflite
var justyModel []byte

func justyManifest() []byte {
	m := manifest{Type: "micro", WakeWord: "Hey Justy", Model: Justy + ".tflite", TrainedLanguages: []string{"de", "en"}, Uploaded: true}
	m.Micro.SlidingWindowSize, m.Micro.FeatureStepSize = WindowSize, FeatureStep
	b, _ := json.MarshalIndent(m, "", "  ")
	return b
}

// placeJusty puts the word into dir, where it is not there yet or is an older one.
func placeJusty(dir string) {
	if _, err := os.Stat(filepath.Dir(dir)); err != nil {
		return // not a device
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		slog.Warn("wake words cannot be kept", "err", err)
		return
	}
	for name, b := range map[string][]byte{Justy + ".tflite": justyModel, Justy + ".json": justyManifest()} {
		path := filepath.Join(dir, name)
		if have, err := os.ReadFile(path); err == nil && bytes.Equal(have, b) {
			continue
		}
		tmp, err := writeTemp(dir, b)
		if err == nil {
			err = os.Rename(tmp, path)
		}
		if err != nil {
			slog.Warn("the wake word Hey Justy was not placed", "err", err)
			return
		}
	}
}
