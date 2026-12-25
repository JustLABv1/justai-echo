package justui

import (
	"fmt"
	"image"
	"image/color"
	"time"
)

// Recipe is the page of a recipe that is up: At is 0 for the ingredients, else the step Text is of.
type Recipe struct {
	Title, Servings string
	Ingredients     []string
	At, Steps       int
	Text            string
	ToList          string        // what the button that puts the ingredients on the shopping list says, "" for none
	Wait            time.Duration // how long the step takes, when a timer is offered for it
}

// What the buttons of a recipe do.
const (
	NextPage     = "next"
	PreviousPage = "previous"
	CloseRecipe  = "close-recipe"
	StepTimer    = "step-timer"
	ToList       = "to-list"
)

// cooking is whether the recipe has the screen: also while somebody talks to him, as their eyes are on it,
// but not when he has to say that something is wrong.
func (v View) cooking() bool {
	return v.Recipe != nil && v.Mood != Confused && v.Ring == nil && v.Settings == nil
}

// recipePage is the ingredients or one step, as large as it fits: it is read from the stove.
func (u *UI) recipePage(v View) {
	r := v.Recipe
	x, w := u.s(64), u.w-u.s(64)-u.s(330)
	shut := image.Rect(u.w-u.s(64)-u.s(210), u.s(36), u.w-u.s(64), u.s(104))
	head := u.face(medium, 38)
	text(u.page, head, clip(head, r.Title, w-u.s(130)), x, u.s(84), 0, white)
	text(u.page, u.face(regular, 38), v.Clock, x+w-u.s(20), u.s(84), 2, soft)
	pill(u.page, shut, shut.Dy()/2, panel)
	text(u.page, u.face(medium, 32), v.say("Schließen", "Close"), (shut.Min.X+shut.Max.X)/2, u.s(81), 1, white)

	line := v.say("Zutaten", "Ingredients")
	if r.Servings != "" {
		line += "  ·  " + r.Servings
	}
	if r.At > 0 {
		line = fmt.Sprintf(v.say("Schritt %d von %d", "Step %d of %d"), r.At, r.Steps)
	}
	small := u.face(regular, 32)
	text(u.page, small, clip(small, line, w), x, u.s(140), 0, blue)

	y0, y1 := u.h-u.s(136), u.h-u.s(40)
	top, bottom := u.s(166), y0-u.s(24)
	if len(v.Timers) > 0 || v.Music != nil {
		bottom -= u.s(84)
		u.chips(v, x, bottom+u.s(12), u.w-u.s(88))
	}
	if r.At == 0 {
		u.ingredients(r.Ingredients, image.Rect(x, top, x+w, bottom))
	} else {
		u.step(r.Text, image.Rect(x, top, x+w, bottom))
	}

	// He is in the way of nothing at the side, and a finger on him starts a turn or ends it.
	to, size := u.place(v)
	him, half := Talk, int(size/2)
	if !v.Mood.home() {
		him = Stop
	}
	u.zones = append(u.zones, Zone{image.Rect(int(to.x)-half, int(to.y)-half, int(to.x)+half, int(to.y)+half), him})
	if v.Mood == Listening {
		text(u.page, small, v.say("Ich höre zu", "I’m listening"), int(to.x), int(to.y)+half+u.s(44), 1, soft)
	}
	u.zones = append(u.zones, Zone{shut.Inset(-u.s(20)), CloseRecipe})

	f := u.face(medium, 40)
	button := func(x0, x1 int, s string, ground color.RGBA, id string) {
		b := image.Rect(x0, y0, x1, y1)
		pill(u.page, b, b.Dy()/2, ground)
		text(u.page, f, s, (x0+x1)/2, (y0+y1)/2+u.s(14), 1, white)
		u.zones = append(u.zones, Zone{b.Inset(-u.s(8)), id})
	}
	if r.At > 0 {
		button(x, x+u.s(250), v.say("‹ Zurück", "‹ Back"), panel, PreviousPage)
	}
	if r.Wait > 0 {
		button(x+u.s(282), u.w-u.s(64)-u.s(352), v.say("Timer ", "Timer ")+v.long(r.Wait), panel, StepTimer)
	}
	if r.At == 0 && r.ToList != "" {
		button(x, u.w-u.s(64)-u.s(352), r.ToList, panel, ToList)
	}
	next, id := v.say("Weiter ›", "Next ›"), NextPage
	switch r.At {
	case 0:
		next = v.say("Los geht’s ›", "Start ›")
	case r.Steps:
		next, id = v.say("Fertig", "Done"), CloseRecipe
	}
	button(u.w-u.s(64)-u.s(320), u.w-u.s(64), next, blue, id)
}

// long is a time as it is written on a button.
func (v View) long(d time.Duration) string {
	m := int(d.Round(time.Second) / time.Minute)
	switch {
	case d < time.Minute:
		return fmt.Sprintf(v.say("%d Sek.", "%d sec"), int(d.Seconds()))
	case m >= 60 && m%60 == 0:
		return fmt.Sprintf(v.say("%d Std.", "%d h"), m/60)
	case m >= 60:
		return fmt.Sprintf("%d:%02d %s", m/60, m%60, v.say("Std.", "h"))
	}
	return fmt.Sprintf("%d min", m)
}

func (u *UI) step(s string, in image.Rectangle) {
	for _, size := range []int{64, 56, 48, 40, 34, 28, 24} {
		f, tall := u.face(regular, size), u.s(size*4/3)
		lines := wrap(f, s, in.Dx())
		if room := max(1, in.Dy()/tall); len(lines) > room {
			if size > 24 {
				continue
			}
			lines = lines[:room]
			lines[room-1] = clip(f, lines[room-1]+" …", in.Dx())
		}
		y := in.Min.Y + (in.Dy()-len(lines)*tall)/2
		for i, l := range lines {
			text(u.page, f, l, in.Min.X, y+i*tall+u.s(size), 0, white)
		}
		return
	}
}

// ingredients are in one column while they fit in it large, else in two.
func (u *UI) ingredients(all []string, in image.Rectangle) {
	gap := u.s(40)
	for _, size := range []int{42, 36, 30, 26, 22} {
		f, tall := u.face(regular, size), u.s(size*4/3)
		room := max(1, in.Dy()/tall)
		for columns := 1; columns <= 2; columns++ {
			w := (in.Dx()-gap*(columns-1))/columns - u.s(30)
			col, row, fits := 0, 0, true
			type at struct {
				s        string
				col, row int
				first    bool
			}
			var put []at
			for _, s := range all {
				lines := wrap(f, s, w)
				if row+len(lines) > room { // one is not torn apart
					col, row = col+1, 0
				}
				if col >= columns || len(lines) > room {
					fits = false
					break
				}
				for i, l := range lines {
					put = append(put, at{l, col, row, i == 0})
					row++
				}
			}
			if !fits && (size > 22 || columns < 2) {
				continue
			}
			for _, p := range put {
				x, y := in.Min.X+p.col*(w+u.s(30)+gap), in.Min.Y+p.row*tall
				if p.first {
					dot(u.page, float64(x+u.s(8)), float64(y+u.s(size*2/3)), float64(u.s(6)), blue, 1)
				}
				text(u.page, f, p.s, x+u.s(30), y+u.s(size), 0, white)
			}
			if !fits {
				text(u.page, f, "…", in.Max.X, in.Max.Y-u.s(4), 2, soft)
			}
			return
		}
	}
}
