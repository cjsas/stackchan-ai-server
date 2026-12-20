package ai

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func TestLateFrame(t *testing.T) {
	for _, mode := range []string{"gemini", "default", "abort"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := &wsSession{activity: newConversationActivity(0, time.Now()), playbackStarted: true, frameQueue: make(chan []byte, 8)}
				if mode != "default" {
					s.frameReady = make(chan struct{}, 1)
				}
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				start := time.Now()
				var times []int64
				push := func(i byte) { s.frameQueue <- []byte{i}; s.notifyFrame() }
				push(1)
				go s.pace(ctx, func(b []byte) {
					times = append(times, time.Since(start).Milliseconds())
					if int(b[0]) != len(times) {
						t.Error("out of order")
					}
				})
				synctest.Wait()
				time.Sleep(125 * time.Millisecond)
				synctest.Wait()
				if mode == "abort" {
					s.mu.Lock()
					s.playbackStarted = false
					s.mu.Unlock()
					s.drainFrameQueue()
				}
				push(2)
				push(3)
				synctest.Wait()
				time.Sleep(200 * time.Millisecond)
				synctest.Wait()
				cancel()
				synctest.Wait()
				want := []int64{60, 125, 185}
				if mode == "default" {
					want = []int64{60, 180, 240}
				}
				if mode == "abort" {
					want = []int64{60}
					if len(s.frameQueue) != 2 {
						t.Error("lost prebuffer")
					}
				}
				t.Log(times)
				if !slices.Equal(times, want) {
					t.Fatalf("want %v got %v", want, times)
				}
			})
		})
	}
}
