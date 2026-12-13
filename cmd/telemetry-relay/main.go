// Command telemetry-relay serves the optional downloader telemetry collector.
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/telemetry"
)

func main() {
	h, err := telemetry.Relay(os.Getenv("GA4_MEASUREMENT_ID"), os.Getenv("GA4_API_SECRET"), os.Getenv("METRIKA_COUNTER_ID"), os.Getenv("METRIKA_MEASUREMENT_SECRET"))
	if err != nil {
		log.Fatal(err)
	}
	addr := os.Getenv("TELEMETRY_LISTEN")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	server := &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 4 * time.Second, WriteTimeout: 12 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	log.Fatal(server.ListenAndServe())
}
