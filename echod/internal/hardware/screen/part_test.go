//go:build !dot && !spot && !panel

package screen

import (
	"bytes"
	"math/rand"
	"testing"
)

// Every page has to hold the whole canvas when it is shown, whatever the frames before said of what they
// changed, and also after a frame that never reached staged.
func TestAPartOfAFrameLeavesNothingOut(t *testing.T) {
	d, _ := fake(1012, 600, [4]uint{16, 8, 0, 24})
	mem := make([][]byte, d.pages)
	for i := range mem {
		mem[i] = make([]byte, d.pageBytes)
	}
	rng := rand.New(rand.NewSource(2))
	rng.Read(d.canvas.Pix)
	staged := append([]byte(nil), d.canvas.Pix...)
	want := make([]byte, d.pageBytes)
	for n := range 60 {
		lo, hi := 0, 1012
		if n > 0 && n%7 != 0 {
			lo = rng.Intn(1000)
			hi = min(lo+1+rng.Intn(200), 1012)
			d.Only(lo, hi)
		}
		for range 3000 {
			at := rng.Intn(600)*d.canvas.Stride + (lo+rng.Intn(hi-lo))*4
			d.canvas.Pix[at] ^= 0xff
		}
		if n%11 == 10 {
			d.missed()
			continue
		}
		part := d.changed(d.canvas, n > 0)
		for y := range 600 {
			row := y * d.canvas.Stride
			copy(staged[row+part.lo*4:row+part.hi*4], d.canvas.Pix[row+part.lo*4:])
		}
		if !bytes.Equal(staged, d.canvas.Pix) {
			t.Fatalf("frame %d: the staged copy differs", n)
		}
		page := n % d.pages
		d.rotate(d.canvas, mem[page], page)
		oldRotate(d, want)
		if !bytes.Equal(mem[page], want) {
			t.Fatalf("frame %d: page %d differs", n, page)
		}
	}
}
