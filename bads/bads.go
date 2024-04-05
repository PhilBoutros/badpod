package bads

import (
	base "main/bads/base"
	"strings"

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

func getConfigString(config map[string]interface{}, key string, def string) string {
	key = strings.ToLower(key)
	val, ok := config[key].(string)
	if ok {
		return val
	}
	return def
}

func getConfigInt(config map[string]interface{}, key string, def int) int {
	key = strings.ToLower(key)
	val, ok := config[key].(float64)
	if ok {
		return int(val)
	}
	return def
}
