package gameui

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type ReplayPreview struct {
	Index       int    `json:"index"`
	Total       int    `json:"total"`
	IsIntro     bool   `json:"isIntro"`
	Action      uint64 `json:"action"`
	Outcome     string `json:"outcome"`
	Status      string `json:"status"`
	FrameMIME   string `json:"frameMime"`
	FrameBase64 string `json:"frameBase64"`
}

func (w *WailsWindow) GetReplayPreview(gameID string, index int, settings ReplayExportSettings) (ReplayPreview, error) {
	timeline, err := BuildReplayTimeline(w.engine, gameID)
	if err != nil {
		return ReplayPreview{}, err
	}
	steps := BuildReplaySteps(timeline)
	intro, err := renderReplayIntro(timeline, settings)
	if err != nil {
		return ReplayPreview{}, err
	}
	if index < 0 {
		return ReplayPreview{}, fmt.Errorf("replay step %d is unavailable", index+1)
	}
	if index == 0 && len(intro) > 0 {
		return ReplayPreview{
			Index:       0,
			Total:       len(steps) + 1,
			IsIntro:     true,
			FrameMIME:   "image/png",
			FrameBase64: base64.StdEncoding.EncodeToString(intro),
		}, nil
	}
	stepIndex := index
	if len(intro) > 0 {
		stepIndex--
	}
	if stepIndex < 0 || stepIndex >= len(steps) {
		return ReplayPreview{}, fmt.Errorf("replay step %d is unavailable", index+1)
	}
	frame, err := renderReplayFrame(timeline, steps[stepIndex])
	if err != nil {
		return ReplayPreview{}, err
	}
	return ReplayPreview{
		Index:       index,
		Total:       len(steps) + boolToInt(len(intro) > 0),
		Action:      steps[stepIndex].ActionNumber,
		Outcome:     steps[stepIndex].Outcome,
		Status:      string(steps[stepIndex].Status),
		FrameMIME:   "image/png",
		FrameBase64: base64.StdEncoding.EncodeToString(frame),
	}, nil
}

func (w *WailsWindow) ExportReplay(gameID string, settings ReplayExportSettings) (string, error) {
	windowContext := w.ctx
	if windowContext == nil {
		return "", errors.New("video export is unavailable")
	}
	timeline, err := BuildReplayTimeline(w.engine, gameID)
	if err != nil {
		return "", err
	}
	outputPath, err := runtime.SaveFileDialog(windowContext, runtime.SaveDialogOptions{
		Title:           "Export session replay",
		DefaultFilename: "west-of-context-replay.mp4",
	})
	if err != nil {
		return "", fmt.Errorf("choose a video destination: %w", err)
	}
	if outputPath == "" {
		return "", nil
	}

	w.replayMu.Lock()
	if w.replayCancel != nil {
		w.replayMu.Unlock()
		return "", errors.New("a replay export is already running")
	}
	ctx, cancel := context.WithCancel(windowContext)
	w.replayCancel = cancel
	w.replayMu.Unlock()
	defer func() {
		cancel()
		w.replayMu.Lock()
		w.replayCancel = nil
		w.replayMu.Unlock()
	}()

	if err := ExportReplayVideo(ctx, outputPath, timeline, settings, func(progress float64) {
		runtime.EventsEmit(windowContext, "replay-export-progress", progress)
	}); err != nil {
		runtime.EventsEmit(windowContext, "replay-export-finished", err.Error())
		return "", err
	}
	runtime.EventsEmit(windowContext, "replay-export-finished", "Video export complete")
	return outputPath, nil
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func (w *WailsWindow) CancelReplayExport() {
	w.replayMu.Lock()
	cancel := w.replayCancel
	w.replayMu.Unlock()
	if cancel != nil {
		cancel()
	}
}
