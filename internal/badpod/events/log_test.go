package events

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

// captureLog sends log lines to a buffer at the given level, and puts the
// global logger, level and sender back afterwards.
func captureLog(t *testing.T, level zerolog.Level) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	oldLogger, oldLevel := log.Logger, zerolog.GlobalLevel()
	log.Logger = zerolog.New(&buf)
	zerolog.SetGlobalLevel(level)
	defaultMu.Lock()
	oldSender, oldPod, oldURL := defaultSender, thisPod, dashboardURL
	defaultMu.Unlock()
	t.Cleanup(func() {
		log.Logger = oldLogger
		zerolog.SetGlobalLevel(oldLevel)
		setSender(oldSender, oldPod, oldURL)
	})
	return &buf
}

func setSender(s *Sender, pod PodInfo, url string) {
	defaultMu.Lock()
	defaultSender, thisPod, dashboardURL = s, pod, url
	defaultMu.Unlock()
}

func lines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if l == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("log line isn't JSON: %q", l)
		}
		out = append(out, m)
	}
	buf.Reset()
	return out
}

var testBad = BadInfo{Name: "highCpu", DisplayName: "High CPU", Kind: KindTimed, Chance: 50,
	State: StateBad, BadCount: 1, BadLimit: 3, ChanceCount: 2}

func TestEveryRouteLogsOneStandardLine(t *testing.T) {
	buf := captureLog(t, zerolog.DebugLevel)
	setSender(nil, PodInfo{Name: "badpod-1", Namespace: "ns", Version: "v2"}, "")

	wantLevel := map[Level]string{LevelDebug: "debug", LevelInfo: "info", LevelWarn: "warn", LevelError: "error"}
	for typ, r := range routes {
		e := Event{Type: typ}
		if strings.HasPrefix(typ, "bad.") || typ == Crashing {
			b := testBad
			e.Bad = &b
		}
		if typ == BadNote {
			e.Message = "allocating memory"
		}
		Emit(e)
		got := lines(t, buf)
		if r.level == levelNone {
			if len(got) != 0 {
				t.Errorf("%s: logged %v, want nothing", typ, got)
			}
			continue
		}
		if len(got) != 1 {
			t.Fatalf("%s: logged %d lines, want 1", typ, len(got))
		}
		l := got[0]
		if l["event"] != typ || l["level"] != wantLevel[r.level] {
			t.Errorf("%s: event %v level %v, want %s %s", typ, l["event"], l["level"], typ, wantLevel[r.level])
		}
		msg, _ := l["message"].(string)
		if e.Bad != nil {
			if !strings.HasPrefix(msg, "High CPU: ") || l["bad"] != "highCpu" || l["kind"] != KindTimed {
				t.Errorf("%s: bad line %v", typ, l)
			}
		} else if !strings.HasPrefix(msg, "BadPod: ") {
			t.Errorf("%s: message %q, want a BadPod: prefix", typ, msg)
		}
	}
}

func TestBadLineFields(t *testing.T) {
	buf := captureLog(t, zerolog.DebugLevel)
	setSender(nil, PodInfo{}, "")

	b := testBad
	Emit(Event{Type: BadStarted, Bad: &b})
	l := lines(t, buf)[0]
	if l["message"] != "High CPU: started being bad" || l["state"] != StateBad ||
		l["badCount"] != 1.0 || l["badLimit"] != 3.0 || l["chanceCount"] != 2.0 {
		t.Errorf("bad.started line %v", l)
	}
	if _, ok := l["chanceLimit"]; ok {
		t.Errorf("chanceLimit 0 should be left out: %v", l)
	}
	if _, ok := l["config"]; ok {
		t.Errorf("config belongs only on bad.configured: %v", l)
	}

	// Startup bads have no counters.
	s := BadInfo{Name: "delayReady", DisplayName: "Delay Ready", Kind: KindStartup, State: StateBad, Duration: "30s"}
	Emit(Event{Type: BadStarted, Bad: &s})
	if l := lines(t, buf)[0]; l["badCount"] != nil {
		t.Errorf("startup bad has counters: %v", l)
	}

	code := 44
	Emit(Event{Type: Crashing, Bad: &b, ExitCode: &code})
	if l := lines(t, buf)[0]; l["level"] != "warn" || l["exitCode"] != 44.0 {
		t.Errorf("crashing line %v", l)
	}

	m := BadInfo{Name: "logError", DisplayName: "Log Error", Kind: KindOneShot, ConfigError: `"duration" isn't used`}
	Emit(Event{Type: BadMisconfigured, Bad: &m})
	if l := lines(t, buf)[0]; l["level"] != "error" || l["configError"] != `"duration" isn't used` {
		t.Errorf("misconfigured line %v", l)
	}
}

func TestConfiguredIsDebugWhenOff(t *testing.T) {
	buf := captureLog(t, zerolog.DebugLevel)
	setSender(nil, PodInfo{}, "")

	on := BadInfo{Name: "highCpu", DisplayName: "High CPU", Kind: KindTimed, Chance: 10, Interval: "5s",
		Duration: "10s", State: StateIdle, Config: map[string]any{"cpu": "500m"}}
	Emit(Event{Type: BadConfigured, Bad: &on})
	l := lines(t, buf)[0]
	if l["level"] != "info" || l["chance"] != 10.0 || l["interval"] != "5s" || l["duration"] != "10s" {
		t.Errorf("configured line %v", l)
	}
	if c, _ := l["config"].(map[string]any); c["cpu"] != "500m" {
		t.Errorf("configured config %v", l["config"])
	}

	off := on
	off.Chance = 0
	Emit(Event{Type: BadConfigured, Bad: &off})
	if l := lines(t, buf)[0]; l["level"] != "debug" {
		t.Errorf("configured line for a bad that is off: %v", l)
	}
}

func TestNoteUsesItsOwnLevelAndFields(t *testing.T) {
	buf := captureLog(t, zerolog.DebugLevel)
	setSender(nil, PodInfo{}, "")

	b := BadInfo{Name: "highMemory", DisplayName: "High Memory", Kind: KindTimed}
	e := Event{Type: BadNote, Bad: &b, Level: LevelWarn, Message: "couldn't allocate memory",
		Fields: map[string]any{"error": "boom"}}
	Emit(e)
	l := lines(t, buf)[0]
	if l["level"] != "warn" || l["message"] != "High Memory: couldn't allocate memory" || l["error"] != "boom" {
		t.Errorf("note line %v", l)
	}

	// The log-only fields never reach the dashboard.
	body, _ := json.Marshal(e)
	for _, s := range []string{"couldn't allocate", "boom", "level"} {
		if bytes.Contains(body, []byte(s)) {
			t.Errorf("sent JSON contains %q: %s", s, body)
		}
	}
}

func TestPodLinesCarryPodFields(t *testing.T) {
	buf := captureLog(t, zerolog.InfoLevel)
	setSender(nil, PodInfo{Name: "badpod-1", Namespace: "ns", Node: "n1", IP: "10.0.0.1", Version: "v2"}, "http://dash/api/events")

	Emit(Event{Type: Hello})
	l := lines(t, buf)[0]
	if l["message"] != "BadPod: started" || l["pod"] != "badpod-1" || l["namespace"] != "ns" ||
		l["node"] != "n1" || l["ip"] != "10.0.0.1" || l["version"] != "v2" || l["dashboard"] != "http://dash/api/events" {
		t.Errorf("hello line %v", l)
	}
	EmitSync(Event{Type: Goodbye, Reason: "terminated"}, time.Millisecond)
	if l := lines(t, buf)[0]; l["message"] != "BadPod: stopping" || l["reason"] != "terminated" || l["pod"] != "badpod-1" {
		t.Errorf("goodbye line %v", l)
	}
}

func TestOnlyDashboardTypesAreSent(t *testing.T) {
	captureLog(t, zerolog.DebugLevel)
	s := NewSender("http://127.0.0.1:1", PodInfo{Name: "p"}) // nothing drains the queue
	setSender(s, PodInfo{Name: "p"}, s.url)

	var want []string
	for typ, r := range routes {
		if r.dashboard {
			want = append(want, typ)
		}
		Emit(Event{Type: typ})
	}
	Emit(Event{Type: "no.such.type"})

	var got []string
	for len(s.queue) > 0 {
		got = append(got, (<-s.queue).Type)
	}
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("sent %v, want %v", got, want)
	}
}

func TestUnknownTypeIsLoggedAsWarning(t *testing.T) {
	buf := captureLog(t, zerolog.InfoLevel)
	setSender(nil, PodInfo{}, "")
	Emit(Event{Type: "no.such.type"})
	if l := lines(t, buf); len(l) != 1 || l[0]["level"] != "warn" || l[0]["event"] != "no.such.type" {
		t.Errorf("unknown type logged %v", l)
	}
}

func TestLogLevelNeverStopsTheDashboard(t *testing.T) {
	buf := captureLog(t, zerolog.ErrorLevel)
	got := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var e Event
		json.NewDecoder(r.Body).Decode(&e)
		got <- e.Type
	}))
	defer srv.Close()
	s := NewSender(srv.URL, PodInfo{Name: "p"})
	go s.run()
	setSender(s, PodInfo{Name: "p"}, s.url)

	b := testBad
	Emit(Event{Type: BadStarted, Bad: &b})
	select {
	case typ := <-got:
		if typ != BadStarted {
			t.Fatalf("dashboard got %s", typ)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("dashboard never got bad.started at log level ERROR")
	}
	if buf.Len() != 0 {
		t.Errorf("logged at level ERROR: %s", buf)
	}
}

func TestSetLogLevel(t *testing.T) {
	buf := captureLog(t, zerolog.InfoLevel)
	setSender(nil, PodInfo{}, "")
	for in, want := range map[string]zerolog.Level{
		"DEBUG": zerolog.DebugLevel, "warn": zerolog.WarnLevel, "ERROR": zerolog.ErrorLevel, "nonsense": zerolog.InfoLevel,
	} {
		SetLogLevel(in)
		if zerolog.GlobalLevel() != want {
			t.Errorf("SetLogLevel(%q) = %v, want %v", in, zerolog.GlobalLevel(), want)
		}
	}
	SetLogLevel("ERROR")
	if l := lines(t, buf); len(l) == 0 || l[len(l)-1]["logLevel"] != "ERROR" {
		t.Errorf("a switch to ERROR wasn't logged: %v", l)
	}
	SetLogLevel("INFO")
	if l := lines(t, buf); len(l) == 0 || l[len(l)-1]["level"] != "info" || l[len(l)-1]["logLevel"] != "INFO" ||
		l[len(l)-1]["event"] != LoggingLevel {
		t.Errorf("logging.level lines %v", l)
	}
}
