package bads

import (
	"github.com/PhilBoutros/badpod/internal/badpod/bads/base"
	"os"
)

type runtimeCrash struct {
	base.OneShotBad
}

func init() {
	rc := runtimeCrash{
		OneShotBad: base.NewOneShotBad("runtimeCrash", "Runtime Crash"),
	}
	addBad(&rc)
}


func (rc *runtimeCrash) Go() {
	rc.OneShotBad.Go(rc)
}

func (rc *runtimeCrash) Verify() error {
	return nil
}

func (rc *runtimeCrash) BeBad() {
	code := getConfigInt(rc.Config, "exitCode", 1)
	rc.EmitCrashing(code)
	os.Exit(code)
}
