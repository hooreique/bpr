package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type reply struct {
	ID   string `json:"id"`
	Time string `json:"utc"`
}

func handler() http.Handler {
	s := mcp.NewServer(&mcp.Implementation{Name: "bpr", Version: "0.1.0"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "bpr_ping", Description: "Test BPR connectivity. Returns a fresh UUID and UTC timestamp.", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}},
		func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, reply, error) {
			return nil, reply{uuid.NewString(), time.Now().UTC().Format(time.RFC3339Nano)}, nil
		})
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if origin := r.Header.Get("Origin"); origin != "" && origin != "https://"+r.Host {
			w.WriteHeader(403)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 65536)
		h.ServeHTTP(w, r)
	})
	return mux
}

func main() {
	port := flag.Int("port", 3003, "Loopback HTTP port")
	flag.Parse()
	s := http.Server{Addr: fmt.Sprintf("127.0.0.1:%d", *port), Handler: handler(), ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
	log.Fatal(s.ListenAndServe())
}
