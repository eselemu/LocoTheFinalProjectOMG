package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"dpip/api"
	"dpip/controller"
	"dpip/scheduler"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP API address")
	systemName := flag.String("system-name", "DPIP", "system name shown by /status")
	dataDir := flag.String("data-dir", "data/images", "directory used to store uploaded and filtered images")
	apiBaseURL := flag.String("api-base-url", "http://localhost:8080", "API URL shared with workers")
	user := flag.String("user", "user", "login username")
	password := flag.String("password", "password", "login password")
	flag.Parse()

	ctrl, err := controller.New(controller.Config{
		SystemName: *systemName,
		DataDir:    *dataDir,
		APIBaseURL: *apiBaseURL,
		User:       *user,
		Password:   *password,
	})
	if err != nil {
		log.Fatalf("controller setup failed: %v", err)
	}

	sched := scheduler.New(ctrl, 5*time.Second)
	server := api.NewServer(ctrl, sched)

	log.Printf("DPIP server listening on %s", *addr)
	if err := http.ListenAndServe(*addr, server.Routes()); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}
