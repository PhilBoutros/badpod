package base

import (
	"math/rand"
	"time"

	"github.com/PhilBoutros/badpod/internal/badpod/events"
)

// OneShotBad rolls its chance every Interval and calls BeBad once on each hit.
// There is no duration and no BeGood. BadLimit and ChanceLimit stop it for
// good. Log Error and Runtime Crash are one-shot bads.
type OneShotBad struct {
	BaseBad
	Interval    time.Duration
	BadLimit    int
	ChanceLimit int

	BadCount    int
	ChanceCount int
	nextChance  time.Time // zero when no chance is scheduled

	ch chan oneShotUpdate
}

type oneShotUpdate struct {
	behavior OneShotBehavior
	err      error
}

func NewOneShotBad(name string, displayName string) OneShotBad {
	return OneShotBad{BaseBad: newBaseBad(name, displayName, events.KindOneShot), ch: make(chan oneShotUpdate, 1)}
}

// Configure reads and checks this bad's settings, then hands them to Go.
func (b *OneShotBad) Configure(key string) {
	var bh OneShotBehavior
	var err error
	if raw := readSettings(key); raw != nil {
		err = decode(raw, &bh, "One-Shot", bh.check)
	}
	b.ch <- oneShotUpdate{bh, err}
}

func (b *OneShotBad) disabled() bool {
	return (b.BadLimit > 0 && b.BadCount >= b.BadLimit) || (b.ChanceLimit > 0 && b.ChanceCount > b.ChanceLimit)
}

func (b *OneShotBad) state() string {
	if b.disabled() {
		return events.StateDone
	}
	return events.StateIdle
}

// refresh records the current status for dashboard snapshots.
func (b *OneShotBad) refresh() events.BadInfo {
	return b.updateStatus(statusFields{
		state: b.state(), interval: b.Interval,
		badCount: b.BadCount, badLimit: b.BadLimit, chanceCount: b.ChanceCount, chanceLimit: b.ChanceLimit,
		nextChance: b.nextChance,
	})
}

// EmitCrashing tells the dashboard this bad is about to exit the process.
func (b *OneShotBad) EmitCrashing(exitCode int) { emitCrashing(b.refresh(), exitCode) }

func (b *OneShotBad) Go(ba OneShotActor) {
	b.LogDebug("Go called")
	intervalTicker := time.NewTicker(maxDuration)

	for {
		select {
		case u := <-b.ch:
			bh := u.behavior
			b.Chance, b.Interval, b.BadLimit, b.ChanceLimit, b.Config = bh.Chance, bh.Interval, bh.BadLimit, bh.ChanceLimit, bh.Config
			b.LogInfo("got new config: %+v", bh)
			b.setConfigError(u.err)
			b.verify(ba)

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

			if !b.disabled() && rand.Intn(100) < b.Chance {
				b.BadCount++
				if b.BadLimit > 0 {
					b.LogInfo("triggered, bad %d of %d", b.BadCount, b.BadLimit)
				} else {
					b.LogInfo("triggered")
				}
				if b.disabled() {
					intervalTicker.Reset(maxDuration)
					b.nextChance = time.Time{}
				}
				// Tell the dashboard first: BeBad may exit the process.
				b.markStarted()
				status := b.refresh()
				events.Emit(events.Event{Type: events.BadFired, Bad: &status})
				ba.BeBad()
				continue
			}

			if b.disabled() {
				intervalTicker.Reset(maxDuration)
				b.nextChance = time.Time{}
			}
			b.refresh() // counters moved
		}
	}
}
