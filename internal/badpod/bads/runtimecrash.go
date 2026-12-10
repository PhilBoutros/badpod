package bads

import (
	"os"

	"github.com/PhilBoutros/badpod/internal/badpod/bads/base"
	"github.com/PhilBoutros/badpod/internal/badpod/ranges"
)

type runtimeCrash struct {
	base.OneShotBad
	codes ranges.Range[int64] // the exit code, picked from when it crashes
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
	codes, err := exitCodes(rc.Config)
	if err != nil {
		return err
	}
	rc.codes = codes
	return nil
}

func (rc *runtimeCrash) BeBad() {
	code := int(rc.codes.Pick())
	rc.EmitCrashing(code)
	os.Exit(code)
}
