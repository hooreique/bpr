package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// One operator per resource. The probe and reader have separate issuers and state.
const (
	callback   = "https://chatgpt.com/connector_platform_oauth_redirect"
	scope      = "dot:probe"
	protected  = "/oauth/mcp"
	metadata   = "/.well-known/oauth-protected-resource"
	accessTTL  = 15 * 60
	cookieName = "__Host-bpr-request"
)

type object = map[string]any
type request struct {
	ID, Client, State, Challenge, Room string
	Approved                           bool
	Until                              time.Time
}
type grant struct {
	Client, AccessHash, RefreshHash, PreviousHash string
	Used                                          []string
	Room                                          string
	Expires                                       int64
	Renewals                                      int
}
type issuer struct {
	base, dir, prefix, permission, endpoint, notice string
	reader, yolo                                    *issuer
	backend                                         *beeper
	key                                             []byte
	mu                                              sync.Mutex
	pending, codes                                  map[string]request
	now                                             func() time.Time
}

func random() string {
	var b [32]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}
func digest(s string) string {
	b := sha256.Sum256([]byte(s))
	return base64.RawURLEncoding.EncodeToString(b[:])
}

func newIssuer(base, dir string) (*issuer, error) {
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "https" || u.Host == "" || base != "https://"+u.Host || dir == "" {
		return nil, fmt.Errorf("invalid issuer or state directory")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "registration-key")
	key, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		key = []byte(random())
		err = os.WriteFile(path, key, 0600)
	}
	if err != nil || len(key) != 43 {
		return nil, fmt.Errorf("invalid registration key")
	}
	return &issuer{base: base, dir: dir, permission: scope, endpoint: protected, notice: "연결 테스트만 허용합니다. Beeper 접근 권한은 없습니다.", key: key, pending: map[string]request{}, codes: map[string]request{}, now: time.Now}, nil
}

func jsonReply(w http.ResponseWriter, status int, v object) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func reject(w http.ResponseWriter, msg string) { jsonReply(w, 400, object{"error": msg}) }

func (a *issuer) routes(mux *http.ServeMux, tool http.Handler) {
	resource := a.base + a.endpoint
	paths := []string{metadata + a.prefix + a.endpoint}
	if a.prefix == "" {
		paths = append(paths, metadata)
	}
	for _, path := range paths {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			jsonReply(w, 200, object{"resource": resource, "authorization_servers": []string{a.base}, "scopes_supported": []string{a.permission}})
		})
	}
	mux.HandleFunc("GET /.well-known/oauth-authorization-server"+a.prefix, func(w http.ResponseWriter, r *http.Request) {
		jsonReply(w, 200, object{"issuer": a.base, "authorization_response_iss_parameter_supported": true,
			"authorization_endpoint": a.base + "/authorize", "registration_endpoint": a.base + "/register", "token_endpoint": a.base + "/token",
			"response_types_supported": []string{"code"}, "grant_types_supported": []string{"authorization_code", "refresh_token"},
			"code_challenge_methods_supported": []string{"S256"}, "token_endpoint_auth_methods_supported": []string{"none"}, "scopes_supported": []string{a.permission}})
	})
	mux.HandleFunc("POST "+a.prefix+"/register", a.register)
	mux.HandleFunc("GET "+a.prefix+"/authorize", a.authorize)
	mux.HandleFunc("GET "+a.prefix+"/confirm", a.confirm)
	mux.HandleFunc("POST "+a.prefix+"/token", a.token)
	mux.HandleFunc(a.prefix+a.endpoint, func(w http.ResponseWriter, r *http.Request) {
		if !a.valid(r.Header.Get("Authorization")) {
			w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer resource_metadata="%s", scope="%s"`, strings.TrimSuffix(a.base, a.prefix)+metadata+a.prefix+a.endpoint, a.permission))
			jsonReply(w, 401, object{"error": "invalid_token"})
			return
		}
		tool.ServeHTTP(w, r)
	})
}

// Signed public client IDs avoid keeping an unbounded registration database.
// All clients are restricted to the same exact redirect URI and issuer-specific scope.
func (a *issuer) clientID(nonce string) string {
	m := hmac.New(sha256.New, a.key)
	m.Write([]byte(nonce))
	return nonce + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}
func (a *issuer) register(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Redirects []string `json:"redirect_uris"`
		Method    string   `json:"token_endpoint_auth_method"`
	}
	if json.NewDecoder(r.Body).Decode(&v) != nil || len(v.Redirects) != 1 || v.Redirects[0] != callback {
		reject(w, "invalid_redirect_uri")
		return
	}
	if v.Method != "" && v.Method != "none" {
		reject(w, "invalid_client_metadata")
		return
	}
	jsonReply(w, 201, object{"client_id": a.clientID(random()), "redirect_uris": v.Redirects, "token_endpoint_auth_method": "none", "scope": a.permission, "grant_types": []string{"authorization_code", "refresh_token"}, "response_types": []string{"code"}})
}

var challengePattern = regexp.MustCompile("^[A-Za-z0-9_-]{43}$")
var verifierPattern = regexp.MustCompile("^[A-Za-z0-9._~-]{43,128}$")

func (a *issuer) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	client := q.Get("client_id")
	nonce, _, _ := strings.Cut(client, ".")
	if !challengePattern.MatchString(nonce) || !hmac.Equal([]byte(client), []byte(a.clientID(nonce))) || q.Get("redirect_uri") != callback {
		reject(w, "invalid_client")
		return
	}
	if q.Get("response_type") != "code" || q.Get("state") == "" || len(q.Get("state")) > 2048 || q.Get("resource") != a.base+a.endpoint || len(q["resource"]) != 1 || (q.Get("scope") != "" && q.Get("scope") != a.permission) || q.Get("code_challenge_method") != "S256" || !challengePattern.MatchString(q.Get("code_challenge")) {
		reject(w, "invalid_request")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	for _, items := range []map[string]request{a.pending, a.codes} {
		for key, p := range items {
			if !p.Until.After(now) {
				delete(items, key)
			}
		}
	}
	if len(a.pending)+len(a.codes) >= 128 {
		w.WriteHeader(429)
		return
	}
	room, err := a.binding()
	if err != nil {
		w.WriteHeader(503)
		return
	}
	var id [6]byte
	rand.Read(id[:])
	session := random()
	a.pending[digest(session)] = request{Room: room, ID: hex.EncodeToString(id[:]), Client: client, State: q.Get("state"), Challenge: q.Get("code_challenge"), Until: now.Add(5 * time.Minute)}
	http.SetCookie(w, &http.Cookie{Name: a.cookie(), Value: session, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, Path: "/", MaxAge: 300})
	http.Redirect(w, r, a.prefix+"/confirm", 303)
}

func (a *issuer) confirm(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(a.cookie())
	if err != nil {
		reject(w, "missing_session")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	key := digest(c.Value)
	p, ok := a.pending[key]
	if !ok || !p.Until.After(a.now()) {
		reject(w, "expired_session")
		return
	}
	if !p.Approved {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!doctype html><meta charset=utf-8><meta http-equiv=refresh content=3><title>BPR OAuth</title><h1>BPR · ChatGPT</h1><p>%s · %s</p><p>직접 시작한 연결이라면 운영자에게 요청 번호를 알려 주세요.</p><h2>%s</h2><p>5분 안에 서버에서 승인하면 자동으로 돌아갑니다. 취소하려면 창을 닫으세요.</p>`, a.permission, a.notice, p.ID)
		return
	}
	delete(a.pending, key)
	code := random()
	p.Until = a.now().Add(time.Minute)
	a.codes[digest(code)] = p
	values := url.Values{"iss": {a.base}, "state": {p.State}, "code": {code}}
	http.Redirect(w, r, callback+"?"+values.Encode(), 303)
}

func (a *issuer) readGrant() grant {
	var g grant
	b, err := os.ReadFile(filepath.Join(a.dir, "grant.json"))
	if err != nil || json.Unmarshal(b, &g) != nil {
		return grant{}
	}
	return g
}
func (a *issuer) valid(header string) bool {
	kind, token, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(kind, "Bearer") || token == "" {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	g := a.readGrant()
	room, err := a.binding()
	return err == nil && room == g.Room && g.Expires > a.now().Unix() && g.AccessHash == digest(token)
}
func (a *issuer) token(w http.ResponseWriter, r *http.Request) {
	if r.ParseForm() != nil {
		reject(w, "invalid_request")
		return
	}
	f := r.PostForm
	client := f.Get("client_id")
	if client == "" || len(f["resource"]) > 1 || (f.Has("resource") && f.Get("resource") != a.base+a.endpoint) || (f.Get("scope") != "" && f.Get("scope") != a.permission) {
		reject(w, "invalid_request")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	g := a.readGrant()
	switch f.Get("grant_type") {
	case "authorization_code":
		key := digest(f.Get("code"))
		p, ok := a.codes[key]
		verifier := f.Get("code_verifier")
		if !ok || !p.Until.After(a.now()) || p.Client != client || f.Get("redirect_uri") != callback || !verifierPattern.MatchString(verifier) || p.Challenge != digest(verifier) {
			reject(w, "invalid_grant")
			return
		}
		delete(a.codes, key)
		g = grant{Client: client, Room: p.Room}
	case "refresh_token":
		hash := digest(f.Get("refresh_token"))
		if g.Client != client || g.RefreshHash != hash {
			if g.Client == client && (g.PreviousHash == hash || slices.Contains(g.Used, hash)) {
				os.Remove(filepath.Join(a.dir, "grant.json"))
				log.Printf("%s grant revoked after refresh replay", a.permission)
			}
			reject(w, "invalid_grant")
			return
		}
		if g.PreviousHash != "" {
			g.Used = append(g.Used, g.PreviousHash)
		}
		g.PreviousHash = g.RefreshHash
		g.Renewals++
	default:
		reject(w, "unsupported_grant_type")
		return
	}
	room, err := a.binding()
	if err != nil || g.Room != room {
		reject(w, "invalid_grant")
		return
	}
	access, refresh := random(), random()
	g.AccessHash = digest(access)
	g.RefreshHash = digest(refresh)
	g.Expires = a.now().Unix() + accessTTL
	data, _ := json.Marshal(g)
	path := filepath.Join(a.dir, "grant.json")
	if os.WriteFile(path+".tmp", data, 0600) != nil || os.Rename(path+".tmp", path) != nil {
		w.WriteHeader(503)
		return
	}
	log.Printf("%s grant issued, renewals=%d", a.permission, g.Renewals)
	jsonReply(w, 200, object{"access_token": access, "refresh_token": refresh, "expires_in": accessTTL, "token_type": "Bearer", "scope": a.permission})
}

func (a *issuer) cookie() string {
	return cookieName + strings.ReplaceAll(a.prefix, "/", "-")
}
func (a *issuer) binding() (string, error) {
	if a.backend == nil || a.prefix == "/yolo" {
		return "", nil
	}
	room, err := a.backend.room()
	if err != nil {
		return "", err
	}
	return a.backend.opaque(room), nil
}
