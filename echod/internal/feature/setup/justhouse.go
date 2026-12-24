package setup

import (
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/house"
	"github.com/HuskerMinion/techo5/echod/internal/lib/hass"
)

func init() { saves["justhouse"] = saveJustHouse }

// justHouseSection is what voice may do in the house (feature/house). It is asked here, by whoever has the setup
// page's password, and cannot be changed by voice.
func justHouseSection(w http.ResponseWriter, token string) {
	if !config.Get().Realtime.JustAI() {
		return
	}
	sectionOpen(w, "justhouse", jt("house"), justHouseSummary())
	fmt.Fprintf(w, `<p class="note">%s</p>`, html.EscapeString(jt("house_intro")))
	if !hass.Get().Ready() {
		fmt.Fprintf(w, `<p>%s</p>`, html.EscapeString(jt("house_no_ha")))
		sectionClose(w)
		return
	}
	h := config.Get().House
	fmt.Fprint(w, `<form method="post" action="/setup/save">`)
	hidden(w, token, "justhouse")
	box := func(name, value, label string, on bool) {
		fmt.Fprintf(w, `<p style="margin:.3rem 0"><label><input type="checkbox" name="%s" value="%s"%s> %s</label></p>`,
			name, html.EscapeString(value), checked(on), html.EscapeString(label))
	}
	fmt.Fprintf(w, `<h4>%s</h4>`, html.EscapeString(jt("house_may")))
	for _, k := range house.Kinds {
		if !k.Careful {
			box("kind", k.Name, jt("house_"+k.Name), house.Allowed(k.Name))
		}
	}
	fmt.Fprintf(w, `<h4>%s</h4><p class="note">%s</p>`, html.EscapeString(jt("house_careful")), html.EscapeString(jt("house_careful_note")))
	for _, k := range house.Kinds {
		if k.Careful {
			box("kind", k.Name, jt("house_"+k.Name), house.Allowed(k.Name))
		}
	}
	if rooms := house.Rooms(); len(rooms) > 0 {
		at := house.Room()
		fmt.Fprintf(w, `<label for="hroom">%s</label><select id="hroom" name="room"><option value="">%s</option>`,
			html.EscapeString(jt("house_room")), html.EscapeString(jt("house_room_auto")))
		for _, r := range rooms {
			on := ""
			if r == at {
				on = " selected"
			}
			fmt.Fprintf(w, `<option%s>%s</option>`, on, html.EscapeString(r))
		}
		fmt.Fprint(w, `</select>`)
	}
	things := house.Things()
	for _, id := range h.Never {
		if !slices.ContainsFunc(things, func(t house.Thing) bool { return t.ID == id }) {
			things = append(things, house.Thing{ID: id, Name: id})
		}
	}
	if len(things) > 0 {
		fmt.Fprintf(w, `<details><summary>%s</summary><p class="note">%s</p>`, html.EscapeString(fmt.Sprintf(jt("house_never"), len(h.Never))), html.EscapeString(jt("house_never_note")))
		for _, t := range things {
			label := t.Name
			if t.Room != "" && !strings.Contains(t.Name, t.Room) {
				label += " · " + t.Room
			}
			box("never", t.ID, label, slices.Contains(h.Never, t.ID))
		}
		fmt.Fprint(w, `</details>`)
	}
	fmt.Fprintf(w, `<p><button type="submit">%s</button></p></form>`, tr("web_save"))
	sectionClose(w)
}

// justHouseSummary is what the shut card says: whether doors are among it, which is what somebody looks for.
func justHouseSummary() string {
	switch {
	case !hass.Get().Ready():
		return jt("off")
	case house.Allowed("security"):
		return jt("house_with_doors")
	}
	return jt("house_without_doors")
}

func saveJustHouse(r *http.Request) string {
	if err := r.ParseForm(); err != nil {
		return fmt.Sprintf(jt("not_saved"), err)
	}
	var never []string
	for _, id := range r.PostForm["never"] {
		if domain, name, ok := strings.Cut(id, "."); ok && domain != "" && name != "" && len(id) < 256 {
			never = append(never, id)
		}
	}
	if err := house.SetAllowed(r.PostForm["kind"], never); err != nil {
		return fmt.Sprintf(jt("not_saved"), err)
	}
	if room := strings.TrimSpace(r.PostFormValue("room")); room == "" || slices.Contains(house.Rooms(), room) {
		if err := config.Set().House().Room(room); err != nil {
			return fmt.Sprintf(jt("not_saved"), err)
		}
	}
	slog.Info("setup page: what voice may do in the house set", "kinds", len(r.PostForm["kind"]), "never", len(never))
	return ""
}
