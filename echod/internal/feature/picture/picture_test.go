package picture

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestThePictureOfTheLastQuestion(t *testing.T) {
	was := find
	defer func() { find = was }()
	slow := make(chan struct{})
	find = func(_ context.Context, _, name string) (*Picture, error) {
		switch name {
		case "slow":
			<-slow
		case "none":
			return nil, errors.New("none")
		}
		return &Picture{Name: name}, nil
	}
	wait := func(want string) {
		t.Helper()
		for range 200 {
			if p, ok := Now(); ok && p.Name == want {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("no picture of %s", want)
	}
	Ask("de", "slow")
	Ask("de", "quick")
	wait("quick")
	close(slow)
	time.Sleep(20 * time.Millisecond)
	wait("quick")
	Ask("de", "none")
	time.Sleep(20 * time.Millisecond)
	if p, ok := Now(); ok {
		t.Errorf("still there: %s", p.Name)
	}
	Ask("de", "again")
	wait("again")
	Clear()
	if _, ok := Now(); ok {
		t.Error("cleared, it is still there")
	}
}
