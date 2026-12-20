package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type reply struct {
	ID   string `json:"id"`
	Time string `json:"utc"`
}

func handler(a *issuer) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	mux.Handle("/mcp", probe("bpr_ping"))
	if a != nil {
		a.routes(mux, probe("bpr_oauth_ping"))
		if a.yolo != nil {
			a.yolo.routes(mux, http.HandlerFunc(a.yolo.backend.yoloMCP))
		}
		if a.reader != nil {
			a.reader.routes(mux, a.reader.backend.tools())
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if origin := r.Header.Get("Origin"); origin != "" && (a == nil || origin != a.base) {
			w.WriteHeader(403)
			return
		}
		limit := int64(65536)
		if r.URL.Path == "/yolo/mcp" {
			limit = 8 << 20
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		mux.ServeHTTP(w, r)
	})
}

func probe(name string) http.Handler {
	s := mcp.NewServer(&mcp.Implementation{Name: "bpr", Version: "0.1.0"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: name, Description: "Test BPR connectivity. Returns a fresh UUID and UTC timestamp.", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}},
		func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, reply, error) {
			return nil, reply{uuid.NewString(), time.Now().UTC().Format(time.RFC3339Nano)}, nil
		})
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	return h
}

func main() {
	port := flag.Int("port", 3003, "Loopback HTTP port")
	base := flag.String("issuer", "", "HTTPS issuer for OAuth probe")
	read := flag.Bool("read", false, "Enable the separately authorized test chat endpoint")
	useCLI := flag.Bool("use-cli-token", false, "Use the local server target credential, which can include write access")
	yolo := flag.Bool("yolo", false, "Enable full Beeper MCP access with separate OAuth approval")
	flag.Parse()
	if flag.NArg() > 0 {
		adminCommand(flag.Args())
		return
	}
	var a *issuer
	if *base != "" {
		home, err := os.UserHomeDir()
		if err != nil {
			log.Fatal(err)
		}
		a, err = newIssuer(*base, filepath.Join(home, ".local", "state", "bpr"))
		if err != nil {
			log.Fatal(err)
		}
		if *yolo {
			if err := a.enableBeeper("yolo"); err != nil {
				log.Fatal(err)
			}
			a.yolo.backend.cliTarget = filepath.Join(home, ".beeper", "targets", "server.json")
		}
		if *read {
			if err := a.enableReader(); err != nil {
				log.Fatal(err)
			}
			if *useCLI {
				a.reader.backend.cliTarget = filepath.Join(home, ".beeper", "targets", "server.json")
			}
		}
		if err := a.startAdmin(); err != nil {
			log.Fatal(err)
		}
	}
	s := http.Server{Addr: fmt.Sprintf("127.0.0.1:%d", *port), Handler: handler(a), ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
	log.Fatal(s.ListenAndServe())
}
