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

	mux "github.com/gorilla/mux"
)

const DEFAULT_ROOT_RESPONSE = `BadPod is running!`
const CONTENT_TYPE_TEXT = `text/plain`
const CONTENT_TYPE_JSON = `application/json`

// rootReply is what "/" answers. A config change stores a new one, so the
// handlers never see a body and content type from different configs.
type rootReply struct {
	body        string
	contentType string
}

var root atomic.Pointer[rootReply]

func init() {
	root.Store(&rootReply{body: DEFAULT_ROOT_RESPONSE, contentType: CONTENT_TYPE_TEXT})
	config.AddConfigWatcher(onConfigChange)
}

func onConfigChange() {
	body, isJson := config.GetStringOrJson("general.rootResponse", DEFAULT_ROOT_RESPONSE)
	reply := &rootReply{body: body, contentType: CONTENT_TYPE_TEXT}
	if isJson {
		reply.contentType = CONTENT_TYPE_JSON
	}
	root.Store(reply)
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		events.Emit(events.Event{Type: events.HTTPRequest, Fields: map[string]any{"method": r.Method, "path": r.RequestURI}})
		next.ServeHTTP(w, r)
	})
}

func ServerHttp() {

	port := "8088"

	r := mux.NewRouter()
	r.Use(loggingMiddleware)

	events.Emit(events.Event{Type: events.ServerListening, Fields: map[string]any{"port": port}})

	r.HandleFunc("/", handleRoot).Methods("GET")
	r.HandleFunc("/info", handleInfo).Methods("GET")
	r.HandleFunc("/probe/ready", handleReady).Methods("GET")
	r.HandleFunc("/probe/live", handleLive).Methods("GET")
	r.NotFoundHandler = http.HandlerFunc(handleNotFound)

	srv := &http.Server{
		Handler:      r,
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
