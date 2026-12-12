package config

import (
	"encoding/json"
	"fmt"

	"github.com/PhilBoutros/badpod/internal/badpod/events"

	"github.com/fsnotify/fsnotify"
	viper "github.com/spf13/viper"
)

func init() {

	viper.SetConfigName("badpod-config")
	viper.SetConfigType("json")
	// In order: a personal config in the working directory (gitignored in
	// the repo), the example config when running from the repo, and the
	// ConfigMap mounted in the container.
	viper.AddConfigPath("./")
	viper.AddConfigPath("./deploy/badpod/config/")
	viper.AddConfigPath("/etc/config/")

}

// ReadConfig reads the config file, calls every watcher, then watches the
// file for changes.
//
// viper isn't safe for concurrent use, so it is only ever used by one
// goroutine at a time: the caller's until the watching starts, then viper's
// own watcher goroutine, which reloads the file and calls the watchers on
// each change, one change at a time. Read the config only from watchers.
func ReadConfig() {
	err := viper.ReadInConfig()
	if err != nil {
		panic(fmt.Errorf("fatal error reading config file: %w", err))
	}
	callAllWatchers()

	viper.OnConfigChange(func(e fsnotify.Event) {
		events.Emit(events.Event{Type: events.ConfigChanged, Fields: map[string]any{"file": e.Name}})
		callAllWatchers()
	})
	viper.WatchConfig()
}

var watchers []func()

func AddConfigWatcher(f func()) {
	watchers = append(watchers, f)
}

// callAllWatchers applies the log level first, so every event the watchers
// report (bad.configured and so on) is logged at the new level.
func callAllWatchers() {
	level, _ := GetString("general.logging.level", "INFO")
	events.SetLogLevel(level)
	for _, watcher := range watchers {
		watcher()
	}
}

// Raw returns the value at key as viper holds it (objects are maps with
// lower-case keys), and whether it is set.
func Raw(key string) (any, bool) {
	if !viper.IsSet(key) {
		return nil, false
	}
	return viper.Get(key), true
}

func Unmarshal(key string, target any) bool {

	if viper.IsSet(key) {
		viper.UnmarshalKey(key, target)
		return true
	}

	return false
}

// GetStringOrJson returns key's value as text, or as JSON (true) when it's a
// JSON object. A missing key, an empty string or an array gives def. Viper
// lowercases keys, so an object's keys come back lowercased.
func GetStringOrJson(key string, def string) (string, bool) {
	switch v := viper.Get(key).(type) {
	case nil, []any:
		return def, false
	case map[string]any:
		b, err := json.Marshal(v)
		if err != nil {
			return def, false
		}
		return string(b), true
	}
	if s := viper.GetString(key); s != "" {
		return s, false
	}
	return def, false
}

func GetString(key string, def string) (string, bool) {

	if !viper.IsSet(key) {
		return def, false
	}

	s := viper.GetString(key)

	return s, true
}
