package gameui

import (
	"bytes"
	"fmt"
	"io"
	"sync"

	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/audio/mp3"
	"github.com/hajimehoshi/ebiten/v2/audio/vorbis"
	"github.com/hajimehoshi/ebiten/v2/audio/wav"
)

const nativeAudioSampleRate = 44100

type decodedAudio interface {
	io.ReadSeeker
	Length() int64
}

type audioController struct {
	mu      sync.Mutex
	context *audio.Context
	players map[string]*audio.Player
	err     error
}

func (c *Controller) initializeAudio() {
	c.audio.mu.Lock()
	defer c.audio.mu.Unlock()
	if c.audio.players == nil {
		c.audio.players = make(map[string]*audio.Player)
	}
	if c.audio.context != nil || c.audio.err != nil {
		return
	}
	if current := audio.CurrentContext(); current != nil {
		c.audio.context = current
		return
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			c.audio.err = fmt.Errorf("initialize audio: %v", recovered)
		}
	}()
	c.audio.context = audio.NewContext(nativeAudioSampleRate)
}

func (c *Controller) PlayAudio(gameID, mimeType string, data []byte, loop bool, volume float64) error {
	c.audio.mu.Lock()
	defer c.audio.mu.Unlock()
	if c.audio.context == nil {
		if c.audio.err != nil {
			return c.audio.err
		}
		return fmt.Errorf("audio is not initialized")
	}
	if volume < 0 || volume > 1 {
		return fmt.Errorf("volume must be between 0 and 1")
	}
	stream, err := decodeAudio(c.audio.context.SampleRate(), mimeType, data)
	if err != nil {
		return err
	}
	var source io.Reader = stream
	if loop {
		source = audio.NewInfiniteLoop(stream, stream.Length())
	}
	player, err := c.audio.context.NewPlayer(source)
	if err != nil {
		return fmt.Errorf("create audio player: %w", err)
	}
	if previous := c.audio.players[gameID]; previous != nil {
		_ = previous.Close()
	}
	player.SetVolume(volume)
	player.Play()
	c.audio.players[gameID] = player
	return nil
}

func (c *Controller) StopAudio(gameID string) {
	c.audio.mu.Lock()
	defer c.audio.mu.Unlock()
	if player := c.audio.players[gameID]; player != nil {
		_ = player.Close()
		delete(c.audio.players, gameID)
	}
}

func decodeAudio(sampleRate int, mimeType string, data []byte) (decodedAudio, error) {
	source := bytes.NewReader(data)
	switch mimeType {
	case "audio/wav":
		return wav.DecodeWithSampleRate(sampleRate, source)
	case "audio/ogg":
		return vorbis.DecodeWithSampleRate(sampleRate, source)
	case "audio/mpeg":
		return mp3.DecodeWithSampleRate(sampleRate, source)
	default:
		return nil, fmt.Errorf("unsupported MIME type %q; use audio/wav, audio/ogg, or audio/mpeg", mimeType)
	}
}
