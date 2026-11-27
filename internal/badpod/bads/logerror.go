package bads

import (
	"github.com/PhilBoutros/badpod/internal/badpod/bads/base"

	"github.com/rs/zerolog/log"
)

type logError struct {
	base.OneShotBad
}

func init() {

	le := logError{
		OneShotBad: base.NewOneShotBad("logError", "Log Error"),
	}
	addBad(&le)
}

func (le *logError) Go() {
	le.OneShotBad.Go(le)
}

func (le *logError) Verify() error {
	return nil
}

func (le *logError) BeBad() {
	log.Error().Int("errorCount", le.BadCount).Msg(getConfigString(le.Config, "message", "This is BadPod's default error message"))
}
