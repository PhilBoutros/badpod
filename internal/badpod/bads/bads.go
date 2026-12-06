package bads

import (
	"sort"

	"github.com/PhilBoutros/badpod/internal/badpod/bads/base"
	"github.com/PhilBoutros/badpod/internal/badpod/config"
	"github.com/PhilBoutros/badpod/internal/badpod/events"
)

var Bads map[string]base.BadActor = make(map[string]base.BadActor)

func init() {
	config.AddConfigWatcher(onConfigChange)
}

func addBad(ba base.BadActor) {
	Bads[ba.Name()] = ba
}

func StartAll() {
	names := make([]string, 0, len(Bads))
	for name, bad := range Bads {
		names = append(names, name)
		go bad.Go()
	}
	sort.Strings(names)
	events.Emit(events.Event{Type: events.BadsStarting, Fields: map[string]any{"bads": names}})
}

// Snapshot returns the status of every enabled (chance above 0) or
// misconfigured bad, sorted by name. Safe to call from any goroutine.
func Snapshot() []events.BadInfo {
	out := []events.BadInfo{}
	for _, bad := range Bads {
		if status, listed := bad.Status(); listed {
			out = append(out, status)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// onConfigChange hands every bad its settings. Each bad checks them for its
// own kind; a bad with no settings in the file is off.
func onConfigChange() {
	for key, bad := range Bads {
		bad.Configure("bads." + key)
	}
}
