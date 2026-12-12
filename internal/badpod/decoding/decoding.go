// Package decoding holds what BadPod's config decoders share on top of
// mapstructure: a duration hook whose errors name the value, and a way to
// turn mapstructure's joined, wrapped errors into one fault per problem.
package decoding

import (
	"errors"
	"fmt"
	"reflect"
	"time"

	"github.com/go-viper/mapstructure/v2"

	"github.com/PhilBoutros/badpod/internal/badpod/ranges"
)

// DurationHook is a mapstructure decode hook that reads a string such as
// "10s" into a time.Duration. mapstructure's own hook leaves the value out of
// its error; this one names it, as BadPod's messages do.
func DurationHook(from, to reflect.Type, data any) (any, error) {
	if from.Kind() != reflect.String || to != reflect.TypeOf(time.Duration(0)) {
		return data, nil
	}
	d, err := time.ParseDuration(data.(string))
	if err != nil {
		return nil, fmt.Errorf(`must be a duration like "10s", got %s`, ranges.Show(data))
	}
	return d, nil
}

// Fault is one decoding failure: the setting it's about (empty, or a type
// name, for the whole object) and what went wrong with it.
type Fault struct {
	Name string
	Err  error
}

// Faults flattens the error from a mapstructure Decode, which comes joined
// and wrapped, into one Fault per problem.
func Faults(err error) []Fault {
	var out []Fault
	var walk func(error)
	walk = func(err error) {
		switch e := err.(type) {
		case interface{ Unwrap() []error }:
			for _, inner := range e.Unwrap() {
				walk(inner)
			}
		case *mapstructure.DecodeError:
			// A field of a nested value carries its own DecodeError.
			var nested *mapstructure.DecodeError
			if _, joined := e.Unwrap().(interface{ Unwrap() []error }); joined || errors.As(e.Unwrap(), &nested) {
				walk(e.Unwrap())
				return
			}
			out = append(out, Fault{e.Name(), e.Unwrap()})
		case interface{ Unwrap() error }:
			walk(e.Unwrap())
		default:
			out = append(out, Fault{"", err})
		}
	}
	walk(err)
	return out
}
