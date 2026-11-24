package bads

import (
	"github.com/PhilBoutros/badpod/internal/badpod/bads/base"

	"github.com/rs/zerolog/log"
)

type logError struct {
	base.NormalBad
}

func init() {

	le := logError{
		NormalBad: base.NewNormalBad("logError", "Log Error"),
	}
	addBad(&le)
}

func (le *logError) Go() {
	le.NormalBad.Go(le)
}

func (le *logError) Verify() bool {
	return true
}

func (le *logError) BeBad() {
	log.Error().Int("errorCount", le.BadCount).Msg(getConfigString(le.Config, "message", "This is BadPod's default error message"))
}

func (le *logError) BeGood() {
}
