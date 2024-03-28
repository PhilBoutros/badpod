package __

import (
	"fmt"
	"math/rand"
	"time"

	"github.com/rs/zerolog/log"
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

func (b *NormalBad) disabled() bool {
	return (b.BadLimit > 0 && b.BadCount >= b.BadLimit) || (b.ChanceLimit > 0 && b.ChanceCount > b.ChanceLimit)
}

func (b *NormalBad) logInterval() {
	if b.ChanceLimit > 0 {
		log.Info().Msgf("%s interval reached, chance %d of %d", b.displayName, b.ChanceCount, b.ChanceLimit)
	} else {
		log.Info().Msgf("%s interval reached", b.displayName)
	}
}

func (b *NormalBad) logBad() {

	limitString := ""

	if b.BadLimit > 0 {
		limitString = fmt.Sprintf(", bad %d of %d", b.BadCount, b.BadLimit)
	}

	if b.currentlyBad {
		log.Info().Msgf("%s triggered, bad duration extended%s", b.displayName, limitString)
	} else {
		log.Info().Msgf("%s triggered, will start being bad%s", b.displayName, limitString)
	}
}

func (b *NormalBad) verify() {
	if b.BadBehavior.Config == nil {
		b.BadBehavior.Config = make(map[string]interface{})
	}
}

func (b *NormalBad) Go(ba BadActor) {

	log.Debug().Msgf("Go called")
	intervalTicker := time.NewTicker(maxDuration)
	durationTimer := time.NewTimer(maxDuration)
	for {
		select {
		case b.BadBehavior = <-b.ch:
			log.Info().Msgf("Got new %s config from channel: %+v", b.displayName, b.BadBehavior)
			b.verify()
			ba.Verify()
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
						ba.BeBad()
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
				log.Info().Msgf("%s duration reached, will start being good\n", b.displayName)
				b.currentlyBad = false
				durationTimer.Reset(maxDuration)
				ba.BeGood()
			} else {
				panic("Should never happen")
			}
		}
	}
}
