package bads

import (
	"github.com/PhilBoutros/badpod/internal/badpod/bads/base"
)

type testBad struct {
	base.NormalBad
}

func init() {
	tb := testBad{
		NormalBad: base.NewNormalBad("testBad", "Test Bad"),
	}
	addBad(&tb)

}

func (tb *testBad) Go() {
	tb.NormalBad.Go(tb)
}

func (tb *testBad) Verify() bool {
	return true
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
