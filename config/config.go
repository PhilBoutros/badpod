package __

import (
	"encoding/json"
	"fmt"
	"net/http"

	bads "main/bads"
	base "main/bads/base"

	"github.com/fsnotify/fsnotify"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	viper "github.com/spf13/viper"
)

func init() {

	zerolog.SetGlobalLevel(zerolog.InfoLevel)

	viper.SetConfigName("badpod-config")
	viper.SetConfigType("json")
	viper.AddConfigPath("./")
	viper.AddConfigPath("/etc/config/")
	err := viper.ReadInConfig()
	if err != nil {
		panic(fmt.Errorf("fatal error reading config file: %w", err))
	}

	unmarshal()

	viper.OnConfigChange(func(e fsnotify.Event) {
		log.Info().Msgf("Config file %s changed", e.Name)
		unmarshal()
	})
	viper.WatchConfig()

}

func unmarshal() {
	for key, bad := range bads.Bads {
		key = "bads." + key
		if viper.IsSet(key) {
			var bb base.BadBehavior
			viper.UnmarshalKey(key, &bb)
			bad.SetBadBehavior(bb)
		}
	}
}

func getStringOrJson(key string, def string) (string, bool) {

	if !viper.IsSet(key) {
		return def, false
	}

	s := viper.GetString(key)

	if len(s) != 0 {
		return s, false
	} else {
		m := viper.GetStringMap(key)
		if m != nil {
			jsonString, err := json.Marshal(m)

			if err != nil {
				return "Error marshalling JSON", false
			} else {
				return string(jsonString), true
			}
		} else {
			return "Error reading key", false
		}
	}
}

func GenerateHttpResponse(w http.ResponseWriter) {
	s, isJson := getStringOrJson("general.rootResponse", "BadPod is running!")
	if isJson {
		w.Header().Add("Content-Type", "application/json")
	} else {
		w.Header().Add("Content-Type", "text/plain")
	}
	fmt.Fprint(w, s)
}
