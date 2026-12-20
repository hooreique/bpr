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

func TestReader(t *testing.T) {
	dir := t.TempDir()
	put := func(name, value string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put("room", "!allowed:test")
	put("beeper.token", "fixture")
	a, err := newIssuer("https://example.org", dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.enableReader(); err != nil {
		t.Fatal(err)
	}
	b := a.reader.backend
	calls := 0
	granted := "read"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		switch r.Method + " " + r.URL.Path {
		case "POST /oauth/introspect":
			if r.FormValue("token") != "fixture" {
				t.Error("bad introspection")
			}
			fmt.Fprintf(w, `{"active":true,"scope":%q}`, granted)
		case "GET /v1/chats/!allowed:test/messages":
			if r.Header.Get("Authorization") != "Bearer fixture" || r.URL.RawQuery != "" {
				t.Error("bad request")
			}
			fmt.Fprint(w, `{"items":[
 {"chatID":"!allowed:test","timestamp":"2026-01-01T00:00:00Z","id":"old","text":"old"},
 {"chatID":"!allowed:test","timestamp":"2026-01-02T00:00:00Z","id":"new","text":"hello","senderName":"test","senderID":"private"},
 {"chatID":"!other:test","timestamp":"2026-01-03T00:00:00Z","id":"other","text":"private"},
 {"chatID":"!allowed:test","timestamp":"2026-01-04T00:00:00Z","id":"image","text":"private","attachments":[{}]},
 {"chatID":"!allowed:test","timestamp":"2026-01-05T00:00:00Z","id":"removed","text":"private","isDeleted":true}
 ]}`)
		default:
			t.Error("unexpected upstream path")
		}
	}))
	defer server.Close()
	b.base = server.URL
	h := handler(a)
	id := b.opaque("!allowed:test")
	request := func(token string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "https://example.org/read/mcp", strings.NewReader(fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"bpr_messages","arguments":{"id":%q}}}`, id)))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		r.Header.Set("Authorization", "Bearer "+token)
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("status %d", w.Code)
		}
		return w.Body.String()
	}
	save := func(name, token, room string) {
		data, _ := json.Marshal(grant{AccessHash: digest(token), Room: room, Expires: time.Now().Unix() + 60})
		put(name, string(data))
	}
	save("grant.json", "probe", "")
	save("read/grant.json", "read", id)
	request("probe", 401)
	if _, err := b.latest(t.Context(), "unknown"); err != notFound || calls != 0 {
		t.Fatal("denied requests reached upstream")
	}
	body := request("read", 200)
	if calls != 2 || !strings.Contains(body, "hello") || strings.Contains(body, "private") || strings.Contains(body, "!allowed") || strings.Contains(body, "old") {
		t.Fatal(body)
	}
	granted = "read write"
	if _, err := b.latest(t.Context(), id); err != unavailable || calls != 3 {
		t.Fatal("accepted excessive scope")
	}
	b.cliTarget = filepath.Join(dir, "server.json")
	put("server.json", `{"type":"server","baseURL":"http://wrong","auth":{"accessToken":"fixture"}}`)
	if _, err := b.latest(t.Context(), id); err != unavailable || calls != 3 {
		t.Fatal("accepted a different target")
	}
	put("server.json", fmt.Sprintf(`{"type":"server","baseURL":%q,"auth":{"accessToken":"fixture"}}`, server.URL))
	if p, err := b.latest(t.Context(), id); err != nil || len(p.Items) != 1 {
		t.Fatal("explicit CLI mode failed")
	}
	put("room", "!changed:test")
	request("read", 401)
	put("room", "!allowed:test")
	r := httptest.NewRequest("POST", "/", nil)
	r.SetPathValue("action", "revoke")
	a.reader.manage(httptest.NewRecorder(), r)
	request("read", 401)
	if !a.valid("Bearer probe") {
		t.Fatal("probe grant invalidated")
	}
}
