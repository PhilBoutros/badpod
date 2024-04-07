package bads

import (
	base "main/bads/base"

	"github.com/rs/zerolog/log"
)

var Bads map[string]base.BadActor = make(map[string]base.BadActor)

func addBad(ba base.BadActor) {
	Bads[ba.Name()] = ba
}

func StartAll() {
	for _, bad := range Bads {
		log.Info().Msgf("Starting bad behavior %s", bad.DisplayName())
		go bad.Go()
	}
}
