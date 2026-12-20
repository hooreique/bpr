package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestOAuthProbe(t *testing.T) {
	dir := t.TempDir()
	const base = "https://probe.example"
	now := time.Now()
	var a *issuer
	var h http.Handler
	restart := func() {
		var err error
		a, err = newIssuer(base, dir)
		if err != nil {
			t.Fatal(err)
		}
		a.now = func() time.Time { return now }
		h = handler(a)
	}
	restart()
	call := func(method, path, body string, headers map[string]string, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, base+path, strings.NewReader(body))
		for k, v := range headers {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status || (path != protected && w.Header().Get("Cache-Control") != "no-store") {
			t.Fatalf("%s status %d, expected %d", strings.Split(path, "?")[0], w.Code, status)
		}
		return w
	}
	decode := func(w *httptest.ResponseRecorder) object {
		var v object
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	ping := func(token string, status int) {
		w := call("POST", protected, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"bpr_oauth_ping","arguments":{}}}`, map[string]string{"Authorization": "Bearer " + token, "Content-Type": "application/json", "Accept": "application/json, text/event-stream"}, status)
		if status == 200 && !strings.Contains(w.Body.String(), "structuredContent") {
			t.Fatal("missing ping")
		}
	}
	ping("", 401)
	call("POST", "/register", `{"redirect_uris":["https://other.example"]}`, nil, 400)
	id := decode(call("POST", "/register", `{"redirect_uris":["`+callback+`"],"token_endpoint_auth_method":"none"}`, nil, 201))["client_id"].(string)
	verifier := random()
	q := url.Values{"client_id": {id}, "redirect_uri": {callback}, "response_type": {"code"}, "resource": {base + protected}, "scope": {scope}, "state": {"test"}, "code_challenge": {digest(verifier)}, "code_challenge_method": {"S256"}}
	call("GET", "/authorize?"+q.Encode()+"&resource=other", "", nil, 400)
	session := call("GET", "/authorize?"+q.Encode(), "", nil, 303).Result().Cookies()[0]
	cookie := map[string]string{"Cookie": session.Name + "=" + session.Value}
	call("GET", "/confirm", "", cookie, 200)
	p := a.pending[digest(session.Value)]
	if err := a.approve(p.ID); err != nil {
		t.Fatal(err)
	}
	loc, err := call("GET", "/confirm", "", cookie, 303).Result().Location()
	if err != nil || loc.Query().Get("iss") != base || loc.Query().Get("state") != "test" {
		t.Fatal("bad redirect")
	}
	call("GET", "/confirm", "", cookie, 400)
	f := url.Values{"client_id": {id}, "redirect_uri": {callback}, "code": {loc.Query().Get("code")}, "grant_type": {"authorization_code"}, "code_verifier": {random()}}
	exchange := func(status int) object {
		return decode(call("POST", "/token", f.Encode(), map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, status))
	}
	exchange(400)
	f.Set("code_verifier", verifier)
	first := exchange(200)
	exchange(400)
	ping(first["access_token"].(string), 200)
	now = now.Add(accessTTL * time.Second)
	ping(first["access_token"].(string), 401)
	restart()
	f = url.Values{"client_id": {id}, "grant_type": {"refresh_token"}, "refresh_token": {first["refresh_token"].(string)}}
	second := exchange(200)
	ping(second["access_token"].(string), 200)
	f.Set("refresh_token", second["refresh_token"].(string))
	third := exchange(200)
	f.Set("refresh_token", first["refresh_token"].(string))
	exchange(400)
	ping(third["access_token"].(string), 401)
	ping(second["access_token"].(string), 401)
	f.Set("refresh_token", second["refresh_token"].(string))
	exchange(400)
}
