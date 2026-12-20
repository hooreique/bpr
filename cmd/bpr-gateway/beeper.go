package main

import (
	"context"

	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var unavailable = errors.New("Beeper service unavailable")

type beeper struct {
	base, cliTarget string
	client          *http.Client
}

func newBeeper(home string) *beeper {
	return &beeper{base: "http://127.0.0.1:23374", cliTarget: filepath.Join(home, ".beeper", "targets", "server.json"), client: &http.Client{
		Transport: &http.Transport{MaxConnsPerHost: 2, IdleConnTimeout: 30 * time.Second},
		Timeout:   8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (b *beeper) request(req *http.Request, out any) error {
	res, err := b.client.Do(req)
	if err != nil {
		return unavailable
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return unavailable
	}
	const max = 2 << 20
	data, err := io.ReadAll(io.LimitReader(res.Body, max+1))
	if err != nil || len(data) > max || json.Unmarshal(data, out) != nil {
		return unavailable
	}
	return nil
}

func (b *beeper) credential(ctx context.Context) (string, error) {
	path := b.cliTarget
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return "", unavailable
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", unavailable
	}
	// Never take an upstream address from the CLI file. It must match our loopback server.
	var target struct {
		Type, BaseURL string
		Auth          struct{ AccessToken string }
	}
	if json.Unmarshal(data, &target) != nil || target.Type != "server" || target.BaseURL != b.base {
		return "", unavailable
	}
	token := target.Auth.AccessToken
	if token == "" {
		return "", unavailable
	}
	form := url.Values{"token": {token}, "token_type_hint": {"access_token"}}
	req, err := http.NewRequestWithContext(ctx, "POST", b.base+"/oauth/introspect", strings.NewReader(form.Encode()))
	if err != nil {
		return "", unavailable
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var introspection struct {
		Active bool
		Scope  string
	}
	if b.request(req, &introspection) != nil || !introspection.Active {
		return "", unavailable
	}
	if introspection.Scope != "read write" {
		return "", unavailable
	}
	return token, nil
}
