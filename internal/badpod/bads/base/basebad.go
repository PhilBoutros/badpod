package base

import (
	"maps"
	"sync"
	"time"

	"github.com/PhilBoutros/badpod/internal/badpod/config"
	"github.com/PhilBoutros/badpod/internal/badpod/events"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

const maxDuration time.Duration = 1<<63 - 1

func init() {
	zerolog.SetGlobalLevel(zerolog.InfoLevel)
}

// BadActor is what the registry (package bads) needs from every bad.
type BadActor interface {
	Name() string
	DisplayName() string
	// Configure reads this bad's settings from config key (e.g.
	// "bads.logError"), checks them for its kind, and hands them to the
	// bad's goroutine.
	Configure(key string)
	// Status returns the bad's latest status, and whether it belongs on the
	// dashboard: enabled (chance above 0) or misconfigured.
	Status() (status events.BadInfo, listed bool)
	Go()
}

// OneShotActor is what a OneShotBad, or a one-shot StartupBad, calls on the
// concrete bad. Verify checks the bad's own config map and environment; an
// error marks the bad misconfigured.
type OneShotActor interface {
	Verify() error
	BeBad()
}

// TimedActor is what a TimedBad, or a StartupBad, calls on the concrete bad.
type TimedActor interface {
	OneShotActor
	BeGood()
}

// BaseBad holds what every kind of bad shares.
type BaseBad struct {
	name        string
	displayName string
	kind        string

	// Chance and Config come from the bad's settings. A misconfigured bad
	// has Chance 0.
	Chance int
	Config map[string]interface{}

	// configError is why the latest settings were rejected, or "".
	configError string

	// Latest status for dashboard snapshots. The bad's own goroutine writes
	// it; Status reads it from other goroutines.
	statusMu sync.Mutex
	status   events.BadInfo
	listed   bool
}

func newBaseBad(name, displayName, kind string) BaseBad {
	return BaseBad{name: name, displayName: displayName, kind: kind}
}

func (base *BaseBad) Name() string        { return base.name }
func (base *BaseBad) DisplayName() string { return base.displayName }

// readSettings returns the raw settings at key, or nil when the config file
// has none for this bad (it is then simply off).
func readSettings(key string) any {
	raw, ok := config.Raw(key)
	if !ok {
		return nil
	}
	return raw
}

// setConfigError records why the settings were rejected ("" clears it) and
// turns the bad off. It logs the problem at ERROR.
func (base *BaseBad) setConfigError(err error) {
	if err == nil {
		base.configError = ""
		return
	}
	base.configError = err.Error()
	base.Chance = 0
	base.LogError("misconfigured, disabled: %s", base.configError)
}

// verify runs the concrete bad's Verify when the bad is enabled.
func (base *BaseBad) verify(ba OneShotActor) {
	if base.configError == "" && base.Chance > 0 {
		base.setConfigError(ba.Verify())
	}
}

// statusFields is what a kind of bad adds to its status.
type statusFields struct {
	state                                        string
	interval, duration                           time.Duration
	badCount, badLimit, chanceCount, chanceLimit int
	nextChance, badUntil                         time.Time
}

// updateStatus records this bad's current status, tells the event sender it
// changed, and returns a copy. Only the bad's own goroutine calls it.
func (base *BaseBad) updateStatus(f statusFields) events.BadInfo {
	info := events.BadInfo{
		Name:        base.name,
		DisplayName: base.displayName,
		Kind:        base.kind,
		Chance:      base.Chance,
		BadCount:    f.badCount,
		BadLimit:    f.badLimit,
		ChanceCount: f.chanceCount,
		ChanceLimit: f.chanceLimit,
		State:       f.state,
		ConfigError: base.configError,
		NextChance:  timePtr(f.nextChance),
		BadUntil:    timePtr(f.badUntil),
	}
	if base.configError != "" {
		info.State = events.StateMisconfigured
	}
	if f.interval > 0 {
		info.Interval = f.interval.String()
	}
	if f.duration > 0 {
		info.Duration = f.duration.String()
	}
	if len(base.Config) > 0 {
		info.Config = maps.Clone(base.Config)
	}

	base.statusMu.Lock()
	info.LastStarted, info.LastStopped = base.status.LastStarted, base.status.LastStopped
	base.status = info
	base.listed = base.Chance > 0 || base.configError != ""
	base.statusMu.Unlock()

	events.MarkChanged()
	return info
}

func timePtr(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	t = t.UTC()
	return &t
}

// markStarted and markStopped record when this bad last started (or fired)
// and stopped. Call them before updateStatus.
func (base *BaseBad) markStarted() {
	now := time.Now().UTC()
	base.statusMu.Lock()
	base.status.LastStarted = &now
	base.statusMu.Unlock()
}

func (base *BaseBad) markStopped() {
	now := time.Now().UTC()
	base.statusMu.Lock()
	base.status.LastStopped = &now
	base.statusMu.Unlock()
}

// Status returns a copy of this bad's latest status, and whether it belongs
// on the dashboard. Safe to call from any goroutine.
func (base *BaseBad) Status() (events.BadInfo, bool) {
	base.statusMu.Lock()
	defer base.statusMu.Unlock()
	return base.status, base.listed
}

// emitCrashing tells the dashboard a crash bad is about to exit the process.
func emitCrashing(status events.BadInfo, exitCode int) {
	status.State = events.StateDone
	events.EmitSync(events.Event{Type: events.Crashing, Bad: &status, ExitCode: &exitCode}, crashTimeout)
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
