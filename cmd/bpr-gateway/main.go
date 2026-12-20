package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func handler(a *issuer, b *beeper) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	a.routes(mux, http.HandlerFunc(b.yoloMCP))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if origin := r.Header.Get("Origin"); origin != "" && origin != strings.TrimSuffix(a.base, prefix) {
			w.WriteHeader(403)
			return
		}
		limit := int64(65536)
		if r.URL.Path == protected {
			limit = 8 << 20
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		mux.ServeHTTP(w, r)
	})
}

func main() {
	port := flag.Int("port", 3003, "Loopback HTTP port")
	base := flag.String("issuer", "", "Public HTTPS origin for BPR Yolo")
	yolo := flag.Bool("yolo", false, "Enable full Beeper MCP access with separate OAuth approval")
	flag.Parse()
	if flag.NArg() > 0 {
		adminCommand(flag.Args())
		return
	}
	if !*yolo {
		log.Fatal("pass --yolo to enable full Beeper access")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	a, err := newIssuer(*base, filepath.Join(home, ".local", "state", "bpr"))
	if err != nil {
		log.Fatal(err)
	}
	if err := a.startAdmin(); err != nil {
		log.Fatal(err)
	}
	s := http.Server{Addr: fmt.Sprintf("127.0.0.1:%d", *port), Handler: handler(a, newBeeper(home)), ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
	log.Fatal(s.ListenAndServe())
}
