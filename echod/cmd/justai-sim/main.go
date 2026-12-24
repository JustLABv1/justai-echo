// justai-sim is a voice device without the device: it pairs with a JustAI server and asks it things, over
// the same client code the daemon uses. Text is spoken by macOS's say, or a recording is sent.
//
//	go run ./cmd/justai-sim -server https://justai.example.com -pair
//	go run ./cmd/justai-sim -server https://justai.example.com "Wie wird das Wetter morgen?"
//	go run ./cmd/justai-sim -server ... -wake "Okay Nabu" -said "Ich war gestern im Kino" "und dann?"
//
// The last one says something else in place of the wake word, which JustAI should turn down.
package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/lib/justai"
	"github.com/HuskerMinion/techo5/echod/internal/lib/realtime"
)

func main() {
	justai.Model = "Simulator"
	server := flag.String("server", "http://localhost:8080", "JustAI's address")
	pair := flag.Bool("pair", false, "pair first, and keep the token")
	tokenFile := flag.String("token-file", defaultTokenFile(), "where the token is kept")
	wake := flag.String("wake", "", "wake word to send ahead for checking")
	said := flag.String("said", "", "what is said in place of the wake word, to see it turned down")
	voice := flag.String("voice", "", "macOS voice for say, such as Anna")
	wav := flag.String("wav", "", "send this 16 kHz mono 16-bit WAV in place of spoken text")
	quiet := flag.Bool("quiet", false, "do not play the answer")
	flag.Parse()
	if err := run(*server, *pair, *tokenFile, *wake, *said, *voice, *wav, *quiet, strings.Join(flag.Args(), " ")); err != nil {
		fmt.Fprintln(os.Stderr, "justai-sim:", err)
		os.Exit(1)
	}
}

func defaultTokenFile() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "justai-sim.token"
	}
	return filepath.Join(dir, "justai-sim.token")
}

func run(typed string, pair bool, tokenFile, wake, said, voice, wav string, quiet bool, text string) error {
	// Plain http only for a server on this machine.
	if strings.HasPrefix(typed, "http://localhost") || strings.HasPrefix(typed, "http://127.0.0.1") {
		justai.Insecure, realtime.Insecure, realtime.InsecureKey = true, true, true
	}
	server, err := justai.Address(typed)
	if err != nil {
		return err
	}
	ctx := context.Background()
	if pair {
		p, err := justai.Start(ctx, server, "sim")
		if err != nil {
			return err
		}
		fmt.Printf("Enter %s in JustAI under Profile, Voice devices.\n", p.Code)
		token, err := p.Wait(ctx)
		if err != nil {
			return err
		}
		if err := os.WriteFile(tokenFile, []byte(token), 0o600); err != nil {
			return err
		}
		fmt.Println("Paired.")
	}
	if text == "" && wav == "" {
		return nil
	}
	token, err := os.ReadFile(tokenFile)
	if err != nil {
		return fmt.Errorf("no token, run with -pair first: %w", err)
	}

	dir, err := os.MkdirTemp("", "justai-sim")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	c := realtime.Config{
		Provider: realtime.JustAI, Key: strings.TrimSpace(string(token)), Endpoint: justai.Realtime(server),
		DeviceModel: justai.Model, Software: "sim",
	}
	if wake != "" {
		if said == "" {
			said = wake
		}
		pcm, err := say(dir, voice, said)
		if err != nil {
			return err
		}
		c.WakePhrase, c.WakeAudio = wake, func() []int16 { return pcm[max(len(pcm)-2*16000, 0):] }
	}
	var pcm []int16
	if wav != "" {
		pcm, err = readWAV(wav)
	} else {
		pcm, err = say(dir, voice, text)
	}
	if err != nil {
		return err
	}

	s, err := realtime.Dial(ctx, c)
	if err != nil {
		return err
	}
	defer s.Close()
	// As fast as it was said, as a device sends it.
	go func() {
		const frame = 16000 / 50
		for i := 0; i < len(pcm); i += frame {
			if s.Audio(pcm[i:min(i+frame, len(pcm))]) != nil {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		_ = s.EndOfSpeech()
	}()
	return listen(s, dir, time.Now().Add(time.Duration(len(pcm))*time.Second/16000), quiet)
}

func listen(s *realtime.Session, dir string, spoken time.Time, quiet bool) error {
	var answer []int16
	limit := time.After(2 * time.Minute)
	for {
		select {
		case <-limit:
			return errors.New("no answer within two minutes")
		case e, ok := <-s.Events():
			if !ok {
				return errors.New("the connection closed")
			}
			switch e.Kind {
			case realtime.Heard:
				fmt.Println("You:   ", e.Text)
			case realtime.Audio:
				if answer == nil {
					fmt.Printf("(speech after %.1f s)\n", time.Since(spoken).Seconds())
				}
				answer = append(answer, e.PCM...)
			case realtime.Said:
				fmt.Println("JustAI:", e.Text)
			case realtime.Rejected:
				fmt.Println("Turned down: that was not the wake word.")
				return nil
			case realtime.Empty:
				fmt.Println("Nothing was heard.")
				return nil
			case realtime.Failed:
				return e.Err
			case realtime.Done, realtime.Interrupt:
				if quiet || len(answer) == 0 {
					return nil
				}
				out := filepath.Join(dir, "answer.wav")
				if err := os.WriteFile(out, wavOf(answer, 24000), 0o600); err != nil {
					return err
				}
				return exec.Command("afplay", out).Run()
			}
		}
	}
}

func say(dir, voice, text string) ([]int16, error) {
	out := filepath.Join(dir, "say.wav")
	args := []string{"-o", out, "--file-format=WAVE", "--data-format=LEI16@16000"}
	if voice != "" {
		args = append(args, "-v", voice)
	}
	if b, err := exec.Command("say", append(args, "--", text)...).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("say: %w: %s", err, b)
	}
	return readWAV(out)
}

func readWAV(path string) ([]int16, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return nil, fmt.Errorf("%s is not a WAV file", path)
	}
	good := false
	for at := 12; at+8 <= len(b); {
		size := int(binary.LittleEndian.Uint32(b[at+4:]))
		body := b[at+8 : min(at+8+size, len(b))]
		switch string(b[at : at+4]) {
		case "fmt ":
			good = len(body) >= 16 && binary.LittleEndian.Uint16(body[2:]) == 1 &&
				binary.LittleEndian.Uint32(body[4:]) == 16000 && binary.LittleEndian.Uint16(body[14:]) == 16
		case "data":
			if !good {
				return nil, fmt.Errorf("%s is not 16 kHz mono 16-bit", path)
			}
			pcm := make([]int16, len(body)/2)
			return pcm, binary.Read(bytes.NewReader(body[:len(pcm)*2]), binary.LittleEndian, pcm)
		}
		at += 8 + size + size%2
	}
	return nil, fmt.Errorf("%s holds no audio", path)
}

func wavOf(pcm []int16, rate int) []byte {
	var b bytes.Buffer
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, uint32(36+2*len(pcm)))
	b.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(rate), uint32(2 * rate), uint16(2), uint16(16)} {
		_ = binary.Write(&b, binary.LittleEndian, v)
	}
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, uint32(2*len(pcm)))
	_ = binary.Write(&b, binary.LittleEndian, pcm)
	return b.Bytes()
}
