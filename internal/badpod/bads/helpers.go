package bads

import (
	"errors"
	"os"
	"strconv"
	"strings"

	"k8s.io/apimachinery/pkg/api/resource"
)

var ErrEmptyEnv = errors.New("empty environment variable")

func getEnvInt(key string) (int, error) {
	e := os.Getenv(key)
	if e == "" {
		return 0, ErrEmptyEnv
	}
	i, err := strconv.Atoi(e)
	if err != nil {
		return 0, err
	}
	return i, nil
}

func getFileInt(name string) (int, error) {
	data, err := os.ReadFile(name)
	if err != nil {
		return 0, err
	}
	str := strings.TrimSpace(string(data))
	num, err := strconv.Atoi(str)
	if err != nil {
		return 0, err
	}
	return num, nil
}

func getConfigString(config map[string]interface{}, key string, def string) string {
	if config != nil {
		key = strings.ToLower(key)
		val, ok := config[key].(string)
		if ok {
			return val
		}
	}
	return def
}

func getConfigInt(config map[string]interface{}, key string, def int) int {
	if config != nil {
		key = strings.ToLower(key)
		val, ok := config[key].(float64)
		if ok {
			return int(val)
		}
	}
	return def
}

func getConfigNumber(config map[string]interface{}, key string, def float64) float64 {
	if config != nil {
		key = strings.ToLower(key)
		val, ok := config[key].(float64)
		if ok {
			return val
		}
	}
	return def
}

func getConfigK8sQuantity(config map[string]interface{}, key string, def int64) int64 {
	if config != nil {
		key = strings.ToLower(key)
		val, ok := config[key].(string)
		if ok {
			q, err := resource.ParseQuantity(val)
			if err == nil {
				return q.ToDec().MilliValue()
			}
		}
	}
	return def
}
