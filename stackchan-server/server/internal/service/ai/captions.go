package ai

import "strings"

// Gemini does not guarantee transcript/audio ordering. Approximate the
// playback position with the current tail of the OPUS queue, not wall time.
type captionCue struct {
	at   int
	text string
}
type captionTrack struct {
	played  int
	line    string
	pending []captionCue
}

func (s *wsSession) queueCaption(delta string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if delta == "" {
		s.captions = captionTrack{}
		return
	}
	if s.opusEnc == nil {
		return
	}
	c := &s.captions
	line := []rune(c.line)
	for _, r := range delta {
		if len(line) > 0 && (len(line) >= 32 || strings.ContainsRune("。！？!?\n", line[len(line)-1])) {
			line = nil
		}
		line = append(line, r)
	}
	c.line = string(line)
	text := strings.TrimSpace(c.line)
	if text == "" {
		return
	}
	at := c.played + max(0, s.output.outstanding+len(s.frameQueue)-2)
	if n := len(c.pending); n > 0 && c.pending[n-1].at == at {
		c.pending[n-1].text = text
		return
	}
	c.pending = append(c.pending, captionCue{at, text})
}

func (s *wsSession) emitCaption() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.emitCaptionLocked()
}

func (s *wsSession) emitCaptionLocked() {
	c := &s.captions
	if !s.playbackStarted || len(c.pending) == 0 || c.pending[0].at > c.played {
		return
	}
	text := c.pending[0].text
	c.pending = c.pending[1:]
	_ = s.sendJSON(map[string]any{"type": "tts", "state": "sentence_start", "text": text, "session_id": s.sessionID})
}
