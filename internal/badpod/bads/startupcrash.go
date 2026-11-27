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
		StartupBad: base.NewOneShotStartupBad("startupCrash", "Startup Crash"),
	}
	addBad(&sc)
}

func (sc *startupCrash) Go() {
	sc.StartupBad.Go(sc)
}

func (sc *startupCrash) Verify() error {
	return nil
}

func (sc *startupCrash) BeBad() {
	code := getConfigInt(sc.Config, "exitCode", 1)
	sc.EmitCrashing(code)
	os.Exit(code)
}
