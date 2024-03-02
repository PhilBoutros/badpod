package __

import (
	"fmt"
	"math/rand"
	"time"
)

const maxDuration time.Duration = 1<<63 - 1

type BadBehavior struct {
	Chance         int
	Interval       time.Duration
	Duration       time.Duration
	PercentOfTotal int
}

type badActor interface {
	beBad()
	beGood()
}

type bad struct {
	name         string
	displayName  string
	Ch           chan BadBehavior
	currentlyBad bool
	oneShot      bool
	diabled      bool
	BadBehavior
	badActor
}

func initBad(b *bad) {
	b.Ch = make(chan BadBehavior, 1)
	b.currentlyBad = false
	b.oneShot = false
	b.diabled = false
}

func (b bad) Go() {
	intervalTicker := time.NewTicker(maxDuration)
	durationTimer := time.NewTimer(maxDuration)
	for {
		select {
		case b.BadBehavior = <-b.Ch:
			fmt.Printf("Got new %s config from channel: %+v\n", b.displayName, b.BadBehavior)
			if !b.diabled {
				if b.Chance > 0 {
					intervalTicker.Reset(b.Interval)
				} else {
					intervalTicker.Reset(maxDuration)
				}
			}
		case <-intervalTicker.C:
			fmt.Printf("%s interval reached\n", b.displayName)
			if !b.diabled {
				if rand.Intn(100) < b.Chance {

					if b.currentlyBad {
						fmt.Printf("%s triggered, duration extended\n", b.displayName)
					} else {
						fmt.Printf("%s triggered, will start being bad\n", b.displayName)
						b.currentlyBad = true
						b.beBad()
					}

					if !durationTimer.Stop() {
						<-durationTimer.C
					}
					durationTimer.Reset(b.Duration)
				}

				if b.oneShot {
					b.diabled = true
					intervalTicker.Reset(maxDuration)
				}
			}
		case <-durationTimer.C:
			if !b.diabled {
				if b.currentlyBad {
					fmt.Printf("%s duration reached, will start being good\n", b.displayName)
					b.currentlyBad = false
					durationTimer.Reset(maxDuration)
					b.beGood()
				} else {
					panic("Should never happen")
				}
			}
		}
	}
}
