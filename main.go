package main

import (
	"fmt"
	bads "main/bads"
	config "main/config"
	server "main/server"
	"math/rand"
	"os"
	"time"
)

var quit = make(chan struct{})

func main() {

	fmt.Println("Hello, BadPod!")

	crash := config.GetStartupCrash()

	if crash.Chance > 0 {
		if rand.Intn(100) < crash.Chance {
			fmt.Printf("Startup Crash triggered, will wait %s then call os.Exit\n", crash.Duration)
			time.Sleep(crash.Duration)
			os.Exit(1)
		}
	}

	go server.ServerHttp()
	go bads.StartupCrashBad.Go()
	go bads.RuntimeCrashBad.Go()
	go bads.NotReadyBad.Go()
	<-quit

	fmt.Println("Goodbye, BadPod!")
}
