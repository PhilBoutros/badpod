package bads

import (
	"github.com/PhilBoutros/badpod/internal/badpod/bads/base"
	"os"
)

type startupCrash struct {
	base.StartupBad
}

func init() {
	sc := startupCrash{
		StartupBad: base.NewStartupBad("startupCrash", "Startup Crash"),
	}
	addBad(&sc)
}

func (sc *startupCrash) Go() {
	sc.StartupBad.Go(sc)
}

func (sc *startupCrash) Verify() bool {
	return true
}

func (sc *startupCrash) BeBad() {
	code := getConfigInt(sc.Config, "exitCode", 1)
	sc.EmitCrashing(code)
	os.Exit(code)
}

func (sc *startupCrash) BeGood() {
}
