package __

import (
	"fmt"
	"net/http"
	"time"

	bads "main/bads"
	config "main/config"

	mux "github.com/gorilla/mux"

	"github.com/rs/zerolog/log"
)

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Debug().Msgf("Processing a %s request for %s", r.Method, r.RequestURI)
		next.ServeHTTP(w, r)
	})
}

func ServerHttp() {

	port := "8088"

	r := mux.NewRouter()
	r.Use(loggingMiddleware)

	log.Info().Msgf("BadPod listening for HTTP on port %s", port)

	r.HandleFunc("/", handleGet).Methods("GET")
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

func handleGet(w http.ResponseWriter, r *http.Request) {
	config.GenerateHttpResponse(w)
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
