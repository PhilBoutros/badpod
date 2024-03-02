package __

import (
	"fmt"
	"os"
	"time"
)

type runtimeCrash struct {
	bad
}

var RuntimeCrashBad runtimeCrash

func init() {
	RuntimeCrashBad.name = "runtimeCrash"
	RuntimeCrashBad.displayName = "Runtime Crash"
	RuntimeCrashBad.badActor = RuntimeCrashBad
	initBad(&RuntimeCrashBad.bad)
}

func (rc runtimeCrash) beBad() {
	fmt.Printf("%s waiting %s then calling os.Exit\n", rc.displayName, rc.Duration)
	time.Sleep(rc.Duration)
	os.Exit(1)
}

func (rc runtimeCrash) beGood() {
	panic("Should never be called")
}
