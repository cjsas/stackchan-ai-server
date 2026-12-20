package main

import (
	"bytes"
	"log"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestDiagnosticPrivacy(t *testing.T) {
	var b bytes.Buffer
	old := log.Writer()
	log.SetOutput(&b)
	defer log.SetOutput(old)
	logger := log.New(safeErrors{}, "", 0)
	logger.Print("http: TLS handshake error from PRIVATE: i/o timeout")
	logger.Print("http: proxy error: PRIVATE")
	g := newGateway("voice.example.org", "PRIVATE", &url.URL{}, time.Hour)
	r := httptest.NewRequest("GET", "https://voice.example.org/xiaozhi/ws", nil)
	r.Header.Set("Connection", "Upgrade")
	r.Header.Set("Upgrade", "websocket")
	r.Header.Set("Device-Id", "PRIVATE")
	r.Header.Set("Authorization", "PRIVATE")
	for _, reason := range []string{"no_grant", "expired", "invalid_token"} {
		if reason != "no_grant" {
			g.device = "PRIVATE"
		}
		if reason == "invalid_token" {
			g.expires = time.Now().Add(time.Hour)
		}
		w := httptest.NewRecorder()
		g.ServeHTTP(w, r)
		if w.Code != 401 || !strings.Contains(b.String(), "stage=wss result="+reason) {
			t.Fatal(reason)
		}
	}
	if strings.Contains(b.String(), "PRIVATE") || !strings.Contains(b.String(), "stage=tls result=timeout") || !strings.Contains(b.String(), "stage=upstream result=error") {
		t.Fatal("diagnostic classification or redaction failed")
	}
}
