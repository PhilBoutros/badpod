package __

import (
	"fmt"
	"net/http"
	"time"

	config "main/config"

	mux "github.com/gorilla/mux"
)

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Println(r.RequestURI)
		next.ServeHTTP(w, r)
	})
}

func ServerHttp() {

	port := "8082"

	r := mux.NewRouter()
	r.Use(loggingMiddleware)

	fmt.Printf("BadPod listening on port %s\n", port)

	r.HandleFunc("/", handleGet).Methods("GET")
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
	fmt.Fprintf(w, "%s %d", config.GetHttpText(), config.GetStartupCrash().Chance)
}

func handleNotFound(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(404)
	fmt.Fprintf(w, "Not Found")
}
