//go:build !dot && !panel

package screen

import "image"

// A frame that changed only some columns of the canvas (Only): on a rotated panel no more than those is
// copied and turned onto the page, which on a Show 8 is most of what a frame costs. Each page of the
// framebuffer keeps count of what the frames shown on the others changed, and gets that with its next one.

// columns are canvas columns, from lo up to hi; none when hi is not above lo.
type columns struct{ lo, hi int }

func (c columns) with(o columns) columns {
	switch {
	case o.hi <= o.lo:
		return c
	case c.hi <= c.lo:
		return o
	}
	return columns{min(c.lo, o.lo), max(c.hi, o.hi)}
}

// parts is the bookkeeping of it.
type parts struct {
	only columns   // what the next Present may keep to, none for the whole canvas
	lost bool      // a frame was drawn that staged never got
	owed []columns // what each page lacks
}

// Only says that the canvas differs from the last Present's in columns lo to hi and nowhere else. It is
// for the next Present alone. Where a frame goes to the panel another way it does nothing.
func (d *Device) Only(lo, hi int) { d.parts.only = columns{lo, hi} }

// changed is the columns of img that staged does not have yet, for the Present under way, and puts them
// down for every page. fits is whether staged holds the frame before.
func (d *Device) changed(img *image.RGBA, fits bool) columns {
	p, all := &d.parts, columns{0, img.Rect.Dx()}
	now := all
	if o := p.only; fits && !p.lost && img == d.canvas && o.lo >= 0 && o.lo < o.hi && o.hi <= all.hi {
		now = o
	}
	p.only, p.lost = columns{}, false
	if len(p.owed) != max(d.pages, 1) {
		p.owed = make([]columns, max(d.pages, 1))
		for i := range p.owed {
			p.owed[i] = all
		}
	}
	for i := range p.owed {
		p.owed[i] = p.owed[i].with(now)
	}
	return now
}

// missed is a frame that did not go through staged.
func (d *Device) missed() { d.parts.only, d.parts.lost = columns{}, true }

// owing is the columns page next lacks, whole bands of them, and settles them.
func (d *Device) owing(next, cols int, whole bool) columns {
	all := columns{0, cols}
	if next >= len(d.parts.owed) {
		return all
	}
	o := d.parts.owed[next]
	d.parts.owed[next] = columns{}
	if whole {
		return all
	}
	return columns{o.lo / band * band, min((o.hi+band-1)/band*band, cols)}
}
