package justui

import (
	"embed"
	"image"
	"image/color"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

//go:embed assets/fonts/*.ttf
var fontFiles embed.FS

type weight string

const (
	light   weight = "Light"
	regular weight = "Regular"
	medium  weight = "Medium"
)

var parsed = map[weight]func() *opentype.Font{light: fontOf(light), regular: fontOf(regular), medium: fontOf(medium)}

func fontOf(w weight) func() *opentype.Font {
	return sync.OnceValue(func() *opentype.Font {
		b, err := fontFiles.ReadFile("assets/fonts/Inter-" + string(w) + ".ttf")
		if err != nil {
			panic(err)
		}
		f, err := opentype.Parse(b)
		if err != nil {
			panic(err)
		}
		return f
	})
}

type faceKey struct {
	w    weight
	size int
}

// face is a font at a size in the pixels of a 1280 wide screen.
func (u *UI) face(w weight, size int) font.Face {
	k := faceKey{w, u.s(size)}
	if f, ok := u.faces[k]; ok {
		return f
	}
	f, err := opentype.NewFace(parsed[w](), &opentype.FaceOptions{Size: float64(k.size), DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		panic(err)
	}
	u.faces[k] = f
	return f
}

func width(f font.Face, s string) int { return font.MeasureString(f, s).Ceil() }

// text writes s with its baseline at y, and at says where x is of it: 0 its start, 1 its middle, 2 its end.
func text(dst *image.RGBA, f font.Face, s string, x, y, at int, c color.Color) {
	x -= width(f, s) * at / 2
	(&font.Drawer{Dst: dst, Src: image.NewUniform(c), Face: f, Dot: fixed.P(x, y)}).DrawString(s)
}

// wrap breaks s into lines no wider than w.
func wrap(f font.Face, s string, w int) []string {
	s = readable(f, s)
	var lines []string
	for part := range strings.SplitSeq(s, "\n") {
		line := ""
		for word := range strings.FieldsSeq(part) {
			for width(f, word) > w && len([]rune(word)) > 1 { // a word longer than a line
				r, n := []rune(word), 1
				for n < len(r) && width(f, string(r[:n+1])) <= w {
					n++
				}
				if line != "" {
					lines, line = append(lines, line), ""
				}
				lines, word = append(lines, string(r[:n])), string(r[n:])
			}
			switch {
			case line == "":
				line = word
			case width(f, line+" "+word) <= w:
				line += " " + word
			default:
				lines, line = append(lines, line), word
			}
		}
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// clip is s in one line of width w, cut short with an ellipsis if need be.
func clip(f font.Face, s string, w int) string {
	s = readable(f, s)
	if width(f, s) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && width(f, string(r)+"…") > w {
		r = r[:len(r)-1]
	}
	return strings.TrimSpace(string(r)) + "…"
}

// readable is s without what the font has no picture of, such as emoji, which would be empty boxes.
func readable(f font.Face, s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if _, ok := f.GlyphAdvance(r); !ok {
			return -1
		}
		return r
	}, s)
}
