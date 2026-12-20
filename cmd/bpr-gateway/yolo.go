package main

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net/http"
)

// Beeper Server exposes a stateless Streamable HTTP MCP endpoint. Preserve its
// native schemas, tool annotations and SSE responses. Neither side supplies
// HTTP headers, paths or credentials to the other.
func (b *beeper) yoloMCP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if media != "application/json" {
		w.WriteHeader(415)
		return
	}
	data, err := io.ReadAll(r.Body)
	if err != nil {
		w.WriteHeader(413)
		return
	}
	var rpc struct{ JSONRPC, Method string }
	if json.Unmarshal(data, &rpc) != nil || rpc.JSONRPC != "2.0" {
		w.WriteHeader(400)
		return
	}
	switch rpc.Method {
	case "initialize", "notifications/initialized", "notifications/cancelled", "ping", "tools/list", "tools/call":
	default:
		w.WriteHeader(400)
		return
	}
	token, err := b.credential(r.Context())
	if err != nil {
		w.WriteHeader(503)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, b.base+"/v0/mcp", bytes.NewReader(data))
	if err != nil {
		w.WriteHeader(503)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+token)
	if v := r.Header.Get("MCP-Protocol-Version"); v != "" {
		req.Header.Set("MCP-Protocol-Version", v)
	}
	res, err := b.client.Do(req)
	if err != nil {
		w.WriteHeader(503)
		return
	}
	defer res.Body.Close()
	if res.StatusCode == 202 || res.StatusCode == 204 {
		w.WriteHeader(res.StatusCode)
		return
	}
	format, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if res.StatusCode != 200 || (format != "text/event-stream" && format != "application/json") {
		w.WriteHeader(502)
		return
	}
	w.Header().Set("Content-Type", format)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(200)
	if rpc.Method == "tools/list" {
		copyToolList(w, res.Body, format)
		return
	}
	io.Copy(w, res.Body)
}
