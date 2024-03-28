package bads

import (
	base "main/bads/base"

	"github.com/rs/zerolog/log"
)

type logError struct {
	base.NormalBad
}

func init() {

	log.Info().Msg("Init error")

	le := logError{
		NormalBad: base.NewNormalBad("logError", "Log Error"),
	}
	AddBad(&le)
}

func (le *logError) Go() {
	le.NormalBad.Go(le)
}

func (le *logError) Verify() {
}

func (le *logError) BeBad() {
	log.Error().Int("errorCount", le.BadCount).Msg(getConfigString(le.Config, "message", "This is BadPod's default error message"))
}

func (le *logError) BeGood() {
}
