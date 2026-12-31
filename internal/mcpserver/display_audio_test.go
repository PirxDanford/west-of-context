package mcpserver

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestDecodeGameAudioAcceptsSupportedMIMETypes(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString([]byte("audio bytes"))
	for _, mimeType := range []string{"audio/wav", "audio/ogg", "audio/mpeg"} {
		data, err := decodeGameAudio(mimeType, encoded)
		if err != nil || string(data) != "audio bytes" {
			t.Fatalf("decodeGameAudio(%q) = (%q, %v)", mimeType, data, err)
		}
	}
}

func TestDecodeGameAudioAcceptsMaximumSize(t *testing.T) {
	data := make([]byte, maxGameAudioBytes)
	encoded := base64.StdEncoding.EncodeToString(data)
	decoded, err := decodeGameAudio("audio/wav", encoded)
	if err != nil || len(decoded) != maxGameAudioBytes {
		t.Fatalf("decodeGameAudio(maximum-size audio) length = %d, error = %v", len(decoded), err)
	}
}

func TestDecodeGameAudioRejectsUnsupportedAndOversizedInput(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString([]byte("audio bytes"))
	if _, err := decodeGameAudio("audio/aac", encoded); err == nil || !strings.Contains(err.Error(), "unsupported MIME type") {
		t.Fatalf("decodeGameAudio(unsupported) error = %v", err)
	}
	oversized := base64.StdEncoding.EncodeToString(make([]byte, maxGameAudioBytes+1))
	if _, err := decodeGameAudio("audio/wav", oversized); err == nil || !strings.Contains(err.Error(), "audio size") {
		t.Fatalf("decodeGameAudio(oversized) error = %v", err)
	}
}