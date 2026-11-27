package bads

import (
	"github.com/PhilBoutros/badpod/internal/badpod/bads/base"
)

type testBad struct {
	base.TimedBad
}

func init() {
	tb := testBad{
		TimedBad: base.NewTimedBad("testBad", "Test Bad"),
	}
	addBad(&tb)

}

func (tb *testBad) Go() {
	tb.TimedBad.Go(tb)
}

func (tb *testBad) Verify() error {
	return nil
}

func (tb *testBad) BeBad() {

	current, err := getCurrentMemory()

	if err != nil {
		tb.LogWarn("unable to retrieve the current memory usage, %s", err)
		return
	}

	tb.LogInfo("Current memory is %d", current)
}

func (tb *testBad) BeGood() {
}
