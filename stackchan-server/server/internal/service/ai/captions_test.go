package ai

import (
	"context"
	"github.com/gorilla/websocket"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestGeminiDeviceCaptions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		s := &wsSession{conn: conn, frameQueue: make(chan []byte, 6)}
		g := geminiSession{logCtx: context.Background(), cb: RealtimeCallbacks{OnCaption: s.queueCaption, OnStart: func() { s.opusEnc = &opusStreamEncoder{} }}}
		g.handleServerContent(map[string]any{"outputTranscription": map[string]any{"text": "你"}})
		g.handleServerContent(map[string]any{"modelTurn": map[string]any{}, "output_transcription": map[string]any{"text": "好！"}})
		s.emitCaption()
		s.startPlayback(true)
		s.emitCaption()
		for range 5 {
			s.frameQueue <- []byte{1}
		}
		s.queueCaption("第二句")
		s.emitCaption()
		if len(s.captions.pending) != 1 {
			t.Error("early caption")
		}
		s.captions.played = 3
		s.emitCaption()
		s.queueCaption("取消")
		g.handleServerContent(map[string]any{"interrupted": true})
		if len(s.captions.pending) != 0 {
			t.Error("stale caption")
		}
	}))
	defer server.Close()
	c, _, err := websocket.DefaultDialer.Dial("ws"+server.URL[4:], nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetReadDeadline(time.Now().Add(time.Second * 2))
	for _, want := range []string{"llm", "ttsstart", "ttssentence_start你好！", "ttssentence_start第二句"} {
		var msg map[string]string
		if err := c.ReadJSON(&msg); err != nil || msg["type"]+msg["state"]+msg["text"] != want {
			t.Fatalf("want %s got %v %v", want, msg, err)
		}
	}
}
