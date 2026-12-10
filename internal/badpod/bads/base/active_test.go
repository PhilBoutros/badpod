package base

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PhilBoutros/badpod/internal/badpod/events"
	"github.com/PhilBoutros/badpod/internal/badpod/ranges"
)

// fakeActive records the order of BeBad, BeGood and Active calls.
type fakeActive struct {
	TimedBad
	mu        sync.Mutex
	calls     []string
	verifyErr error
}

func (f *fakeActive) Go()           { f.TimedBad.Go(f) }
func (f *fakeActive) Verify() error { return f.verifyErr }
func (f *fakeActive) BeBad()        { f.record("bad") }
func (f *fakeActive) BeGood()       { f.record("good") }
func (f *fakeActive) Active(on bool) {
	f.record(fmt.Sprintf("active:%v", on))
}

func (f *fakeActive) record(c string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, c)
}

func (f *fakeActive) log() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.calls, " ")
}

// waitLog waits until the call log is exactly want, or fails after 2s.
func (f *fakeActive) waitLog(t *testing.T, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if f.log() == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("calls: %q, want %q", f.log(), want)
}

func newActive() *fakeActive {
	f := &fakeActive{TimedBad: NewTimedBad("fake", "Fake")}
	go f.Go()
	return f
}

func TestActiveFollowsEnableAndDisable(t *testing.T) {
	f := newActive()
	idle := TimedBehavior{Chance: 1, Interval: time.Hour, Duration: ranges.Of(time.Second)}

	f.ch <- timedUpdate{behavior: idle}
	f.waitLog(t, "active:true")

	// A new accepted config while active: told again, to pick it up.
	f.ch <- timedUpdate{behavior: idle}
	f.waitLog(t, "active:true active:true")

	f.ch <- timedUpdate{behavior: TimedBehavior{}} // chance 0
	f.waitLog(t, "active:true active:true active:false")

	// Off and still off: nothing to tell.
	f.ch <- timedUpdate{behavior: TimedBehavior{}}
	time.Sleep(50 * time.Millisecond)
	f.waitLog(t, "active:true active:true active:false")
}

func TestActiveStopsWhenMisconfigured(t *testing.T) {
	f := newActive()
	f.ch <- timedUpdate{behavior: TimedBehavior{Chance: 1, Interval: time.Hour, Duration: ranges.Of(time.Second)}}
	f.waitLog(t, "active:true")
	f.ch <- timedUpdate{err: errors.New(`"chance" must be between 0 and 100, got 150`)}
	f.waitLog(t, "active:true active:false")
}

func TestActiveFalseComesAfterTheLastSpellAtBadLimit(t *testing.T) {
	// The hit that reaches badLimit starts the last spell; it must run to
	// its end before Active(false).
	f := newActive()
	f.ch <- timedUpdate{behavior: TimedBehavior{Chance: 100, Interval: 10 * time.Millisecond,
		Duration: ranges.Of(100 * time.Millisecond), BadLimit: 1}}
	f.waitLog(t, "active:true bad good active:false")
	if s, _ := f.Status(); s.State != events.StateDone {
		t.Fatalf("state %s, want done", s.State)
	}
}

func TestActiveFalseComesAfterTheLastSpellAtChanceLimit(t *testing.T) {
	f := newActive()
	f.ch <- timedUpdate{behavior: TimedBehavior{Chance: 100, Interval: 10 * time.Millisecond,
		Duration: ranges.Of(100 * time.Millisecond), ChanceLimit: 1}}
	f.waitLog(t, "active:true bad good active:false")
}

func TestActiveFalseWaitsForTheSpellWhenChanceGoesToZero(t *testing.T) {
	f := newActive()
	f.ch <- timedUpdate{behavior: TimedBehavior{Chance: 100, Interval: 10 * time.Millisecond, Duration: ranges.Of(200 * time.Millisecond)}}
	f.waitLog(t, "active:true bad")
	f.ch <- timedUpdate{behavior: TimedBehavior{}} // chance 0 during the spell
	f.waitLog(t, "active:true bad good active:false")
}

func TestActiveFalseComesAfterBeGoodWhenMisconfiguredWhileBad(t *testing.T) {
	f := newActive()
	f.ch <- timedUpdate{behavior: TimedBehavior{Chance: 100, Interval: 10 * time.Millisecond, Duration: ranges.Of(time.Hour)}}
	f.waitLog(t, "active:true bad")
	f.ch <- timedUpdate{err: errors.New("bad settings")}
	f.waitLog(t, "active:true bad good active:false")
}

func TestActiveNotCalledForBadsWithoutIt(t *testing.T) {
	// fakeTimed has no Active; it must run as before.
	f := newTimed()
	f.ch <- timedUpdate{behavior: TimedBehavior{Chance: 100, Interval: 10 * time.Millisecond,
		Duration: ranges.Of(20 * time.Millisecond), BadLimit: 1}}
	waitFor(t, f, "done", func(s events.BadInfo, _ bool) bool { return s.State == events.StateDone })
}
