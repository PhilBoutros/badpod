package server

import (
	"fmt"
	"net/http"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/PhilBoutros/badpod/internal/badpod/bads"
	"github.com/PhilBoutros/badpod/internal/badpod/config"
	"github.com/PhilBoutros/badpod/internal/badpod/events"
)

const defaultRootResponse = `BadPod is running!`
const contentTypeText = `text/plain`
const contentTypeJSON = `application/json`

// rootReply is what "/" answers. A config change stores a new one, so the
// handlers never see a body and content type from different configs.
type rootReply struct {
	body        string
	contentType string
}

var root atomic.Pointer[rootReply]

func init() {
	root.Store(&rootReply{body: defaultRootResponse, contentType: contentTypeText})
	config.AddConfigWatcher(onConfigChange)
}

func onConfigChange() {
	body, isJson := config.GetStringOrJson("general.rootResponse", defaultRootResponse)
	reply := &rootReply{body: body, contentType: contentTypeText}
	if isJson {
		reply.contentType = contentTypeJSON
	}
	root.Store(reply)
}

// logged wraps a route's handler so each request to it is reported as an
// event. Requests that match no route aren't.
func logged(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		events.Emit(events.Event{Type: events.HTTPRequest, Fields: map[string]any{"method": r.Method, "path": r.RequestURI}})
		next(w, r)
	})
}

func ServerHttp() {

	port := "8088"

	mux := http.NewServeMux()

	events.Emit(events.Event{Type: events.ServerListening, Fields: map[string]any{"port": port}})

	// GET also matches HEAD. Any other method on these paths gets 405.
	mux.Handle("GET /{$}", logged(handleRoot))
	mux.Handle("GET /info", logged(handleInfo))
	mux.Handle("GET /probe/ready", logged(handleReady))
	mux.Handle("GET /probe/live", logged(handleLive))
	mux.HandleFunc("GET /", handleNotFound)

	srv := &http.Server{
		Handler:      mux,
		Addr:         ":" + port,
		WriteTimeout: 60 * time.Second,
		ReadTimeout:  60 * time.Second,
	}

	err := srv.ListenAndServe()
	if err != nil {
		panic(err)
	}
}

func handleRoot(w http.ResponseWriter, r *http.Request) {
	reply := root.Load()
	w.Header().Add("Content-Type", reply.contentType)
	fmt.Fprint(w, reply.body)
}

func handleInfo(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintf(w, "runtime.GOMAXPROCS(0) is: %d", runtime.GOMAXPROCS(0))
}

func handleReady(w http.ResponseWriter, r *http.Request) {

	if bads.IsContainerReady() {
		fmt.Fprintf(w, "Ready")
	} else {
		w.WriteHeader(404)
	}
}

func handleLive(w http.ResponseWriter, r *http.Request) {
	if bads.IsContainerLive() {
		fmt.Fprintf(w, "Live")
	} else {
		w.WriteHeader(404)
	}
}

func handleNotFound(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(404)
	fmt.Fprintf(w, "Not Found")
}
