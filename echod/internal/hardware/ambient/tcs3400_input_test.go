//go:build !dot

package ambient

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTheShow8sSensorOnAmazonsKernel(t *testing.T) {
	was := inputRoot
	t.Cleanup(func() { inputRoot = was })
	inputRoot = t.TempDir()
	if _, err := openInputLux(); err == nil {
		t.Fatal("a sensor where there is none")
	}
	dir := filepath.Join(inputRoot, "input3")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, v := range map[string]string{"name": "tcs3400_als\n", "als_lux": "37\n", "als_enable": "0"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(v), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	p, err := openInputLux()
	if err != nil {
		t.Fatal(err)
	}
	if lux, ok, err := p.sample(); lux != 37 || !ok || err != nil {
		t.Errorf("%v %v %v", lux, ok, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "als_enable")); string(b) != "1" {
		t.Error("it was not switched on")
	}
}
