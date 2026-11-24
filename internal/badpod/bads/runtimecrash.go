package bads

import (
	"github.com/PhilBoutros/badpod/internal/badpod/bads/base"
	"os"
)

type runtimeCrash struct {
	base.NormalBad
}

func init() {
	rc := runtimeCrash{
		NormalBad: base.NewNormalBad("runtimeCrash", "Runtime Crash"),
	}
	addBad(&rc)
}


func (rc *runtimeCrash) Go() {
	rc.NormalBad.Go(rc)
}

func (rc *runtimeCrash) Verify() bool {
	return true
}

func (rc *runtimeCrash) BeBad() {
	os.Exit(getConfigInt(rc.Config, "exitCode", 1))
}

func (rc *runtimeCrash) BeGood() {
}
