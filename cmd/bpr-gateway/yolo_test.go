package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestYolo(t *testing.T) {
	dir := t.TempDir()
	a, err := newIssuer("https://gateway.example", dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.enableReader(); err != nil {
		t.Fatal(err)
	}
	disabled := handler(a)
	if err := a.enableBeeper("yolo"); err != nil {
		t.Fatal(err)
	}
	h := handler(a)
	b := a.yolo.backend
	var calls []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth/introspect" {
			fmt.Fprint(w, `{"active":true,"scope":"read write"}`)
			return
		}
		if r.Method != "POST" || r.URL.RequestURI() != "/v0/mcp" || r.Header.Get("Authorization") != "Bearer internal" || r.Header.Get("Cookie") != "" {
			t.Error("unexpected upstream request")
		}
		var rpc struct{ Params struct{ Name string } }
		json.NewDecoder(r.Body).Decode(&rpc)
		calls = append(calls, rpc.Params.Name)
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Set-Cookie", "private=1")
		fmt.Fprint(w, "data: {}\n\n")
	}))
	defer upstream.Close()
	b.base = upstream.URL
	b.cliTarget = filepath.Join(dir, "target.json")
	if err := os.WriteFile(b.cliTarget, []byte(fmt.Sprintf(`{"type":"server","baseURL":%q,"auth":{"accessToken":"internal"}}`, b.base)), 0600); err != nil {
		t.Fatal(err)
	}
	for _, issuer := range []*issuer{a, a.reader, a.yolo} {
		data, _ := json.Marshal(grant{Client: "fixture", AccessHash: digest(issuer.permission), Expires: time.Now().Unix() + 60})
		if err := os.WriteFile(filepath.Join(issuer.dir, "grant.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(handler http.Handler, token, tool string, status int) {
		t.Helper()
		r := httptest.NewRequest("POST", "https://gateway.example/yolo/mcp?ignored=1", strings.NewReader(fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":{}}}`, tool)))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Cookie", "client=1")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != status || w.Header().Get("Set-Cookie") != "" {
			t.Fatalf("unexpected response %d", w.Code)
		}
		if status == 200 && w.Body.String() != "data: {}\n\n" {
			t.Fatal("lost SSE data")
		}
	}
	run(disabled, "beeper:full", "delete_message", 404)
	run(h, "beeper:read", "send_message", 401)
	run(h, "dot:probe", "send_message", 401)
	run(h, "beeper:full", "send_message", 200)
	run(h, "beeper:full", "delete_message", 200)
	r := httptest.NewRequest("POST", "/", nil)
	r.SetPathValue("action", "revoke")
	a.yolo.manage(httptest.NewRecorder(), r)
	run(h, "beeper:full", "send_message", 401)
	if strings.Join(calls, ",") != "send_message,delete_message" || !a.valid("Bearer dot:probe") || a.reader.readGrant().Client == "" {
		t.Fatal("grant isolation failed")
	}
}
