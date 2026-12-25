# JustAI for Echo

Turns an unlocked Amazon Echo into a voice device for your own [JustAI](https://github.com/JustLABv1/justai):
say the wake word, ask, get a spoken answer. Lights and devices, timers, alarms, reminders, lists, appointments,
music, radio and recipes work by voice, and an Echo Show shows JustAI's orb or Justy.

It is based on [TECHO5](https://github.com/HuskerMinion/techo5) by HuskerMinion, which replaces Amazon's
software on the Echo. TECHO5 brings the kernel, the drivers and most of what the device can do; this project
adds JustAI. Not made or endorsed by Amazon.

## Which Echos

| Echo | Screen | JustAI tried on it |
| --- | --- | --- |
| Echo Show 8, 2nd gen | yes | yes |
| Echo Show 5, 1st and 2nd gen | yes | not yet |
| Echo Show 8, 1st gen | yes | not yet |
| Echo Spot, 1st gen | yes, with TECHO5's pages | not yet |
| Echo Dot, 2nd, 3rd, 4th and 5th gen; Echo 2nd and 4th gen; Echo Input; Echo Pop | no | not yet |

"Not yet" means the release is built for it from the system TECHO5 publishes for that Echo, and nobody has
reported how JustAI does there. If it does not start, the Echo goes back to what it ran before (see
[If something goes wrong](#if-something-goes-wrong)). Please open an issue with what you saw, good or bad.

The Echo Dot 4th gen works on TECHO5's Linux 4.9 system only, not on 6.18.

### Without a screen

The Echo listens, answers, plays music, and keeps timers and alarms the same way. The light ring shows what it is
doing. Recipes are read out a step at a time: "weiter" goes on. Everything that is set on the screen of a Show is
on the Echo's setup page, which opens in a browser.

## Install

You need a running JustAI with [voice devices](https://github.com/JustLABv1/justai/blob/main/docs/development/voice-devices.md),
and an Echo on your network.

### 1. TECHO5 on the Echo

Unlock the Echo and install TECHO5 as [its guide](https://github.com/HuskerMinion/techo5/blob/main/docs/getting-started.md)
says for your model. This is the part that needs a cable and patience, and that can go wrong: an Echo can be left
unusable. Pass `--ssh-key` with your public key to its installer where it has the option.

Skip this if the Echo runs TECHO5 already.

### 2. JustAI

With SSH on (TECHO5's **SSH** switch and `ssh_keys` action in Home Assistant, or `--ssh-key` above), run this on
your computer:

```sh
ssh root@<address of the Echo> 'wget -qO- https://github.com/JustLABv1/justai-echo/releases/latest/download/install.sh | sh'
```

It finds out which Echo it is on, fetches the release made for it, checks JustAI's signature, installs it beside
the system that is running, and restarts. That takes a few minutes. Settings and Wi-Fi stay.

To see first what it would do, end the command with `| sh -s -- --check'`.

### 3. Connect it to JustAI

Open the Echo's setup page (on a screen: swipe down from the top edge, **Setup page**, then type the address shown into
a browser and tap the screen to let it in), choose **Voice**, then **JustAI**, and type the address of your JustAI. The code it
shows goes into JustAI under **Profile, Voice devices**. That is all: the Echo now answers with JustAI.

### 4. Your home (optional)

Sign the Echo in to Home Assistant on its setup page under **Network**. Then these work by voice:

- **Lights and devices**: "Mach das Licht im Wohnzimmer aus", "Heizung auf 21 Grad", "Ist das Fenster im Bad offen?".
  Under **Voice, Your home** you choose what is allowed. Unlocking doors, opening garages and gates, turning an
  alarm off, and scripts are not, until you tick them there. Voice cannot change that.
- **Lists and appointments**: "Setz Milch auf die Einkaufsliste", "Was steht morgen an?", "Trag Zahnarzt am Freitag um
  halb drei ein". On a screen, swipe left on the clock for your lists and appointments, right to go back, and tap
  what is done.

### What to try

| Say | What happens |
| --- | --- |
| "Erinner mich um sechs an die Wäsche" | JustAI says it at six and shows it until somebody says "erledigt" |
| "Guten Morgen" | Weather, appointments, reminders and news. Also by itself after the alarm: **Voice, Look at the day** |
| "Schick mir das aufs Handy" | The answer is in your JustAI notifications, to read on |
| "Ich bin Anna, merk dir meine Stimme" | JustAI knows who asks, and keeps a chat for each |
| "Sag allen, das Essen ist fertig" | The other Echos say it. They need the same house word, on their setup pages |
| "Wie mache ich Pfannkuchen?" | The recipe stays on the screen; its ingredients go on the shopping list with one tap |
| "Wie wird das Wetter?" | The next hours and days on the screen. Also a tap on the date, or for "in Rom" |
| "Was ist ein Axolotl?" | The answer beside a picture of it, from Wikipedia |
| "Spiel Musik", "Timer auf zehn Minuten" | The song with its cover and what comes next, or the timer, large on the screen. **Clock** or a swipe to the right puts it away, a tap on it below the clock brings it back |

Reminders, voices and "aufs Handy" need a JustAI that has the switch **Speak reminders** in the settings of a voice
device.

The wake word is chosen on the setup page or under Settings on the screen. **Hey Justy** is one of them.

## Updates

New releases come over the air. Once an Echo is connected to JustAI it installs them by itself between 2 and 5 in
the morning, when nothing is playing or ringing. You can also:

- install one at once: on a screen under Settings in the last row, on the setup page under **System, Updates**, or
  on Home Assistant's update card
- turn the automatic installs off on the setup page or in Home Assistant

An Echo installs only what is signed with JustAI's key. TECHO5's releases do not install over JustAI.

## If something goes wrong

Most Echos keep two systems. A new one is on trial for three starts; if it does not settle, the Echo
starts the one before it again without being asked. To go back yourself, press **Roll back** in Home Assistant or
run `ssh root@<address> '/usr/local/sbin/slotctl rollback && reboot'`. Straight after the first install that brings TECHO5 back.

Some Echos without a screen have room for one system only. There the old one is replaced, and going back means
installing TECHO5 again with its installer.

## More

- [JUSTAI.md](JUSTAI.md): what is different from TECHO5, trying it without a device, taking over TECHO5's changes
- [docs/releasing.md](docs/releasing.md): making a release
- [README.techo5.md](README.techo5.md): TECHO5's own README

TECHO5 is MIT licensed: [LICENSE](LICENSE), [NOTICE](NOTICE). The wake word file "Hey Justy" is for
non-commercial use only ([its license](echod/internal/lib/wake/own/LICENSE)). Justy and the JustAI name belong to JustLAB. The systems in the
releases hold programs and kernels under other licenses, the GPL among them; their source is in the
[`sources-…` releases](https://github.com/JustLABv1/justai-echo/releases).
