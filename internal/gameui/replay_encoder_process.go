package gameui

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

type replayEncoderJob struct {
	Output          string               `json:"output"`
	Width           uint32               `json:"width"`
	Height          uint32               `json:"height"`
	FPS             uint32               `json:"fps"`
	AudioSampleRate uint32               `json:"audio_sample_rate"`
	AudioChannels   uint16               `json:"audio_channels"`
	AudioPCMPath    string               `json:"audio_pcm_path"`
	Frames          []replayEncoderFrame `json:"frames"`
}

type replayEncoderFrame struct {
	PNGBase64      string `json:"png_base64"`
	DurationFrames uint32 `json:"duration_frames"`
}

type replayPCMPlayback struct {
	data   []byte
	index  int
	loop   bool
	volume float64
}

func encodeReplayMP4(ctx context.Context, outputPath string, timeline ReplayTimeline, steps []ReplayStep, durations []float64, settings ReplayExportSettings, frames []string, onProgress func(float64)) error {
	const fps = 30
	const sampleRate = 44100
	const channels = 2
	jobDir, err := os.MkdirTemp("", "west-of-context-replay-")
	if err != nil {
		return fmt.Errorf("create replay encoder workspace: %w", err)
	}
	defer os.RemoveAll(jobDir)

	outputFile, err := os.CreateTemp(filepath.Dir(outputPath), ".west-of-context-replay-INCOMPLETE-*.mp4")
	if err != nil {
		return fmt.Errorf("create temporary video at destination: %w", err)
	}
	tempOutput := outputFile.Name()
	if err := outputFile.Close(); err != nil {
		os.Remove(tempOutput)
		return fmt.Errorf("close temporary video: %w", err)
	}
	defer os.Remove(tempOutput)
	job := replayEncoderJob{
		Output:          tempOutput,
		Width:           replayVideoWidth,
		Height:          replayVideoHeight,
		FPS:             fps,
		AudioSampleRate: sampleRate,
		AudioChannels:   channels,
		AudioPCMPath:    filepath.Join(jobDir, "audio.pcm"),
	}
	audioFile, err := os.OpenFile(job.AudioPCMPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("create replay audio: %w", err)
	}
	defer audioFile.Close()
	writeAudio := func(active *replayPCMPlayback, byteCount int64) error {
		const chunkSize = 256 * 1024
		for byteCount > 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
			size := int64(chunkSize)
			if byteCount < size {
				size = byteCount
			}
			if _, err := audioFile.Write(nextReplayPCM(active, int(size))); err != nil {
				return fmt.Errorf("write replay audio: %w", err)
			}
			byteCount -= size
		}
		return nil
	}
	intro, err := renderReplayIntro(timeline, settings)
	if err != nil {
		return err
	}
	if len(intro) > 0 {
		const introFrames = fps * 3
		job.Frames = append(job.Frames, replayEncoderFrame{
			PNGBase64:      base64.StdEncoding.EncodeToString(intro),
			DurationFrames: introFrames,
		})
		if err := writeAudio(nil, int64(introFrames)*sampleRate/fps*channels*2); err != nil {
			return err
		}
	}
	var active *replayPCMPlayback
	for index, step := range steps {
		if err := ctx.Err(); err != nil {
			return err
		}
		for _, event := range step.AudioEvents {
			if event.Kind == "stop_audio" {
				active = nil
				continue
			}
			if event.Kind != "media" || !strings.HasPrefix(event.MIMEType, "audio/") || settings.AudioMuted || settings.AudioVolume == 0 {
				continue
			}
			decoded, err := decodeAudio(sampleRate, event.MIMEType, event.Data)
			if err != nil {
				return fmt.Errorf("decode saved audio artifact %d: %w", event.Sequence, err)
			}
			pcm, err := io.ReadAll(decoded)
			if err != nil {
				return fmt.Errorf("read saved audio artifact %d: %w", event.Sequence, err)
			}
			active = &replayPCMPlayback{data: pcm, loop: event.Loop, volume: event.Volume * settings.AudioVolume}
		}
		// One entry per step (not per video frame) keeps the job small; the PCM covers the whole duration.
		frameCount := int(durations[index] * fps)
		if frameCount < 1 {
			frameCount = 1
		}
		if err := writeAudio(active, int64(frameCount)*(sampleRate/fps)*channels*2); err != nil {
			return err
		}
		job.Frames = append(job.Frames, replayEncoderFrame{
			PNGBase64:      frames[index],
			DurationFrames: uint32(frameCount),
		})
		if onProgress != nil {
			onProgress(0.1 * float64(index+1) / float64(len(steps)))
		}
	}
	if len(job.Frames) == 0 {
		return fmt.Errorf("replay has no frames to export")
	}
	if err := audioFile.Close(); err != nil {
		return fmt.Errorf("close replay audio: %w", err)
	}
	jobPath := filepath.Join(jobDir, "job.json")
	jobData, err := json.Marshal(job)
	if err != nil {
		return fmt.Errorf("encode replay job: %w", err)
	}
	if err := os.WriteFile(jobPath, jobData, 0o600); err != nil {
		return fmt.Errorf("write replay job: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	helper := replayEncoderPath()
	if helper == "" {
		return fmt.Errorf("the compiled Rust replay encoder is unavailable")
	}
	if onProgress != nil {
		onProgress(0.1)
	}
	command := exec.CommandContext(ctx, helper, jobPath)
	command.Stderr = os.Stderr
	stdout, err := command.StdoutPipe()
	if err != nil {
		return fmt.Errorf("open replay encoder output: %w", err)
	}
	if err := command.Start(); err != nil {
		return fmt.Errorf("start replay encoder: %w", err)
	}
	scanner := bufio.NewScanner(stdout)
	var progressErr error
	for scanner.Scan() {
		value, err := strconv.ParseFloat(scanner.Text(), 64)
		if err != nil || !(value >= 0 && value <= 1) {
			progressErr = fmt.Errorf("replay encoder returned invalid progress")
		} else if onProgress != nil {
			onProgress(0.1 + 0.89*value)
		}
	}
	scanErr := scanner.Err()
	if err := command.Wait(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("Rust replay encoder failed: %w", err)
	}
	if scanErr != nil {
		return fmt.Errorf("read replay encoder progress: %w", scanErr)
	}
	if progressErr != nil {
		return progressErr
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Rename(tempOutput, outputPath); err != nil {
		return fmt.Errorf("move completed video to destination: %w", err)
	}
	if onProgress != nil {
		onProgress(1)
	}
	return nil
}

func nextReplayPCM(active *replayPCMPlayback, byteCount int) []byte {
	pcm := make([]byte, byteCount)
	if active == nil || active.volume <= 0 || len(active.data) == 0 {
		return pcm
	}
	for index := 0; index+1 < len(pcm); index += 2 {
		if active.index+1 >= len(active.data) {
			if !active.loop {
				return pcm
			}
			active.index = 0
		}
		sample := int16(active.data[active.index]) | int16(active.data[active.index+1])<<8
		value := int(float64(sample) * active.volume)
		if value > 32767 {
			value = 32767
		}
		if value < -32768 {
			value = -32768
		}
		pcm[index] = byte(value)
		pcm[index+1] = byte(value >> 8)
		active.index += 2
	}
	return pcm
}

func replayEncoderPath() string {
	if override := os.Getenv("WEST_OF_CONTEXT_REPLAY_ENCODER"); override != "" {
		return override
	}
	executable, err := os.Executable()
	if err != nil {
		return ""
	}
	name := "west-of-context-replay-encoder"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	directory := filepath.Dir(executable)
	for _, candidate := range []string{
		filepath.Join(directory, name),
		filepath.Join(directory, "tools", name),
		filepath.Join(directory, "tools", "replay-encoder", "target", "release", name),
	} {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}
