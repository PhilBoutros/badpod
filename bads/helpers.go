package bads

import (
	"errors"
	"os"
	"strconv"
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
