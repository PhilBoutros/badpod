package bads

import (
	"strings"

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

// getConfigString reads a string setting from a bad's config, or def.
func getConfigString(config map[string]interface{}, key string, def string) string {
	if val, ok := config[strings.ToLower(key)].(string); ok {
		return val
	}
	return def
}
