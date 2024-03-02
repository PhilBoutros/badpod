package __

import (
	"fmt"
	"os"
	"time"
)

type startupCrash struct {
	bad
}

var StartupCrashBad startupCrash

func init() {
	StartupCrashBad.name = "startupCrash"
	StartupCrashBad.displayName = "Startup Crash"
	StartupCrashBad.badActor = StartupCrashBad
	initBad(&StartupCrashBad.bad)
	StartupCrashBad.oneShot = true
}

func (sc startupCrash) beBad() {
	fmt.Printf("%s waiting %s then calling os.Exit\n", sc.displayName, sc.Duration)
	time.Sleep(sc.Duration)
	os.Exit(1)
}

func (sc startupCrash) beGood() {
	panic("Should never be called")
}
