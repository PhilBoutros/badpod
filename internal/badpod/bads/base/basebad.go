package base

import (
	"time"

	"github.com/PhilBoutros/badpod/internal/badpod/events"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

const maxDuration time.Duration = 1<<63 - 1

func init() {
	zerolog.SetGlobalLevel(zerolog.InfoLevel)
}

type BadActor interface {
	Name() string
	DisplayName() string
	SetBadBehavior(BadBehavior)
	Go()
	Verify() bool
	BeBad()
	BeGood()
}

type BadBehavior struct {
	Chance      int
	Interval    time.Duration
	Duration    time.Duration
	BadLimit    int
	ChanceLimit int
	Config      map[string]interface{}
}

type BaseBad struct {
	name        string
	displayName string
	ch          chan BadBehavior
	BadBehavior
}

func newBaseBad(name string, displayName string) BaseBad {
	return BaseBad{name: name, displayName: displayName, ch: make(chan BadBehavior, 1)}
}

func (base *BaseBad) SetBadBehavior(bb BadBehavior) {
	base.ch <- bb
}

func (base *BaseBad) Name() string {
	return base.name
}

func (base *BaseBad) DisplayName() string {
	return base.displayName
}

// info describes this bad for dashboard events.
func (base *BaseBad) info(kind string, badCount, chanceCount int) *events.BadInfo {
	info := &events.BadInfo{
		Name:        base.name,
		DisplayName: base.displayName,
		Kind:        kind,
		Chance:      base.Chance,
		BadCount:    badCount,
		BadLimit:    base.BadLimit,
		ChanceCount: chanceCount,
		ChanceLimit: base.ChanceLimit,
	}
	if base.Interval > 0 {
		info.Interval = base.Interval.String()
	}
	if base.Duration > 0 {
		info.Duration = base.Duration.String()
	}
	return info
}

// crashTimeout bounds how long a crashing bad waits to tell the dashboard.
const crashTimeout = time.Second

func (base *BaseBad) LogDebug(format string, v ...interface{}) {
	log.Debug().Msgf(base.displayName+" - "+format, v...)
}

func (base *BaseBad) LogInfo(format string, v ...interface{}) {
	log.Info().Msgf(base.displayName+" - "+format, v...)
}

func (base *BaseBad) LogWarn(format string, v ...interface{}) {
	log.Warn().Msgf(base.displayName+" - "+format, v...)
}

func (base *BaseBad) LogError(format string, v ...interface{}) {
	log.Error().Msgf(base.displayName+" - "+format, v...)
}
