package base

import (
	"math/rand"
	"time"

	"github.com/PhilBoutros/badpod/internal/badpod/events"
	"github.com/PhilBoutros/badpod/internal/badpod/ranges"
)

// StartupBad rolls its chance once, when the first settings arrive. On a hit
// it calls BeBad, stays bad for Duration, then calls BeGood; otherwise it
// calls BeGood straight away.
//
// The one-shot variant (NewOneShotStartupBad, used by Startup Crash) has no
// duration and no BeGood: on a hit it just calls BeBad.
type StartupBad struct {
	BaseBad
	oneShot  bool
	Duration ranges.Range[time.Duration] // picked from for the spell

	done         bool // chance has been rolled
	triggered    bool // the roll hit
	currentlyBad bool
	badUntil     time.Time // zero unless currently bad

	ch chan startupUpdate
}

type startupUpdate struct {
	chance   int
	duration ranges.Range[time.Duration]
	config   map[string]interface{}
	err      error
}

func NewStartupBad(name string, displayName string) StartupBad {
	return StartupBad{BaseBad: newBaseBad(name, displayName, events.KindStartup), ch: make(chan startupUpdate, 1)}
}

// NewOneShotStartupBad returns a startup bad that takes no duration.
func NewOneShotStartupBad(name string, displayName string) StartupBad {
	return StartupBad{BaseBad: newBaseBad(name, displayName, events.KindStartup), oneShot: true, ch: make(chan startupUpdate, 1)}
}

// Configure reads and checks this bad's settings, then hands them to Go.
func (b *StartupBad) Configure(key string) {
	raw := readSettings(key)
	if b.oneShot {
		var bh StartupOneShotBehavior
		var err error
		if raw != nil {
			err = decode(raw, &bh, "one-shot Startup", bh.check)
		}
		b.ch <- startupUpdate{chance: bh.Chance, config: bh.Config, err: err}
		return
	}
	var bh StartupBehavior
	var err error
	if raw != nil {
		err = decode(raw, &bh, "Startup", bh.check)
	}
	b.ch <- startupUpdate{chance: bh.Chance, duration: bh.Duration, config: bh.Config, err: err}
}

func (b *StartupBad) state() string {
	switch {
	case b.currentlyBad:
		return events.StateBad
	case b.done:
		return events.StateDone
	default:
		return events.StateIdle
	}
}

func (b *StartupBad) fields() statusFields {
	f := statusFields{state: b.state(), duration: b.Duration, badUntil: b.badUntil}
	if b.triggered {
		f.badCount = 1
	}
	if b.done {
		f.chanceCount = 1
	}
	return f
}

// refresh records the current status for dashboard snapshots.
func (b *StartupBad) refresh() events.BadInfo { return b.updateStatus(b.fields()) }

func (b *StartupBad) emit(eventType string) {
	status := b.refresh()
	events.Emit(events.Event{Type: eventType, Bad: &status})
}

// EmitCrashing tells the dashboard this bad is about to exit the process.
func (b *StartupBad) EmitCrashing(exitCode int) { emitCrashing(b.refresh(), exitCode) }

// Go runs the bad. ba must also have BeGood unless this is the one-shot
// variant.
func (b *StartupBad) Go(ba OneShotActor) {
	beGood := func() {
		if g, ok := ba.(TimedActor); ok {
			g.BeGood()
		}
	}
	durationTimer := time.NewTimer(maxDuration)

	for {
		select {
		case u := <-b.ch:
			b.Chance, b.Duration, b.Config = u.chance, u.duration, u.config
			b.setConfigError(u.err)
			b.verify(ba)
			if b.configError != "" && b.currentlyBad {
				b.currentlyBad, b.badUntil = false, time.Time{}
				durationTimer.Reset(maxDuration)
				b.markStopped()
				beGood()
			}

			b.configured(b.fields())

			// Roll once, on the first settings. A misconfigured bad counts
			// as a miss, so BeGood still runs (e.g. the pod becomes ready).
			if !b.done {
				b.done = true
				hit := b.configError == "" && rand.Intn(100) < b.Chance
				if b.configError == "" {
					b.triggered = hit
					b.chanceRolled(hit, b.fields())
				}
				if hit {
					b.markStarted()
					if b.oneShot {
						b.emit(events.BadFired)
						ba.BeBad()
					} else {
						b.currentlyBad = true
						spell := b.Duration.PickStep(time.Millisecond)
						b.badUntil = time.Now().Add(spell)
						b.emit(events.BadStarted)
						ba.BeBad()
						durationTimer.Reset(spell)
					}
				} else {
					beGood()
				}
			}
			b.refresh()

		case <-durationTimer.C:
			if b.currentlyBad {
				b.currentlyBad, b.badUntil = false, time.Time{}
				b.markStopped()
				b.emit(events.BadStopped)
				beGood()
			}
		}
	}
}
