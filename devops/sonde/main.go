// sonde measures one domain on demand, as a relevé of the Observatoire
// measures 115: whether its front door takes the hybrid post-quantum key
// exchange, its TLS versions, certificate, HSTS and network, and how its mail
// travels (MTA-STS, DANE, DNSSEC, DMARC, SPF). The Observatoire's page
// /tester asks it, server to server; it is not reachable from outside the
// cluster.
//
// It connects where a stranger's name says: only to public addresses (net.go),
// a few probes at a time, each bounded in time. Nothing is logged and nothing
// is kept: the page keeps the result for a day, in its own cache.
package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"time"
)

// At most this many domains measured at once; the next ones wait their turn
// for a few seconds, then are told to come back.
const parallel = 3

func handler(probe func(context.Context, string) Result) http.Handler {
	slots := make(chan struct{}, parallel)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.HandleFunc("GET /sonde", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		domain, err := normalize(r.URL.Query().Get("domaine"))
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"erreur": err.Error()})
			return
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		case <-time.After(5 * time.Second):
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]string{"erreur": "trop de mesures en cours, réessayez dans une minute"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		defer cancel()
		_ = json.NewEncoder(w).Encode(probe(ctx, domain))
	})
	return mux
}

func main() {
	srv := &http.Server{
		Addr:              ":8080",
		Handler:           handler(Probe),
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       30 * time.Second,
		ErrorLog:          log.New(discard{}, "", 0),
	}
	log.Fatal(srv.ListenAndServe())
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }
