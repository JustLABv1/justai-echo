package justai

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// What a paired device asks its server for besides the voice connection: its owner's reminders, and words
// made into speech in JustAI's voice.

// ErrNotOffered is a server too old for what was asked.
var ErrNotOffered = errors.New("justai: the server does not offer this")

// SpeechRate is the rate of Speech's samples.
const SpeechRate = 24000

const (
	remindersPath = "/api/v1/devices/reminders"
	speechPath    = "/api/v1/devices/speech"
	maxSpeech     = 4 << 20 // a minute and a half
)

// API is a server a device is paired with.
type API struct {
	base, token string
}

// On is the server a voice connection's address belongs to, with the device's token for it.
func On(realtime, token string) API {
	u, err := url.Parse(realtime)
	if err != nil || u.Host == "" {
		return API{}
	}
	scheme := "https"
	if (u.Scheme == "ws" || u.Scheme == "http") && Insecure {
		scheme = "http"
	}
	return API{base: scheme + "://" + u.Host, token: token}
}

// Reminder is one of the owner's reminders that is coming up, or is due and not dealt with.
type Reminder struct {
	ID      string    `json:"id"`
	Message string    `json:"message"`
	DueAt   time.Time `json:"dueAt"`
}

// Reminders are the owner's reminders and their version. Given the version the device has, the server
// answers once there is another, or after most of a minute.
func (a API) Reminders(ctx context.Context, version string) ([]Reminder, string, error) {
	var out struct {
		Version   string     `json:"version"`
		Reminders []Reminder `json:"reminders"`
	}
	ctx, cancel := context.WithTimeout(ctx, 75*time.Second)
	defer cancel()
	resp, err := a.do(ctx, http.MethodGet, remindersPath+"?version="+url.QueryEscape(version), nil)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return nil, "", err
	}
	return out.Reminders, out.Version, nil
}

// Done says a reminder has been dealt with.
func (a API) Done(ctx context.Context, id string) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	resp, err := a.do(ctx, http.MethodPost, remindersPath+"/"+url.PathEscape(id)+"/done", nil)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

// Speech is text said in JustAI's voice, mono at SpeechRate.
func (a API) Speech(ctx context.Context, text string) ([]int16, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	body, err := json.Marshal(map[string]string{"text": text})
	if err != nil {
		return nil, err
	}
	resp, err := a.do(ctx, http.MethodPost, speechPath, body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if t := resp.Header.Get("Content-Type"); !strings.HasPrefix(t, "audio/pcm") {
		return nil, fmt.Errorf("justai: speech came as %q", t)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxSpeech))
	if err != nil {
		return nil, err
	}
	if len(raw) < SpeechRate/10 {
		return nil, errors.New("justai: no speech came")
	}
	pcm := make([]int16, len(raw)/2)
	for i := range pcm {
		pcm[i] = int16(binary.LittleEndian.Uint16(raw[2*i:]))
	}
	return pcm, nil
}

// patient has no time limit of its own: a request for reminders is held open. The token stays with the
// server it is for.
var patient = &http.Client{CheckRedirect: client.CheckRedirect}

func (a API) do(ctx context.Context, method, path string, body []byte) (*http.Response, error) {
	if a.base == "" || a.token == "" {
		return nil, errors.New("justai: not paired")
	}
	req, err := http.NewRequestWithContext(ctx, method, a.base+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+a.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := patient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
			return nil, ErrNotOffered
		}
		return nil, fmt.Errorf("justai: the server answered %d", resp.StatusCode)
	}
	return resp, nil
}
