package ai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gorilla/websocket"
)

func TestGeminiLead(t *testing.T) {
	prefix, err := geminiSilence()
	if err != nil || len(prefix) != 5 {
		t.Fatal(err, len(prefix))
	}
	for _, f := range prefix {
		if len(f) == 0 || f[0]>>3 != 11 {
			t.Fatal("expected SILK WB 60ms")
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, e := upgrader.Upgrade(w, r, nil)
		if e != nil {
			t.Error(e)
			return
		}
		defer conn.Close()
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		s := &wsSession{conn: conn, activity: newConversationActivity(0, time.Now()), silence: prefix, frameReady: make(chan struct{}, 1), frameQueue: make(chan []byte, 10)}
		go s.pacingLoop(ctx)
		for _, count := range []int{5, 1, 2} {
			s.drainFrameQueue()
			s.mu.Lock()
			s.opusEnc = &opusStreamEncoder{}
			s.mu.Unlock()
			for i := range count {
				s.frameQueue <- []byte{byte(i + 1)}
			}
			s.queueCaption("caption")
			s.frameQueue <- nil
			s.startPlayback(true)
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}))
	defer server.Close()
	c, _, err := websocket.DefaultDialer.Dial("ws"+server.URL[4:], nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	state := func(want string) {
		t.Helper()
		var m map[string]string
		if err := c.ReadJSON(&m); err != nil || m["state"] != want {
			t.Fatalf("want %s got %v %v", want, m, err)
		}
	}
	packet := func(want []byte) {
		t.Helper()
		typ, b, e := c.ReadMessage()
		if e != nil || typ != websocket.BinaryMessage || len(b) < 4 || !slices.Equal(b[4:], want) {
			t.Fatalf("audio mismatch %v", e)
		}
	}
	for _, n := range []int{5, 1, 2} {
		state("")
		state("start")
		start := time.Now()
		for _, f := range prefix {
			packet(f)
		}
		var times []int64
		check := func(ms int64) {
			t.Helper()
			v := time.Since(start).Milliseconds()
			times = append(times, v)
			if v < ms-30 || v > ms+80 {
				t.Fatalf("want %d ms got %v", ms, times)
			}
		}
		for i := range n {
			if i == 0 && n <= 2 {
				state("sentence_start")
			}

			packet([]byte{byte(i + 1)})
			check(int64(360 + max(0, i-2)*60))
		}
		if n == 5 {
			state("sentence_start")
			check(540)
		}
		state("stop")
		check(int64(360 + n*60))
		t.Log(n, times)
		if err := c.WriteJSON("next"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestGeminiLeadAbort(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		s := &wsSession{activity: newConversationActivity(0, time.Now()), playbackStarted: true, frameQueue: make(chan []byte, 5), output: outputClock{burst: true}}
		for range 4 {
			s.frameQueue <- []byte{1}
		}
		s.frameQueue <- nil
		sent := 0
		go s.pace(ctx, func([]byte) { sent++ })
		time.Sleep(75 * time.Millisecond)
		synctest.Wait()
		s.drainFrameQueue()
		s.frameQueue <- []byte{2}
		time.Sleep(400 * time.Millisecond)
		synctest.Wait()
		if sent != 3 || s.output.outstanding != 0 || len(s.frameQueue) != 1 {
			t.Fatal("stale lead after cancellation")
		}
	})
}
