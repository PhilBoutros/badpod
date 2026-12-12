package config

import (
	"strings"
	"testing"

	"github.com/spf13/viper"
)

func TestGetStringOrJson(t *testing.T) {
	const def = "default"
	tests := []struct {
		name, config, want string
		isJSON             bool
	}{
		{"missing", `{}`, def, false},
		{"text", `{"r": "hello"}`, "hello", false},
		{"number", `{"r": 42}`, "42", false},
		{"bool", `{"r": true}`, "true", false},
		{"empty string", `{"r": ""}`, def, false},
		{"array", `{"r": [1, 2, 3]}`, def, false},
		{"object", `{"r": {"badpod-is-running": true, "error": false}}`, `{"badpod-is-running":true,"error":false}`, true},
		{"nested object", `{"r": {"a": {"b": [1, "x"]}}}`, `{"a":{"b":[1,"x"]}}`, true},
		// Viper lowercases keys; the README says so.
		{"mixed-case keys", `{"r": {"badPodIsRunning": true}}`, `{"badpodisrunning":true}`, true},
		{"empty object", `{"r": {}}`, `{}`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			viper.Reset()
			viper.SetConfigType("json")
			if err := viper.ReadConfig(strings.NewReader(tt.config)); err != nil {
				t.Fatal(err)
			}
			got, isJSON := GetStringOrJson("r", def)
			if got != tt.want || isJSON != tt.isJSON {
				t.Errorf("got %q (json %v), want %q (json %v)", got, isJSON, tt.want, tt.isJSON)
			}
		})
	}
}
