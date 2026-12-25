# JustAI on an Echo

This repository turns an Echo Show running TECHO5 (used on an Echo Show 8, 2nd gen) into a voice device for a JustAI server. It is TECHO5 with a
JustAI connection. The server side (pairing, settings, answers) is part of JustAI and knows nothing about
Echos; the protocol is described there in `docs/development/voice-devices.md`.

TECHO5 is MIT licensed, see [LICENSE](LICENSE) and [NOTICE](NOTICE). Both stay in place.

## What is different from TECHO5

- **JustAI card** on the setup page (Voice): type the server's address, enter the code in JustAI under
  Profile, Voice devices. JustAI then answers every wake word.
- **Wake word checked twice.** The recording of the wake word goes along with the request, and JustAI
  turns it down if it does not hear the word. The device then goes back to waiting without an answer. The
  threshold on the device is raised from 0.85 to 0.90 as well, for "Hey Justy" lowered to 0.80.
- **"Hey Justy"** comes in the program (`lib/wake/justy.go`), so an update over the air brings it too. "Justy" alone
  woke the device 46 times an hour of talk in tests and is not offered.
- **No listening after an answer** unless it is turned on for the device in JustAI, or the answer ends with a
  question: that is listened for, 8 seconds.
- **"Alexa, stopp"** ends the turn without a word. In the first second and a half of an answer the wake word is
  ignored, and a pause of 0.9 seconds, not 0.6, ends what is said.
- **A screen of its own** once the device is paired: clock, date and weather beside the orb or Justy, a page
  for the conversation, one for a ringing timer or alarm, and one page of settings (swipe down from the top
  edge). TECHO5's drawer, dashboards and clock styles are not part of it. What needs an answer, such as a
  call or letting a browser in, still uses TECHO5's pages in JustAI's colors. `"just_ui": {"off": true}` in
  the settings file brings TECHO5's own screen back.
- **Orb or Justy** under Settings, Figure. Justy wears the same outfits as in JustAI on the same days.
- **Justy has a life of his own** between turns (`lib/justui/life.go`): he gets tired after 4 minutes and sleeps
  after 6, sooner in a dark room, and all the time by night or with the microphone off. A touch, the light going
  on or somebody coming wakes him, a noise has him open one eye. He is glad about an answer, dances to music,
  cannot wait for a timer's last ten seconds, worries without Wi-Fi, shivers in frost, and likes to be stroked
  (a finger across him).
- **Somebody coming** is seen by the camera, off until switched on under Settings. Pictures are compared on the
  device as 32 by 24 dots, a couple of times a second; none is kept or sent. The mute button stops it.
- **The light sensor of the Show 8 (2nd gen)** works on Amazon's kernel too, and with it automatic brightness.
- **Releases of its own**, signed with JustAI's key and installed over the air like TECHO5's
  ([docs/releasing.md](docs/releasing.md)). TECHO5's would replace this firmware and are not taken. Its add-on
  catalog still is, by TECHO5's key.

- **Music by voice**: next, back, pause, on, and what is playing, for AirPlay, Music Assistant and radio.
- **Recipes stay on the screen** (`feature/recipe`, `lib/justui/recipe.go`): JustAI puts one up with its ingredients
  and steps. "Weiter", "zurück", a swipe or the buttons turn its pages, a step that takes a while offers its
  timer, and the page stays while somebody talks to JustAI. It is put away by "Fertig", or after three hours
  untouched.

- **Music and timers** take the clock's place while they last (`lib/justui/now.go`, `feature/display/just_now.go`): what
  began last is large, unless it was put away. By night music stays small.
- **The weather** has a page of its own, for here or for a place somebody asks about.
- **Pictures with an answer** (`feature/picture`, `lib/wiki`) come from Wikipedia, those under a free license only. What
  is asked for there is the name of the thing the answer is about, from the device itself; nothing else is sent.
- **Justy dresses for what goes on** (`lib/justui/props.go`): umbrella, sunglasses, chef's hat, headphones, egg timer, and
  a cake when the calendar has a birthday today. He nods when something worked and shakes his head when it did not,
  looks to where a finger was, and now and then waves, yawns, sneezes or looks about.

- **The house by voice** (`feature/house`, `feature/assistant/house.go`): straight to Home Assistant, not through its
  MCP server. The model is given the rooms and what is in them, so a light takes one call. What is allowed is kept
  in `house` in the settings and set on the setup page only.
- **Lists and calendar** (`feature/home/justlists.go`, `feature/assistant/lists.go`, `lib/justui/pages.go`): all of Home
  Assistant's unless some are chosen on the setup page. The page that is up is `feature/page`'s.
- **Reminders** set in JustAI are said here (`feature/justlink`): kept on the device as they come, so they are on time
  without the server, said again after 3, 13 and 43 minutes, and gone everywhere once dealt with anywhere.
- **JustAI's voice** says what the device says by itself: reminders, an alarm's words, announcements. Home Assistant's
  is what it falls back to.
- **A look at the day** (`feature/assistant/briefing.go`), asked for or after the alarm. The device asks JustAI for it
  with a turn nobody spoke (`voice.Ask`).
- **Announcements** to the other devices of the house, in JustAI's voice, over TECHO5's own.

Timers, alarms, volume and radio remain on the device; JustAI's model calls them as tools.

## The server's proxy

The conversation runs over a WebSocket (`/api/v1/devices/realtime`). Every reverse proxy between the device
and JustAI has to pass it on: one of your own (in Nginx Proxy Manager, "Websockets Support" of the proxy host)
and JustAI's `edge` container, which does since the version that brought voice devices. An `edge` built from
an older commit does not, even with a newer backend behind it. Then pairing works, but every request fails,
with `justai answered 400 Bad Request` in the device's log.

## Install it

See the [README](README.md).

## Try a change on a device

This runs the new program until the next restart and installs
nothing; `techo5` is `echod` on an Echo without a screen, which needs its own build tags
(`tools/justai/release.py`):

```sh
cd echod
GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0 go build -o ../bin/echod-arm ./cmd/echod
scp -O ../bin/echod-arm root@$DEVICE:/run/echod-justui
ssh root@$DEVICE 'chmod +x /run/echod-justui && mount --bind /run/echod-justui /usr/local/bin/techo5 && killall techo5'
```

Restart the device to go back. The settings file stays; a JustAI connection made meanwhile shows as an
unknown provider in TECHO5 and is not used.

## Try it without a device

`justai-sim` is a voice device for the Mac, with the same client code:

```sh
cd echod
go run ./cmd/justai-sim -server https://justai.example.com -pair
go run ./cmd/justai-sim -server https://justai.example.com "Wie wird das Wetter morgen?"
# Something else in place of the wake word, which should be turned down:
go run ./cmd/justai-sim -server https://justai.example.com -wake "Okay Nabu" -said "Ich war gestern im Kino" "und dann?"
```

## Take over changes from TECHO5

```sh
git fetch upstream
git merge upstream/main
```

JustAI's own code is in files of its own where possible: `echod/internal/lib/justai`,
`echod/internal/lib/justui` (the screen, which also draws on a Mac: `JUSTUI_SHOTS=/some/folder go test
./internal/lib/justui`), `feature/display/just.go`, `feature/voice/justai.go`, `feature/setup/justai.go`,
`cmd/justai-sim`, `cmd/wakecheck` and `tools/justai`. Features of TECHO5 that are not
wanted are switched off, not deleted, so merges stay small.
