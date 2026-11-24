package bads

import (
	"github.com/PhilBoutros/badpod/internal/badpod/bads/base"
	"sync/atomic"
)

type notLive struct {
	base.NormalBad
}

type delayLive struct {
	base.StartupBad
}

var isContainerLive atomic.Bool

func IsContainerLive() bool {
	return isContainerLive.Load()
}

func init() {

	nl := notLive{
		NormalBad: base.NewNormalBad("notLive", "Not Live"),
	}
	addBad(&nl)

	dl := delayLive{
		StartupBad: base.NewStartupBad("delayLive", "Delay Live"),
	}
	addBad(&dl)

	isContainerLive.Store(false)
}

func (nl *notLive) Go() {
	nl.NormalBad.Go(nl)
}

func (nl *notLive) Verify() bool {
	return true
}

func (nl *notLive) BeBad() {
	isContainerLive.Store(false)
}

func (nl *notLive) BeGood() {
	isContainerLive.Store(true)
}

func (dl *delayLive) Go() {
	dl.StartupBad.Go(dl)
}

func (dl *delayLive) Verify() bool {
	return true
}

func (dl *delayLive) BeBad() {
	isContainerLive.Store(false)
}

func (dl *delayLive) BeGood() {
	isContainerLive.Store(true)
}
