package main

import (
	"github.com/PhilBoutros/badpod/internal/badpod/bads"
	"github.com/PhilBoutros/badpod/internal/badpod/config"
	"github.com/PhilBoutros/badpod/internal/badpod/server"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

const (
	DEBUG = "DEBUG"
	INFO  = "INFO"
	WARN  = "WARN"
	ERROR = "ERROR"
)

var quit = make(chan struct{})

func init() {
	zerolog.SetGlobalLevel(zerolog.InfoLevel)
	config.AddConfigWatcher(onConfigChange)
}

func onConfigChange() {
	level, _ := config.GetString("general.logging.level", "INFO")
	log.Info().Msgf("Setting global logging level to %s", level)
	switch level {
	case DEBUG:
		zerolog.SetGlobalLevel(zerolog.DebugLevel)
	case INFO:
		zerolog.SetGlobalLevel(zerolog.InfoLevel)
	case WARN:
		zerolog.SetGlobalLevel(zerolog.WarnLevel)
	case ERROR:
		zerolog.SetGlobalLevel(zerolog.ErrorLevel)
	default:
		zerolog.SetGlobalLevel(zerolog.InfoLevel)
	}
}

func main() {

	log.Info().Msg("Hello, BadPod!")

	config.ReadConfig()

	go server.ServerHttp()
	go bads.StartAll()
	<-quit

	log.Info().Msg("Goodbye, BadPod!")
}
