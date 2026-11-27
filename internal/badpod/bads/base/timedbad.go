package base

import (
	"fmt"
	"math/rand"
	"time"

	"github.com/PhilBoutros/badpod/internal/badpod/events"
)

// TimedBad rolls its chance every Interval. On a hit it calls BeBad, stays bad
// for Duration, then calls BeGood. A hit while already bad extends the time
// left. BadLimit and ChanceLimit stop it for good.
type TimedBad struct {
	BaseBad
	Interval    time.Duration
	Duration    time.Duration
	BadLimit    int
	ChanceLimit int

	currentlyBad bool
	BadCount     int
	ChanceCount  int
	nextChance   time.Time // zero when no chance is scheduled
	badUntil     time.Time // zero unless currently bad

	ch chan timedUpdate
}

type timedUpdate struct {
	behavior TimedBehavior
	err      error
}

func NewTimedBad(name string, displayName string) TimedBad {
	return TimedBad{BaseBad: newBaseBad(name, displayName, events.KindTimed), ch: make(chan timedUpdate, 1)}
}

// Configure reads and checks this bad's settings, then hands them to Go.
func (b *TimedBad) Configure(key string) {
	var bh TimedBehavior
	var err error
	if raw := readSettings(key); raw != nil {
		err = decode(raw, &bh, "Timed", bh.check)
	}
	b.ch <- timedUpdate{bh, err}
}

func (b *TimedBad) disabled() bool {
	return (b.BadLimit > 0 && b.BadCount >= b.BadLimit) || (b.ChanceLimit > 0 && b.ChanceCount > b.ChanceLimit)
}

func (b *TimedBad) state() string {
	switch {
	case b.currentlyBad:
		return events.StateBad
	case b.disabled():
		return events.StateDone
	default:
		return events.StateIdle
	}
}

// refresh records the current status for dashboard snapshots.
func (b *TimedBad) refresh() events.BadInfo {
	return b.updateStatus(statusFields{
		state: b.state(), interval: b.Interval, duration: b.Duration,
		badCount: b.BadCount, badLimit: b.BadLimit, chanceCount: b.ChanceCount, chanceLimit: b.ChanceLimit,
		nextChance: b.nextChance, badUntil: b.badUntil,
	})
}

func (b *TimedBad) emit(eventType string) {
	status := b.refresh()
	events.Emit(events.Event{Type: eventType, Bad: &status})
}

// EmitCrashing tells the dashboard this bad is about to exit the process.
func (b *TimedBad) EmitCrashing(exitCode int) { emitCrashing(b.refresh(), exitCode) }

func (b *TimedBad) logBad() {
	limit := ""
	if b.BadLimit > 0 {
		limit = fmt.Sprintf(", bad %d of %d", b.BadCount, b.BadLimit)
	}
	if b.currentlyBad {
		b.LogInfo("triggered, bad duration extended%s", limit)
	} else {
		b.LogInfo("triggered, will start being bad%s", limit)
	}
}

func (b *TimedBad) Go(ba TimedActor) {
	b.LogDebug("Go called")
	intervalTicker := time.NewTicker(maxDuration)
	durationTimer := time.NewTimer(maxDuration)

	// stopBeingBad ends a bad spell early or on time.
	stopBeingBad := func() {
		b.currentlyBad = false
		b.badUntil = time.Time{}
		durationTimer.Reset(maxDuration)
		b.markStopped()
		b.emit(events.BadStopped)
		ba.BeGood()
	}

	for {
		select {
		case u := <-b.ch:
			bh := u.behavior
			b.Chance, b.Interval, b.Duration = bh.Chance, bh.Interval, bh.Duration
			b.BadLimit, b.ChanceLimit, b.Config = bh.BadLimit, bh.ChanceLimit, bh.Config
			b.LogInfo("got new config: %+v", bh)
			b.setConfigError(u.err)
			b.verify(ba)
			if b.configError != "" && b.currentlyBad {
				stopBeingBad()
			}

			if b.Chance > 0 && !b.disabled() {
				intervalTicker.Reset(b.Interval)
				b.nextChance = time.Now().Add(b.Interval)
			} else {
				intervalTicker.Reset(maxDuration)
				b.nextChance = time.Time{}
			}
			b.refresh()

		case now := <-intervalTicker.C:
			b.ChanceCount++
			b.nextChance = now.Add(b.Interval)

			if !b.disabled() {
				if b.ChanceLimit > 0 {
					b.LogInfo("interval reached, chance %d of %d", b.ChanceCount, b.ChanceLimit)
				} else {
					b.LogInfo("interval reached")
				}
				if rand.Intn(100) < b.Chance {
					b.BadCount++
					// Set before the events below, so they carry it. A hit
					// while already bad extends the time left.
					b.badUntil = time.Now().Add(b.Duration)
					b.logBad()
					if !b.currentlyBad {
						b.currentlyBad = true
						b.markStarted()
						b.emit(events.BadStarted)
						ba.BeBad()
					} else {
						b.emit(events.BadExtended)
					}
					durationTimer.Reset(b.Duration)
				}
			}

			if b.disabled() {
				intervalTicker.Reset(maxDuration)
				b.nextChance = time.Time{}
			}
			b.refresh() // counters moved

		case <-durationTimer.C:
			if b.currentlyBad {
				b.LogInfo("duration reached, will start being good")
				stopBeingBad()
			}
		}
	}
}
