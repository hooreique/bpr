package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (a *issuer) approve(id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	for key, p := range a.pending {
		if p.ID == id && p.Until.After(a.now()) {
			p.Approved = true
			a.pending[key] = p
			return nil
		}
	}
	return errors.New("request not found or expired")
}

func (a *issuer) manage(w http.ResponseWriter, r *http.Request) {
	switch r.PathValue("action") {
	case "approve":
		if err := a.approve(r.URL.Query().Get("id")); err != nil {
			http.Error(w, err.Error(), 404)
			return
		}
		fmt.Fprintln(w, "approved", a.permission)
	case "revoke":
		a.mu.Lock()
		defer a.mu.Unlock()
		clear(a.pending)
		clear(a.codes)
		if err := os.Remove(filepath.Join(a.dir, "grant.json")); err != nil && !os.IsNotExist(err) {
			w.WriteHeader(500)
			return
		}
		fmt.Fprintln(w, "revoked", a.permission)
	case "status":
		a.mu.Lock()
		defer a.mu.Unlock()
		g := a.readGrant()
		fmt.Fprintf(w, "%s grant=%t renewals=%d access_expires=%d\n", a.permission, g.Client != "", g.Renewals, g.Expires)
	default:
		w.WriteHeader(404)
	}
}

// Operator actions are reachable only via the user's private Unix socket.
func (a *issuer) startAdmin() error {
	if err := os.Chmod(a.dir, 0700); err != nil {
		return err
	}
	path := filepath.Join(a.dir, "admin.sock")
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /probe/{action}", a.manage)
	if a.yolo != nil {
		mux.HandleFunc("POST /yolo/{action}", a.yolo.manage)
	}
	if a.reader != nil {
		mux.HandleFunc("POST /read/{action}", a.reader.manage)
	}
	server := &http.Server{Handler: mux, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second}
	go func() {
		if err := server.Serve(ln); err != nil {
			log.Fatal(err)
		}
	}()
	return nil
}

func adminCommand(args []string) {
	usage := "usage: bpr-gateway status|revoke probe|read|yolo  OR  bpr-gateway approve probe|read|yolo REQUEST_ID"
	if len(args) < 2 || (args[1] != "probe" && args[1] != "read" && args[1] != "yolo") {
		log.Fatal(usage)
	}
	endpoint := "http://localhost/" + args[1] + "/" + args[0]
	switch args[0] {
	case "approve":
		if len(args) != 3 || len(args[2]) != 12 || strings.Trim(args[2], "0123456789abcdef") != "" {
			log.Fatal(usage)
		}
		endpoint += "?id=" + args[2]
	case "status", "revoke":
		if len(args) != 2 {
			log.Fatal(usage)
		}
	default:
		log.Fatal(usage)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	c := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", filepath.Join(home, ".local", "state", "bpr", "admin.sock"))
	}}}
	res, err := c.Post(endpoint, "", nil)
	if err != nil {
		log.Fatal(err)
	}
	defer res.Body.Close()
	io.Copy(os.Stdout, res.Body)
	if res.StatusCode != 200 {
		log.Fatal(res.Status)
	}
}
