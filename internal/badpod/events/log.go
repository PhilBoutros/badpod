package events

import (
	"strings"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

// zerologLevels maps event levels to zerolog's.
var zerologLevels = map[Level]zerolog.Level{
	LevelDebug: zerolog.DebugLevel,
	LevelInfo:  zerolog.InfoLevel,
	LevelWarn:  zerolog.WarnLevel,
	LevelError: zerolog.ErrorLevel,
}

// SetLogLevel sets the global log level from the config's
// general.logging.level (DEBUG, INFO, WARN or ERROR; anything else means
// INFO) and reports it. The report is logged under whichever of the old and
// new levels shows more, so a switch to ERROR still says so.
func SetLogLevel(level string) {
	level = strings.ToUpper(strings.TrimSpace(level))
	l := zerolog.InfoLevel
	switch level {
	case "DEBUG":
		l = zerolog.DebugLevel
	case "WARN":
		l = zerolog.WarnLevel
	case "ERROR":
		l = zerolog.ErrorLevel
	default:
		level = "INFO"
	}
	e := Event{Type: LoggingLevel, Fields: map[string]any{"logLevel": level}}
	if l > zerolog.GlobalLevel() {
		Emit(e)
		zerolog.SetGlobalLevel(l)
		return
	}
	zerolog.SetGlobalLevel(l)
	Emit(e)
}

// logEvent writes the event's log line, if its route logs it.
//
// Every line has the same shape: an "event" field with the type, a fixed
// message per type ("<Display Name>: <phrase>" for a bad, "BadPod: <phrase>"
// otherwise), and the values as fields named as in the event JSON.
func logEvent(e Event) {
	r, ok := routes[e.Type]
	if !ok {
		log.Warn().Str("event", e.Type).Msg("BadPod: unknown event type")
		return
	}
	level := r.level
	phrase := r.phrase
	switch {
	case e.Type == BadNote:
		phrase = e.Message
		if e.Level != levelNone {
			level = e.Level
		}
	case e.Type == BadConfigured && e.Bad != nil && e.Bad.Chance == 0:
		level = LevelDebug // a bad that is off
	}
	if level == levelNone {
		return
	}

	ev := log.WithLevel(zerologLevels[level]).Str("event", e.Type)
	prefix := "BadPod: "
	if e.Bad != nil {
		prefix = badFields(ev, e.Type, e.Bad) + ": "
	}
	if e.Type == Hello || e.Type == Goodbye {
		podFields(ev, e.Pod)
	}
	if e.ExitCode != nil {
		ev.Int("exitCode", *e.ExitCode)
	}
	if e.Reason != "" {
		ev.Str("reason", e.Reason)
	}
	if len(e.Fields) > 0 {
		ev.Fields(e.Fields)
	}
	ev.Msg(prefix + phrase)
}

// badFields adds a bad's fields to ev and returns the name to start the
// message with.
func badFields(ev *zerolog.Event, typ string, b *BadInfo) string {
	ev.Str("bad", b.Name)
	if b.Kind != "" {
		ev.Str("kind", b.Kind)
	}
	if b.State != "" {
		ev.Str("state", b.State)
		// Counters apply to bads that roll on an interval, and only mean
		// something on an event that carries the bad's full status.
		if b.Kind != KindStartup {
			ev.Int("badCount", b.BadCount).Int("chanceCount", b.ChanceCount)
			if b.BadLimit > 0 {
				ev.Int("badLimit", b.BadLimit)
			}
			if b.ChanceLimit > 0 {
				ev.Int("chanceLimit", b.ChanceLimit)
			}
		}
	}
	if typ == BadConfigured {
		ev.Int("chance", b.Chance)
		if b.Interval != "" {
			ev.Str("interval", b.Interval)
		}
		if b.Duration != "" {
			ev.Str("duration", b.Duration)
		}
		if len(b.Config) > 0 {
			ev.Interface("config", b.Config)
		}
	}
	if b.BadUntil != nil {
		ev.Time("badUntil", *b.BadUntil)
	}
	if b.NextChance != nil {
		ev.Time("nextChance", *b.NextChance)
	}
	if b.ConfigError != "" {
		ev.Str("configError", b.ConfigError)
	}
	if b.DisplayName != "" {
		return b.DisplayName
	}
	return b.Name
}

func podFields(ev *zerolog.Event, p PodInfo) {
	for _, f := range [][2]string{
		{"pod", p.Name}, {"namespace", p.Namespace}, {"node", p.Node}, {"ip", p.IP}, {"version", p.Version},
	} {
		if f[1] != "" {
			ev.Str(f[0], f[1])
		}
	}
}
