package ai

import "testing"

func TestWarmStartPCM(t *testing.T) {
	e, err := newOpusStreamEncoder()
	if err != nil {
		t.Fatal(err)
	}
	e.prime = true
	if frames, err := e.Encode(nil); err != nil || len(frames) != 0 {
		t.Fatal("empty response should stay empty")
	}
	pcm := make([]int16, serverFrameSamples)
	for i := range pcm {
		pcm[i] = -12000
	}
	frames, err := e.Encode(pcm[:100])
	if err != nil || len(frames) != 1 {
		t.Fatal(err)
	}
	plain, _ := newOpusStreamEncoder()
	silent, _ := plain.Encode(make([]int16, serverFrameSamples))
	if string(frames[0]) != string(silent[0]) {
		t.Fatal("first packet not silence")
	}
	e.appendPCM(pcm[100:500])
	if e.buf[0] != 0 || e.buf[100] >= e.buf[99] || e.buf[fadeSamples-1] != -12000 || e.buf[499] != -12000 || pcm[0] != -12000 {
		t.Fatal("bad ramp")
	}
	frames, err = e.Encode(pcm[500:])
	if err != nil || len(frames) != 1 || len(e.Flush()) != 0 {
		t.Fatal("extra audio")
	}
}
func TestWarmStartTiming(t *testing.T) {
	for _, warm := range []bool{false, true} {
		for n := 0; n < 15; n++ {
			s := wsSession{frameQueue: make(chan []byte, 20), warmStart: warm, playbackStarted: true}
			for i := range n {
				s.frameQueue <- []byte{byte(i)}
			}
			s.frameQueue <- nil
			sent := 0
			for tick := 0; tick <= n; tick++ {
				frames, stop := s.nextAudioTick()
				if stop != (tick == n) {
					t.Fatalf("stop at %d for %d packets", tick, n)
				}
				if warm && tick == 1 && n >= 4 && len(frames) != 3 {
					t.Fatal("missing lead")
				}
				if (!warm || tick == 0) && len(frames) > 1 {
					t.Fatal("unexpected burst")
				}
				for _, f := range frames {
					if len(f) != 1 || int(f[0]) != sent {
						t.Fatal("frame order")
					}
					sent++
				}
			}
			if sent != n {
				t.Fatal("lost tail")
			}
		}
	}
}
