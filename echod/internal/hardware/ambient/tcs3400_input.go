//go:build !dot

package ambient

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Amazon's own kernel for the 2nd gen Show 8 has its TCS3400 as an input device, with the lux worked out by
// the driver in a file beside it: no hwmsensor to switch on, and no IIO device.

// inputRoot is where input devices are listed; tests point it at a directory of their own.
var inputRoot = "/sys/class/input"

const tcs3400Input = "tcs3400_als"

// inputLux is the driver's als_lux.
type inputLux string

func openInputLux() (inputLux, error) {
	names, _ := filepath.Glob(filepath.Join(inputRoot, "input*", "name"))
	for _, n := range names {
		if b, err := os.ReadFile(n); err != nil || strings.TrimSpace(string(b)) != tcs3400Input {
			continue
		}
		p := inputLux(filepath.Join(filepath.Dir(n), "als_lux"))
		// The driver measures once this is 1, as it is from boot.
		_ = os.WriteFile(filepath.Join(filepath.Dir(n), "als_enable"), []byte("1"), 0o644)
		_, _, err := p.sample()
		return p, err
	}
	return "", fmt.Errorf("ambient: no input device named %s", tcs3400Input)
}

func (p inputLux) sample() (float64, bool, error) {
	b, err := os.ReadFile(string(p))
	if err != nil {
		return 0, false, fmt.Errorf("ambient: %w", err)
	}
	lux, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64)
	if err != nil {
		return 0, false, fmt.Errorf("ambient: %w", err)
	}
	return max(lux, 0), true, nil
}

func (inputLux) close() error { return nil }
