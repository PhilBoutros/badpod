package base

import (
	"maps"
	"sync"
	"time"

	"github.com/PhilBoutros/badpod/internal/badpod/config"
	"github.com/PhilBoutros/badpod/internal/badpod/events"
)

const maxDuration time.Duration = 1<<63 - 1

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

// ActiveActor is optional for a TimedBad's concrete bad, for one that works
// all the time it's enabled, not only while it's bad. Active(true) means start
// or carry on with the latest settings Verify accepted: it is called when the
// bad becomes active and again after every accepted config while it stays
// active. Active(false) means stop everything. A bad is active while its
// settings are valid and it is either bad now, or enabled with no limit
// reached; so the last spell runs to its end before Active(false), which
// always comes after BeGood. Called on the bad's own goroutine.
type ActiveActor interface {
	Active(on bool)
}

// StatusConfigActor is optional for any concrete bad. StatusConfig returns the
// config to report in the bad's status, log lines and dashboard events in
// place of the full config, for a bad whose config can be too long to send.
// It must not change config, and must return a map the caller can keep.
type StatusConfigActor interface {
	StatusConfig(config map[string]any) map[string]any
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

	// statusConfig is the concrete bad's StatusConfig, or nil. Set by attach
	// before the bad's goroutine reads any settings.
	statusConfig func(map[string]any) map[string]any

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

// attach picks up the optional hooks the concrete bad implements. Each kind's
// Go calls it first.
func (base *BaseBad) attach(ba any) {
	if sc, ok := ba.(StatusConfigActor); ok {
		base.statusConfig = sc.StatusConfig
	}
}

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
// turns the bad off, reporting it as bad.misconfigured.
func (base *BaseBad) setConfigError(err error) {
	if err == nil {
		base.configError = ""
		return
	}
	base.configError = err.Error()
	base.Chance = 0
	b := base.ident()
	b.ConfigError = base.configError
	events.Emit(events.Event{Type: events.BadMisconfigured, Bad: &b})
}

// configured reports accepted settings as bad.configured, with the status
// fields f. Call it after verify; it does nothing for a misconfigured bad,
// which setConfigError has reported already.
func (base *BaseBad) configured(f statusFields) {
	if base.configError != "" {
		return
	}
	b := base.info(f)
	events.Emit(events.Event{Type: events.BadConfigured, Bad: &b})
}

// chanceRolled reports a roll of the chance as bad.chance, with the status
// fields f after the roll.
func (base *BaseBad) chanceRolled(hit bool, f statusFields) {
	b := base.info(f)
	events.Emit(events.Event{Type: events.BadChance, Bad: &b, Fields: map[string]any{"hit": hit}})
}

// ident is the part of a status that names the bad.
func (base *BaseBad) ident() events.BadInfo {
	return events.BadInfo{Name: base.name, DisplayName: base.displayName, Kind: base.kind}
}

// Note reports something only this bad knows, as bad.note: msg is a short
// fixed text, and the values go in fields. Safe to call from any goroutine.
func (base *BaseBad) Note(level events.Level, msg string, fields map[string]any) {
	b := base.ident()
	events.Emit(events.Event{Type: events.BadNote, Bad: &b, Level: level, Message: msg, Fields: fields})
}

// Target reports the amount this bad will aim for, such as "500m" or "40Mi",
// as bad.target.
func (base *BaseBad) Target(target string) {
	b := base.ident()
	events.Emit(events.Event{Type: events.BadTarget, Bad: &b, Fields: map[string]any{"target": target}})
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

// info builds this bad's status from f, without recording it.
func (base *BaseBad) info(f statusFields) events.BadInfo {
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
		if base.statusConfig != nil {
			info.Config = base.statusConfig(base.Config)
		} else {
			info.Config = maps.Clone(base.Config)
		}
	}
	return info
}

// updateStatus records this bad's current status, tells the event sender it
// changed, and returns a copy. Only the bad's own goroutine calls it.
func (base *BaseBad) updateStatus(f statusFields) events.BadInfo {
	info := base.info(f)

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
