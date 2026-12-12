package base

import (
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PhilBoutros/badpod/internal/badpod/events"
	"github.com/PhilBoutros/badpod/internal/badpod/ranges"
)

// Fakes for each kind. BeBad/BeGood just count calls; verifyErr makes
// Verify fail.

type fakeTimed struct {
	TimedBad
	bad, good atomic.Int32
	verifyErr error
}

func (f *fakeTimed) Go()           { f.TimedBad.Go(f) }
func (f *fakeTimed) Verify() error { return f.verifyErr }
func (f *fakeTimed) BeBad()        { f.bad.Add(1) }
func (f *fakeTimed) BeGood()       { f.good.Add(1) }

type fakeOneShot struct {
	OneShotBad
	fired atomic.Int32
}

func (f *fakeOneShot) Go()           { f.OneShotBad.Go(f) }
func (f *fakeOneShot) Verify() error { return nil }
func (f *fakeOneShot) BeBad()        { f.fired.Add(1) }

type fakeStartup struct {
	StartupBad
	bad, good atomic.Int32
}

func (f *fakeStartup) Go()           { f.StartupBad.Go(f) }
func (f *fakeStartup) Verify() error { return nil }
func (f *fakeStartup) BeBad()        { f.bad.Add(1) }
func (f *fakeStartup) BeGood()       { f.good.Add(1) }

// fakeStartupCrash has no BeGood, like startupCrash.
type fakeStartupCrash struct {
	StartupBad
	fired atomic.Int32
}

func (f *fakeStartupCrash) Go()           { f.StartupBad.Go(f) }
func (f *fakeStartupCrash) Verify() error { return nil }
func (f *fakeStartupCrash) BeBad()        { f.fired.Add(1) }

// waitFor polls a bad's status until ok returns true, or fails after 2s.
func waitFor(t *testing.T, ba BadActor, what string, ok func(s events.BadInfo, listed bool) bool) events.BadInfo {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if s, listed := ba.Status(); ok(s, listed) {
			return s
		}
		time.Sleep(5 * time.Millisecond)
	}
	s, listed := ba.Status()
	t.Fatalf("timed out waiting for %s; last status %+v (listed=%v)", what, s, listed)
	return s
}

func newTimed() *fakeTimed {
	f := &fakeTimed{TimedBad: NewTimedBad("fake", "Fake")}
	go f.Go()
	return f
}

func TestTimedBadGoesIdleBadDone(t *testing.T) {
	f := newTimed()
	if _, listed := f.Status(); listed {
		t.Fatal("listed before any settings")
	}
	f.ch <- timedUpdate{behavior: TimedBehavior{
		Chance: 100, Interval: 10 * time.Millisecond, Duration: ranges.Of(50 * time.Millisecond),
		BadLimit: 1, Config: map[string]any{"exitcode": 3},
	}}

	s := waitFor(t, f, "bad", func(s events.BadInfo, listed bool) bool { return listed && s.State == events.StateBad })
	if s.Kind != events.KindTimed || s.LastStarted == nil || s.BadCount != 1 || s.Config["exitcode"] != 3 ||
		s.Interval != "10ms" || s.Duration != "50ms" || s.BadUntil == nil {
		t.Fatalf("unexpected bad status: %+v", s)
	}
	s = waitFor(t, f, "done", func(s events.BadInfo, _ bool) bool { return s.State == events.StateDone })
	if s.LastStopped == nil || f.bad.Load() != 1 || f.good.Load() != 1 {
		t.Fatalf("done: %+v, BeBad %d, BeGood %d", s, f.bad.Load(), f.good.Load())
	}
}

func TestTimedBadCountdownTimes(t *testing.T) {
	f := newTimed()

	// An hour-long interval: waiting, next chance about an hour away.
	f.ch <- timedUpdate{behavior: TimedBehavior{Chance: 100, Interval: time.Hour, Duration: ranges.Of(time.Second)}}
	s := waitFor(t, f, "waiting", func(s events.BadInfo, listed bool) bool { return listed && s.State == events.StateIdle })
	if s.NextChance == nil || s.BadUntil != nil {
		t.Fatalf("waiting bad: nextChance=%v badUntil=%v", s.NextChance, s.BadUntil)
	}
	if left := time.Until(*s.NextChance); left < 59*time.Minute || left > time.Hour {
		t.Fatalf("next chance in %v, want about 1h", left)
	}

	// Every 20ms tick hits and extends a 200ms bad, so badUntil keeps moving.
	f.ch <- timedUpdate{behavior: TimedBehavior{Chance: 100, Interval: 20 * time.Millisecond, Duration: ranges.Of(200 * time.Millisecond)}}
	first := waitFor(t, f, "bad", func(s events.BadInfo, _ bool) bool { return s.State == events.StateBad && s.BadUntil != nil })
	waitFor(t, f, "extended", func(s events.BadInfo, _ bool) bool {
		return s.State == events.StateBad && s.BadUntil != nil && s.BadUntil.After(first.BadUntil.Add(30*time.Millisecond))
	})
}

func TestOneShotBadFiresAndStopsAtLimit(t *testing.T) {
	f := &fakeOneShot{OneShotBad: NewOneShotBad("fake", "Fake")}
	go f.Go()
	f.ch <- oneShotUpdate{behavior: OneShotBehavior{Chance: 100, Interval: 10 * time.Millisecond, BadLimit: 3}}

	s := waitFor(t, f, "done", func(s events.BadInfo, _ bool) bool { return s.State == events.StateDone })
	// The status goes out before BeBad runs (BeBad may exit the process), so
	// the last call can land just after "done".
	for deadline := time.Now().Add(time.Second); f.fired.Load() < 3 && time.Now().Before(deadline); {
		time.Sleep(time.Millisecond)
	}
	if f.fired.Load() != 3 || s.BadCount != 3 || s.Kind != events.KindOneShot || s.LastStarted == nil {
		t.Fatalf("fired %d times, status %+v", f.fired.Load(), s)
	}
	if s.Duration != "" || s.BadUntil != nil || s.NextChance != nil {
		t.Fatalf("one-shot status has duration/badUntil/nextChance: %+v", s)
	}
}

func TestStartupBad(t *testing.T) {
	f := &fakeStartup{StartupBad: NewStartupBad("fake", "Fake")}
	go f.Go()
	f.ch <- startupUpdate{chance: 100, duration: ranges.Of(30 * time.Millisecond)}

	s := waitFor(t, f, "bad", func(s events.BadInfo, listed bool) bool { return listed && s.State == events.StateBad })
	if s.Kind != events.KindStartup || s.Duration != "30ms" || s.Interval != "" || s.BadUntil == nil {
		t.Fatalf("unexpected startup status: %+v", s)
	}
	waitFor(t, f, "done", func(s events.BadInfo, _ bool) bool { return s.State == events.StateDone && s.LastStopped != nil })
	// The status says done just before BeGood runs, so give it a moment.
	for deadline := time.Now().Add(time.Second); f.good.Load() == 0 && time.Now().Before(deadline); {
		time.Sleep(time.Millisecond)
	}
	if f.bad.Load() != 1 || f.good.Load() != 1 {
		t.Fatalf("BeBad %d, BeGood %d", f.bad.Load(), f.good.Load())
	}
}

func TestOneShotStartupBad(t *testing.T) {
	f := &fakeStartupCrash{StartupBad: NewOneShotStartupBad("fakeCrash", "Fake Crash")}
	go f.Go()
	f.ch <- startupUpdate{chance: 100}
	s := waitFor(t, f, "done", func(s events.BadInfo, _ bool) bool { return s.State == events.StateDone })
	if f.fired.Load() != 1 || s.Duration != "" || s.LastStarted == nil {
		t.Fatalf("fired %d, status %+v", f.fired.Load(), s)
	}
}

func TestMisconfiguredBadIsListedThenRecovers(t *testing.T) {
	f := newTimed()

	// Start being bad, then get a broken config: it stops being bad, is off
	// and is listed as misconfigured with the reason.
	f.ch <- timedUpdate{behavior: TimedBehavior{Chance: 100, Interval: 10 * time.Millisecond, Duration: ranges.Of(time.Hour)}}
	waitFor(t, f, "bad", func(s events.BadInfo, _ bool) bool { return s.State == events.StateBad })

	f.ch <- timedUpdate{behavior: TimedBehavior{Chance: 100}, err: errors.New(`"interval" is required when "chance" is above 0`)}
	s := waitFor(t, f, "misconfigured", func(s events.BadInfo, listed bool) bool {
		return listed && s.State == events.StateMisconfigured
	})
	if s.Chance != 0 || !strings.Contains(s.ConfigError, `"interval" is required`) || s.NextChance != nil {
		t.Fatalf("misconfigured status: %+v", s)
	}
	if f.good.Load() != 1 {
		t.Fatalf("BeGood not called when a bad spell was cut short (%d)", f.good.Load())
	}

	// A good config clears it.
	f.ch <- timedUpdate{behavior: TimedBehavior{Chance: 50, Interval: time.Hour, Duration: ranges.Of(time.Second)}}
	s = waitFor(t, f, "recovered", func(s events.BadInfo, _ bool) bool { return s.State == events.StateIdle })
	if s.ConfigError != "" || s.Chance != 50 {
		t.Fatalf("recovered status: %+v", s)
	}
}

func TestVerifyErrorMarksMisconfigured(t *testing.T) {
	f := &fakeTimed{TimedBad: NewTimedBad("fake", "Fake"), verifyErr: errors.New(`the "cpu" config value must be set`)}
	go f.Go()
	f.ch <- timedUpdate{behavior: TimedBehavior{Chance: 50, Interval: time.Hour, Duration: ranges.Of(time.Second)}}
	s := waitFor(t, f, "misconfigured", func(s events.BadInfo, listed bool) bool {
		return listed && s.State == events.StateMisconfigured
	})
	if s.ConfigError != `the "cpu" config value must be set` {
		t.Fatalf("config error = %q", s.ConfigError)
	}
}

func TestChanceZeroIsNotListed(t *testing.T) {
	f := newTimed()
	f.ch <- timedUpdate{behavior: TimedBehavior{Chance: 0}}
	waitFor(t, f, "status with chance 0", func(s events.BadInfo, listed bool) bool { return s.Name == "fake" && !listed })
}

// A duration range gives each spell its own length, within the range.
func TestDurationRangeVariesEachSpell(t *testing.T) {
	f := newTimed()
	f.ch <- timedUpdate{behavior: TimedBehavior{Chance: 100, Interval: 250 * time.Millisecond,
		Duration: ranges.Range[time.Duration]{Min: 20 * time.Millisecond, Max: 200 * time.Millisecond}, BadLimit: 6}}
	lengths := map[time.Duration]bool{}
	for spell := 1; spell <= 6; spell++ {
		s := waitFor(t, f, fmt.Sprintf("spell %d", spell), func(s events.BadInfo, _ bool) bool {
			return s.State == events.StateBad && s.BadCount == spell
		})
		if s.Duration != "20ms-200ms" {
			t.Fatalf("status duration %q", s.Duration)
		}
		// badUntil is set from the spell's pick just before lastStarted.
		length := s.BadUntil.Sub(*s.LastStarted).Round(time.Millisecond)
		if length < 19*time.Millisecond || length > 200*time.Millisecond {
			t.Fatalf("spell %d lasts %s, outside 20ms-200ms", spell, length)
		}
		lengths[length] = true
	}
	if len(lengths) < 2 {
		t.Errorf("every spell had the same length: %v", lengths)
	}
}
