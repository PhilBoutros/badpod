package bads

import (
	"github.com/PhilBoutros/badpod/internal/badpod/bads/base"
	"github.com/PhilBoutros/badpod/internal/badpod/config"

	"github.com/rs/zerolog/log"
)

var Bads map[string]base.BadActor = make(map[string]base.BadActor)

func init() {
	config.AddConfigWatcher(onConfigChange)
}

func addBad(ba base.BadActor) {
	Bads[ba.Name()] = ba
}

func StartAll() {
	for _, bad := range Bads {
		log.Info().Msgf("Starting bad behavior %s", bad.DisplayName())
		go bad.Go()
	}
}

func onConfigChange() {
	for key, bad := range Bads {
		key = "bads." + key
		var bb base.BadBehavior
		ok := config.Unmarshal(key, &bb)
		if ok {
			bad.SetBadBehavior(bb)
		}
	}
}
