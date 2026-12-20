// Single-device TLS entry point. The original voice server stays on loopback.
package main

import (
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type gateway struct {
	host, path     string
	ttl            time.Duration
	proxy          *httputil.ReverseProxy
	mu             sync.Mutex
	device, bearer string
	expires        time.Time
	busy           bool
}

func newGateway(host, key string, target *url.URL, ttl time.Duration) *gateway {
	proxy := &httputil.ReverseProxy{Rewrite: func(p *httputil.ProxyRequest) {
		p.SetURL(target)
		p.Out.Header.Del("Authorization")
		p.Out.Header.Del("Cookie")
		p.Out.Header.Set("Device-Id", p.In.Header.Get("Device-Id"))
	}}
	return &gateway{host: host, path: "/xiaozhi/ota/" + key + "/", ttl: ttl, proxy: proxy}
}

func (g *gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id := r.Header.Get("Device-Id")
	if r.TLS == nil || id == "" || len(id) > 128 || r.URL.RawQuery != "" || r.URL.RawPath != "" {
		w.WriteHeader(401)
		return
	}
	if r.Method == "POST" && subtle.ConstantTimeCompare([]byte(r.URL.Path), []byte(g.path)) == 1 {
		var b [32]byte
		rand.Read(b[:])
		token := hex.EncodeToString(b[:])
		g.mu.Lock()
		g.device = id
		g.bearer = "Bearer " + token
		g.expires = time.Now().Add(g.ttl)
		g.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"websocket": map[string]any{"url": "wss://" + g.host + "/xiaozhi/ws", "token": token, "version": 3}})
		return
	}
	if r.Method != "GET" || r.URL.Path != "/xiaozhi/ws" || !websocket.IsWebSocketUpgrade(r) || r.ContentLength != 0 || r.Header.Get("Origin") != "" {
		w.WriteHeader(401)
		return
	}
	g.mu.Lock()
	if id != g.device || !time.Now().Before(g.expires) || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte(g.bearer)) != 1 {
		g.mu.Unlock()
		w.WriteHeader(401)
		return
	}
	if g.busy {
		g.mu.Unlock()
		w.WriteHeader(409)
		return
	}
	g.busy = true
	g.mu.Unlock()
	defer func() { g.mu.Lock(); g.busy = false; g.mu.Unlock() }()
	g.proxy.ServeHTTP(w, r)
}

func main() {
	host := os.Getenv("DEVICE_HOST")
	dir := os.Getenv("CREDENTIALS_DIRECTORY")
	if !regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.-]*[a-zA-Z0-9]$`).MatchString(host) || dir == "" {
		log.Fatal("set DEVICE_HOST and CREDENTIALS_DIRECTORY")
	}
	b, err := os.ReadFile(filepath.Join(dir, "device-key"))
	key := strings.TrimSpace(string(b))
	if err != nil || !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(key) {
		log.Fatal("invalid device-key file")
	}
	target, _ := url.Parse("http://127.0.0.1:12800")
	srv := http.Server{Addr: ":443", Handler: newGateway(host, key, target, time.Hour), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12}}
	log.Fatal(srv.ListenAndServeTLS(filepath.Join(dir, "fullchain.pem"), filepath.Join(dir, "privkey.pem")))
}
