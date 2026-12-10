package events

// Event types. Every type has a route in routes below, which says whether
// it is logged and whether it is sent to the dashboard.
const (
	// The BadPod process.
	Hello     = "hello"     // BadPod started
	Heartbeat = "heartbeat" // the status of every bad, every few seconds
	Goodbye   = "goodbye"   // BadPod is stopping
	Crashing  = "crashing"  // a crash bad is about to exit the process

	// A bad being bad.
	BadStarted  = "bad.started"  // a timed or startup bad started being bad
	BadExtended = "bad.extended" // a hit while bad moved its end later
	BadStopped  = "bad.stopped"  // a timed or startup bad stopped being bad
	BadFired    = "bad.fired"    // a one-shot bad did its thing

	// A bad's settings and workings.
	BadChance        = "bad.chance"        // a bad rolled its chance
	BadConfigured    = "bad.configured"    // a bad accepted new settings
	BadMisconfigured = "bad.misconfigured" // a bad rejected its settings
	BadTarget        = "bad.target"        // a bad worked out its target amount
	BadLog           = "bad.log"           // something only one bad knows about

	// BadPod's own workings.
	BadsStarting    = "bads.starting"    // every bad's goroutine is starting
	ConfigChanged   = "config.changed"   // the config file changed
	LoggingLevel    = "logging.level"    // the log level was set
	ServerListening = "server.listening" // the HTTP server is listening
	HTTPRequest     = "http.request"     // the HTTP server got a request
)

// Level is the log level of an event. The zero value means "not logged" in a
// route, and "use the route's level" on an Event.
type Level int8

const (
	levelNone Level = iota
	LevelDebug
	LevelInfo
	LevelWarn
	LevelError
)

// route says what happens to one type of event.
type route struct {
	level     Level  // levelNone: not logged
	dashboard bool   // sent to the dashboard
	phrase    string // the log message, after "<Display Name>: " or "BadPod: "
}

// routes lists every event type. Emit logs and sends each event as its route
// says. A type missing here is a programming error: it is logged at WARN and
// not sent.
var routes = map[string]route{
	Hello:       {LevelInfo, true, "started"},
	Heartbeat:   {levelNone, true, ""},
	Goodbye:     {LevelInfo, true, "stopping"},
	Crashing:    {LevelWarn, true, "exiting the process"},
	BadStarted:  {LevelInfo, true, "started being bad"},
	BadExtended: {LevelInfo, true, "bad time extended"},
	BadStopped:  {LevelInfo, true, "stopped being bad"},
	BadFired:    {LevelInfo, true, "fired"},

	BadChance:        {LevelDebug, false, "rolled its chance"},
	BadConfigured:    {LevelInfo, false, "configured"}, // DEBUG when the bad is off
	BadMisconfigured: {LevelError, false, "misconfigured, disabled"},
	BadTarget:        {LevelInfo, false, "target set"},
	BadLog:           {LevelInfo, false, ""}, // the bad sets the level and message
	BadsStarting:     {LevelDebug, false, "starting bads"},
	ConfigChanged:    {LevelInfo, false, "config file changed"},
	LoggingLevel:     {LevelInfo, false, "log level set"},
	ServerListening:  {LevelInfo, false, "listening for HTTP"},
	HTTPRequest:      {LevelDebug, false, "HTTP request"},
}
