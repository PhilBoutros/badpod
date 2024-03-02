package __

import (
	"fmt"

	bads "main/bads"

	"github.com/fsnotify/fsnotify"
	viper "github.com/spf13/viper"
)

var startupCrash bads.BadBehavior
var runtimeCrash bads.BadBehavior
var highMemory bads.BadBehavior
var highCPU bads.BadBehavior
var notReady bads.BadBehavior

func init() {

	viper.SetConfigName("badpod-config")
	viper.SetConfigType("json")
	viper.AddConfigPath("/etc/config/")
	err := viper.ReadInConfig()
	if err != nil {
		panic(fmt.Errorf("fatal error reading config file: %w", err))
	}

	unmarshal()

	viper.OnConfigChange(func(e fsnotify.Event) {
		fmt.Println("Config file changed:", e.Name)
		unmarshal()
	})
	viper.WatchConfig()
}

func unmarshal() {
	viper.UnmarshalKey("startupCrash", &startupCrash)
	startupCrash.Interval = 1 // force immedate check
	bads.StartupCrashBad.Ch <- startupCrash
	viper.UnmarshalKey("runtimeCrash", &runtimeCrash)
	bads.RuntimeCrashBad.Ch <- runtimeCrash
	viper.UnmarshalKey("highMemory", &highMemory)
	viper.UnmarshalKey("highCPU", &highCPU)
	viper.UnmarshalKey("notReady", &notReady)
	bads.NotReadyBad.Ch <- notReady
}

func GetHttpText() string {
	return viper.GetString("general.httptext")
}

func GetStartupCrash() bads.BadBehavior {
	return startupCrash
}

func GetRuntimeCrash() bads.BadBehavior {
	return runtimeCrash
}

func GetHighMemory() bads.BadBehavior {
	return highMemory
}

func GetHighCPU() bads.BadBehavior {
	return highCPU
}

func GetNotReady() bads.BadBehavior {
	return notReady
}
