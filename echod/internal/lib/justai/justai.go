// Package justai pairs a device with a JustAI server: the device shows a code, its owner enters it in
// JustAI, and the device collects a token for the realtime voice connection (lib/realtime).
package justai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Model is what this device calls itself in JustAI. It is a variable so a build can name its own.
var Model = "Echo Show"

const (
	realtimePath = "/api/v1/devices/realtime"
	pairingPath  = "/api/v1/devices/pairing"
	tokenPath    = "/api/v1/devices/pairing/token"
	maxAnswer    = 64 << 10
)

var (
	ErrAddress = errors.New("justai: not a secure address")
	ErrExpired = errors.New("justai: the code has expired")
)

// Insecure takes http:// addresses, for cmd/justai-sim and tests.
var Insecure = false

// Address is the server's address as typed ("justai.example.com"), made whole. Any path is dropped.
func Address(typed string) (string, error) {
	typed = strings.TrimSpace(typed)
	if !strings.Contains(typed, "://") {
		typed = "https://" + typed
	}
	u, err := url.Parse(typed)
	if err != nil || u.Host == "" || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && !(Insecure && u.Scheme == "http")) {
		return "", ErrAddress
	}
	return u.Scheme + "://" + u.Host, nil
}

// Realtime is the voice connection's address at a server.
func Realtime(server string) string {
	return "ws" + strings.TrimPrefix(server, "http") + realtimePath
}

// Server is the server a voice connection's address belongs to, for showing it.
func Server(realtime string) string {
	u, err := url.Parse(realtime)
	if err != nil {
		return ""
	}
	return u.Host
}

// Pairing is a pairing under way.
type Pairing struct {
	Code    string // shown to the owner
	Expires time.Time

	server   string
	secret   string
	interval time.Duration
}

var client = &http.Client{
	Timeout: 15 * time.Second,
	// The code and the token stay with the server that was typed in.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Start asks a server (as Address made it) for a code.
func Start(ctx context.Context, server, software string) (*Pairing, error) {
	var a struct {
		DeviceCode string `json:"deviceCode"`
		UserCode   string `json:"userCode"`
		ExpiresIn  int    `json:"expiresIn"`
		Interval   int    `json:"interval"`
		Message    string `json:"message"` // why not
	}
	status, err := post(ctx, server+pairingPath, map[string]string{"model": Model, "softwareVersion": software}, &a)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK && status != http.StatusCreated || a.DeviceCode == "" || a.UserCode == "" {
		if a.Message != "" && len(a.Message) <= 300 {
			return nil, errors.New("justai: " + a.Message)
		}
		return nil, fmt.Errorf("justai: the server answered %d", status)
	}
	return &Pairing{
		Code: a.UserCode, Expires: time.Now().Add(time.Duration(a.ExpiresIn) * time.Second),
		server: server, secret: a.DeviceCode, interval: time.Duration(max(a.Interval, 1)) * time.Second,
	}, nil
}

// Wait is the token, once the owner has entered the code. A server out of reach for a moment is asked again.
func (p *Pairing) Wait(ctx context.Context) (token string, err error) {
	ctx, cancel := context.WithDeadline(ctx, p.Expires)
	defer cancel()
	tick := time.NewTicker(p.interval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return "", ErrExpired
			}
			return "", ctx.Err()
		case <-tick.C:
		}
		var a struct {
			Token string `json:"token"`
		}
		status, err := post(ctx, p.server+tokenPath, map[string]string{"deviceCode": p.secret}, &a)
		switch {
		case err != nil:
		case status == http.StatusOK && a.Token != "":
			return a.Token, nil
		case status == http.StatusGone:
			return "", ErrExpired
		}
	}
}

func post(ctx context.Context, addr string, body, answer any) (int, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, addr, bytes.NewReader(b))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return 0, err
	}
	_ = json.Unmarshal(raw, answer) // an answer that is not JSON is told by its status
	return resp.StatusCode, nil
}
