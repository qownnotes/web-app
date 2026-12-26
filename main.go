package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/gorilla/mux"
)

var addr = flag.String("addr", ":8080", "http service address")

func main() {
	flag.Parse()
	go h.run()

	server := http.Server{
		Addr:              *addr,
		Handler:           newRouter(),
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}
	if err := server.ListenAndServe(); err != nil {
		log.Fatal("ListenAndServe: ", err)
	}
}

func newRouter() *mux.Router {
	r := mux.NewRouter()
	// Handle websocket
	// This handler needs to be first so that the PathPrefix isn't blocking it
	r.HandleFunc("/ws/clipboard-pair", func(w http.ResponseWriter, r *http.Request) {
		serveWs(w, r, "", true)
	}).Methods(http.MethodGet)
	r.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		serveWs(w, r, "", false)
	}).Methods(http.MethodGet)
	r.HandleFunc("/ws/{room:[0-9a-zA-Z]{1,128}}", func(w http.ResponseWriter, r *http.Request) {
		vars := mux.Vars(r)
		room := vars["room"]
		serveWs(w, r, room, false)
	}).Methods(http.MethodGet)

	// Handle static files (web page)
	fs := http.FileServer(http.Dir("web/dist"))
	r.PathPrefix("/").Handler(fs)
	return r
}
