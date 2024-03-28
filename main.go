package main

import (
	bads "main/bads"
	server "main/server"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

var quit = make(chan struct{})

func init() {
	zerolog.SetGlobalLevel(zerolog.InfoLevel)
	log.Info().Msg("BadPod init")
}

func main() {

	log.Info().Msg("Hello, BadPod!")

	go server.ServerHttp()
	go bads.StartAll()
	<-quit

	log.Info().Msg("Goodbye, BadPod!")
}
