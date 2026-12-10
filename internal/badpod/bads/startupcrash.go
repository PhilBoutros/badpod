package bads

import (
	"os"

	"github.com/PhilBoutros/badpod/internal/badpod/bads/base"
	"github.com/PhilBoutros/badpod/internal/badpod/ranges"
)

type startupCrash struct {
	base.StartupBad
	codes ranges.Range[int64] // the exit code, picked from when it crashes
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
	codes, err := exitCodes(sc.Config)
	if err != nil {
		return err
	}
	sc.codes = codes
	return nil
}

func (sc *startupCrash) BeBad() {
	code := int(sc.codes.Pick())
	sc.EmitCrashing(code)
	os.Exit(code)
}
