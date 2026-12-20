package ai

import (
	"bytes"
	opus "gopkg.in/hraban/opus.v2"
	"math"
	"testing"
)

func TestGeminiWidebandOriginalGain(t *testing.T) {
	const n = 1440
	pcm := make([]int16, n)
	for i := range pcm {
		pcm[i] = int16(23000 * math.Cos(2*math.Pi*220*float64(i)/24000))
	}
	for _, provider := range []string{"gemini", "openai"} {
		t.Run(provider, func(t *testing.T) {
			e, err := newOpusStreamEncoder(provider)
			if err != nil {
				t.Fatal(err)
			}
			ref, err := opus.NewEncoder(24000, 1, opus.AppVoIP)
			if err != nil {
				t.Fatal(err)
			}
			if provider == "gemini" {
				if err := ref.SetMaxBandwidth(opus.Wideband); err != nil {
					t.Fatal(err)
				}
			}
			buf := make([]byte, 4000)
			size, err := ref.Encode(pcm, buf)
			if err != nil {
				t.Fatal(err)
			}
			frames, err := e.Encode(append([]int16(nil), pcm...))
			if err != nil {
				t.Fatal(err)
			}
			if len(frames) != 1 || !bytes.Equal(frames[0], buf[:size]) || len(e.Flush()) != 0 {
				t.Fatal("output differs from unscaled reference")
			}
			if cfg := frames[0][0] >> 3; provider == "gemini" && cfg >= 12 && cfg < 16 {
				t.Fatal("unexpected Hybrid packet")
			}
		})
	}
}
