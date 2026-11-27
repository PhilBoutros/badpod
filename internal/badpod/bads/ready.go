package bads

import (
	"github.com/PhilBoutros/badpod/internal/badpod/bads/base"
	"sync/atomic"
)

type notReady struct {
	base.TimedBad
}

type delayReady struct {
	base.StartupBad
}

var isContainerReady atomic.Bool

func IsContainerReady() bool {
	return isContainerReady.Load()
}

func init() {

	nr := notReady{
		TimedBad: base.NewTimedBad("notReady", "Not Ready"),
	}
	addBad(&nr)

	dr := delayReady{
		StartupBad: base.NewStartupBad("delayReady", "Delay Ready"),
	}

	addBad(&dr)

	isContainerReady.Store(false)

}

func (nr *notReady) BeBad() {
	isContainerReady.Store(false)
}

func (nr *notReady) BeGood() {
	isContainerReady.Store(true)
}

func (nr *notReady) Go() {
	nr.TimedBad.Go(nr)
}

func (nr *notReady) Verify() error {
	return nil
}

func (d *delayReady) BeBad() {
	isContainerReady.Store(false)
}

func (d *delayReady) BeGood() {
	isContainerReady.Store(true)
}

func (dr *delayReady) Go() {
	dr.StartupBad.Go(dr)
}

func (d *delayReady) Verify() error {
	return nil
}
