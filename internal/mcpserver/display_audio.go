package mcpserver

import (
	"encoding/base64"
	"fmt"
)

const maxGameAudioBytes = 16 << 20

type playGameAudioInput struct {
	GameID        string   `json:"game_id" jsonschema:"Local game ID returned by start_game"`
	StateRevision uint64   `json:"state_revision" jsonschema:"Current game state revision shown by get_game_context"`
	MIMEType      string   `json:"mime_type" jsonschema:"Audio type: audio/wav, audio/ogg, or audio/mpeg"`
	AudioBase64   string   `json:"audio_base64" jsonschema:"Standard base64-encoded WAV, Ogg Vorbis, or MP3 audio data"`
	Loop          bool     `json:"loop,omitempty" jsonschema:"Whether to loop the audio until the next clip or stop_game_audio"`
	Volume        *float64 `json:"volume,omitempty" jsonschema:"Playback volume from 0.0 to 1.0; defaults to 1.0"`
}

type gameAudioInfo struct {
	GameID           string  `json:"game_id"`
	StateRevision    uint64  `json:"state_revision"`
	ArtifactSequence uint64  `json:"artifact_sequence,omitempty"`
	MIMEType         string  `json:"mime_type"`
	Bytes            int     `json:"bytes"`
	Loop             bool    `json:"loop"`
	Volume           float64 `json:"volume"`
	Playing          bool    `json:"playing"`
}

func decodeGameAudio(mimeType, encoded string) ([]byte, error) {
	switch mimeType {
	case "audio/wav", "audio/ogg", "audio/mpeg":
	default:
		return nil, fmt.Errorf("unsupported MIME type %q; use audio/wav, audio/ogg, or audio/mpeg", mimeType)
	}
	if len(encoded) > (maxGameAudioBytes+2)/3*4 {
		return nil, fmt.Errorf("audio size exceeds %d bytes", maxGameAudioBytes)
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("decode base64 audio: %w", err)
	}
	if len(data) == 0 || len(data) > maxGameAudioBytes {
		return nil, fmt.Errorf("audio size must be between 1 byte and %d bytes", maxGameAudioBytes)
	}
	return data, nil
}
