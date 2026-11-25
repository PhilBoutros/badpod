package base

import (
	"math/rand"
	"time"

	"github.com/PhilBoutros/badpod/internal/badpod/events"

	"github.com/rs/zerolog/log"
)

type StartupBad struct {
	BaseBad
	done bool
}

func NewStartupBad(name string, displayName string) StartupBad {
	return StartupBad{
		BaseBad: newBaseBad(name, displayName),
		done:    false,
	}
}

func (b *StartupBad) emit(eventType string) {
	events.Emit(events.Event{Type: eventType, Bad: b.info("startup", 0, 0)})
}

// EmitCrashing tells the dashboard this bad is about to exit the process.
func (b *StartupBad) EmitCrashing(exitCode int) {
	events.EmitSync(events.Event{Type: events.Crashing, Bad: b.info("startup", 1, 1), ExitCode: &exitCode}, crashTimeout)
}

func (b *StartupBad) Go(ba BadActor) {
	log.Debug().Msgf("Go called")
	durationTimer := time.NewTimer(maxDuration)
	for {
		select {
		case b.BadBehavior = <-b.ch:
			b.LogInfo("got new config from channel: %+v", b.BadBehavior)
			if !ba.Verify() {
				b.Chance = 0
			}
			if !b.done {
				if rand.Intn(100) < b.Chance {
					b.emit(events.BadStarted)
					ba.BeBad()
					if !durationTimer.Stop() {
						<-durationTimer.C
					}

					durationTimer.Reset(b.Duration)
				} else {
					ba.BeGood()
				}
				b.done = true
			}
		case <-durationTimer.C:
			b.LogInfo("duration reached, will start being good")
			durationTimer.Reset(maxDuration)
			b.emit(events.BadStopped)
			ba.BeGood()
		}
	}
}
