package main

import (
	"crypto/tls"
	"encoding/json"
	"github.com/gorilla/websocket"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestDeviceGateway(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.URL.Path != "/xiaozhi/ws" {
			t.Error("unexpected backend request")
		}
		c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer c.Close()
		typ, p, err := c.ReadMessage()
		if err == nil {
			c.WriteMessage(typ, p)
		}
	}))
	defer backend.Close()
	target, _ := url.Parse(backend.URL)
	key := strings.Repeat("a", 64)
	g := newGateway("voice.example.org", key, target, time.Hour)
	srv := httptest.NewTLSServer(g)
	defer srv.Close()
	ota := func(k string, want int) string {
		req, _ := http.NewRequest("POST", srv.URL+"/xiaozhi/ota/"+k+"/", nil)
		req.Header.Set("Device-Id", "test-device")
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != want {
			t.Fatalf("OTA status %d", res.StatusCode)
		}
		if want != 200 {
			return ""
		}
		var v struct {
			Websocket struct {
				Token, URL string
				Version    int
			}
		}
		if json.NewDecoder(res.Body).Decode(&v) != nil || v.Websocket.Version != 3 || v.Websocket.URL != "wss://voice.example.org/xiaozhi/ws" || v.Websocket.Token == "" {
			t.Fatal("bad discovery response")
		}
		return v.Websocket.Token
	}
	ota("wrong", 401)
	token := ota(key, 200)
	d := websocket.Dialer{TLSClientConfig: srv.Client().Transport.(*http.Transport).TLSClientConfig.Clone(), HandshakeTimeout: 3 * time.Second}
	d.TLSClientConfig.MinVersion = tls.VersionTLS12
	ws := func(id, tok string, want int) {
		h := http.Header{}
		h.Set("Device-Id", id)
		h.Set("Authorization", "Bearer "+tok)
		c, res, err := d.Dial("wss"+strings.TrimPrefix(srv.URL, "https")+"/xiaozhi/ws", h)
		if res == nil || res.StatusCode != want {
			t.Fatalf("WS expected %d: %v", want, err)
		}
		defer res.Body.Close()
		if want != 101 {
			return
		}
		defer c.Close()
		c.SetReadDeadline(time.Now().Add(3 * time.Second))
		if err = c.WriteMessage(websocket.BinaryMessage, []byte("voice")); err != nil {
			t.Fatal(err)
		}
		typ, b, err := c.ReadMessage()
		if err != nil || typ != websocket.BinaryMessage || string(b) != "voice" {
			t.Fatal("binary relay failed")
		}
	}
	ws("other", token, 401)
	ws("test-device", "wrong", 401)
	ws("test-device", token, 101)
	ws("test-device", token, 101)
	ota(key, 200)
	ws("test-device", token, 401)
	expired := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "https://voice.example.org/xiaozhi/ota/"+key+"/", nil)
	req.Header.Set("Device-Id", "test-device")
	g.ttl = -time.Second
	g.ServeHTTP(expired, req)
	var result struct{ Websocket struct{ Token string } }
	json.Unmarshal(expired.Body.Bytes(), &result)
	ws("test-device", result.Websocket.Token, 401)
}
