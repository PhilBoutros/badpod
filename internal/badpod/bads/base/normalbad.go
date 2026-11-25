package base

import (
	"fmt"
	"math/rand"
	"time"

	"github.com/PhilBoutros/badpod/internal/badpod/events"
)

type NormalBad struct {
	BaseBad
	currentlyBad bool
	BadCount     int
	ChanceCount  int
}

func NewNormalBad(name string, displayName string) NormalBad {
	return NormalBad{
		BaseBad:      newBaseBad(name, displayName),
		currentlyBad: false,
		BadCount:     0,
		ChanceCount:  0,
	}
}

func (b *NormalBad) emit(eventType string) {
	events.Emit(events.Event{Type: eventType, Bad: b.info("normal", b.BadCount, b.ChanceCount)})
}

// EmitCrashing tells the dashboard this bad is about to exit the process.
func (b *NormalBad) EmitCrashing(exitCode int) {
	events.EmitSync(events.Event{Type: events.Crashing, Bad: b.info("normal", b.BadCount, b.ChanceCount), ExitCode: &exitCode}, crashTimeout)
}

func (b *NormalBad) disabled() bool {
	return (b.BadLimit > 0 && b.BadCount >= b.BadLimit) || (b.ChanceLimit > 0 && b.ChanceCount > b.ChanceLimit)
}

func (b *NormalBad) logInterval() {
	if b.ChanceLimit > 0 {
		b.LogInfo("interval reached, chance %d of %d", b.ChanceCount, b.ChanceLimit)
	} else {
		b.LogInfo("interval reached")
	}
}

func (b *NormalBad) logBad() {

	limitString := ""

	if b.BadLimit > 0 {
		limitString = fmt.Sprintf(", bad %d of %d", b.BadCount, b.BadLimit)
	}

	if b.currentlyBad {
		b.LogInfo("triggered, bad duration extended%s", limitString)
	} else {
		b.LogInfo("triggered, will start being bad%s", limitString)
	}
}

func (b *NormalBad) Go(ba BadActor) {

	b.LogDebug("Go called")
	intervalTicker := time.NewTicker(maxDuration)
	durationTimer := time.NewTimer(maxDuration)
	for {
		select {
		case b.BadBehavior = <-b.ch:
			b.LogInfo("got new config from channel: %+v", b.BadBehavior)
			if !ba.Verify() {
				b.Chance = 0
			}
			if b.Chance > 0 && !b.disabled() {
				intervalTicker.Reset(b.Interval)
			} else {
				intervalTicker.Reset(maxDuration)
			}
		case <-intervalTicker.C:

			b.ChanceCount++

			if !b.disabled() {

				b.logInterval()

				if rand.Intn(100) < b.Chance {

					b.BadCount++

					b.logBad()

					if !b.currentlyBad {
						b.currentlyBad = true
						b.emit(events.BadStarted)
						ba.BeBad()
					} else {
						b.emit(events.BadExtended)
					}

					if !durationTimer.Stop() {
						<-durationTimer.C
					}

					durationTimer.Reset(b.Duration)

				}
			}

			if b.disabled() {
				intervalTicker.Reset(maxDuration)
			}

		case <-durationTimer.C:
			if b.currentlyBad {
				b.LogInfo("duration reached, will start being good")
				b.currentlyBad = false
				durationTimer.Reset(maxDuration)
				b.emit(events.BadStopped)
				ba.BeGood()
			} else {
				panic("Must never happen")
			}
		}
	}
}
