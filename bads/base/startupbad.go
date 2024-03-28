package __

import (
	"math/rand"
	"time"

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

func (b *StartupBad) verify() {
	if b.BadBehavior.Config == nil {
		b.BadBehavior.Config = make(map[string]interface{})
	}
}

func (b *StartupBad) Go(ba BadActor) {
	log.Debug().Msgf("Go called")
	durationTimer := time.NewTimer(maxDuration)
	for {
		select {
		case b.BadBehavior = <-b.ch:
			log.Info().Msgf("Got new %s config from channel: %+v", b.displayName, b.BadBehavior)
			b.verify()
			ba.Verify()
			if !b.done {
				if rand.Intn(100) < b.Chance {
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
			log.Info().Msgf("%s duration reached, will start being good", b.displayName)
			durationTimer.Reset(maxDuration)
			ba.BeGood()
		}
	}
}
