package wake

import (
	"path/filepath"
	"testing"
)

func TestHeyJustyIsThere(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "models")
	placeJusty(dir)
	placeJusty(dir)
	m, ok := Find(NewLibrary(dir).Ours(), Justy)
	if !ok || m.Phrase != "Hey Justy" || !m.Uploaded || m.Kind != KindMicroWakeWord {
		t.Fatalf("%+v", m)
	}
	if id := OwnID("Hey Justy"); id != Justy {
		t.Fatal(id)
	}
	if err := CheckMicro(m.Path); err != nil {
		t.Fatal(err)
	}
	if _, err := CheckOwn(justyManifest(), justyModel); err != nil {
		t.Fatal(err)
	}
}
