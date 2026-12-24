//go:build !dot

package display

import "github.com/HuskerMinion/techo5/echod/internal/config"

// justOn is whether the screen is JustAI's.
func justOn() bool { return config.Get().Realtime.JustAI() && !config.Get().JustUI.Off }
