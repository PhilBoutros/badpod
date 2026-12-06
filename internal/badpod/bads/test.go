package bads

import (
	"github.com/PhilBoutros/badpod/internal/badpod/bads/base"
	"github.com/PhilBoutros/badpod/internal/badpod/events"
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
		tb.Note(events.LevelWarn, "couldn't read memory usage", map[string]any{"error": err.Error()})
		return
	}

	tb.Note(events.LevelInfo, "current memory", map[string]any{"memory": formatBytes(int64(current))})
}

func (tb *testBad) BeGood() {
}
