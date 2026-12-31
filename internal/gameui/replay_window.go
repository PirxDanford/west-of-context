package gameui

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image/png"

	"github.com/PirxDanford/west-of-context/internal/game"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type ReplayPreview struct {
	Index         int                  `json:"index"`
	Total         int                  `json:"total"`
	IsIntro       bool                 `json:"isIntro"`
	Action        uint64               `json:"action"`
	SceneName     string               `json:"sceneName,omitempty"`
	SceneText     string               `json:"sceneText,omitempty"`
	SceneEntities []string             `json:"sceneEntities,omitempty"`
	SceneExits    []string             `json:"sceneExits,omitempty"`
	RecentActions []LiveAction         `json:"recentActions,omitempty"`
	ImageMIMEType string               `json:"imageMimeType,omitempty"`
	ImageBase64   string               `json:"imageBase64,omitempty"`
	Outcome       string               `json:"outcome"`
	Status        string               `json:"status"`
	FrameMIME     string               `json:"frameMime"`
	FrameBase64   string               `json:"frameBase64"`
	Audio         []ReplayPreviewAudio `json:"audio,omitempty"`
}

type ReplayPreviewAudio struct {
	MIMEType   string `json:"mimeType"`
	DataBase64 string `json:"dataBase64"`
}

func (w *WailsWindow) ListReplayGames() []game.GameSummary {
	return w.engine.ListGames()
}

func (w *WailsWindow) BeginReplayReview(gameID string) (uint64, error) {
	snapshot, err := w.engine.ExportSave(gameID)
	if err != nil {
		return 0, err
	}
	context, err := w.engine.GetGameContext(gameID)
	if err != nil {
		return 0, err
	}
	copyEngine := game.NewEngine(context.GameVersion)
	copied, err := copyEngine.ImportSave(snapshot)
	if err != nil {
		return 0, fmt.Errorf("prepare replay snapshot: %w", err)
	}
	timeline, err := BuildReplayTimeline(copyEngine, copied.ID)
	if err != nil {
		return 0, err
	}
	timeline.GameID = gameID
	steps, err := prepareReplaySteps(timeline)
	if err != nil {
		return 0, err
	}
	w.replayMu.Lock()
	defer w.replayMu.Unlock()
	if w.replayCancel != nil {
		return 0, errors.New("a replay export is already running")
	}
	w.replaySession++
	w.replayTimeline = &timeline
	w.replaySteps = steps
	w.replayFrames = make(map[int]string)
	return w.replaySession, nil
}

func (w *WailsWindow) replayReview(session uint64) (ReplayTimeline, error) {
	w.replayMu.Lock()
	defer w.replayMu.Unlock()
	if session == 0 || session != w.replaySession || w.replayTimeline == nil {
		return ReplayTimeline{}, errors.New("replay review is no longer available")
	}
	return *w.replayTimeline, nil
}

func (w *WailsWindow) CloseReplayReview(session uint64) {
	w.replayMu.Lock()
	defer w.replayMu.Unlock()
	if session == w.replaySession {
		if w.replayCancel != nil {
			w.replayCancel()
		}
		w.replayTimeline = nil
		w.replaySteps = nil
		w.replayFrames = nil
	}
}

func (w *WailsWindow) GetReplayPreview(session uint64, index int, settings ReplayExportSettings) (ReplayPreview, error) {
	timeline, err := w.replayReview(session)
	if err != nil {
		return ReplayPreview{}, err
	}
	w.replayMu.Lock()
	if session != w.replaySession || w.replayTimeline == nil {
		w.replayMu.Unlock()
		return ReplayPreview{}, errors.New("replay review is no longer available")
	}
	steps := w.replaySteps
	w.replayMu.Unlock()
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
	step := steps[stepIndex]
	preview := ReplayPreview{
		Index:         index,
		Total:         len(steps) + boolToInt(len(intro) > 0),
		Action:        steps[stepIndex].ActionNumber,
		SceneName:     step.SceneName,
		SceneText:     step.SceneText,
		SceneEntities: step.SceneEntities,
		SceneExits:    step.SceneExits,
		RecentActions: step.RecentActions,
		ImageMIMEType: step.ImageMIMEType,
		ImageBase64:   base64.StdEncoding.EncodeToString(step.ImageData),
		Outcome:       step.Outcome,
		Status:        string(step.Status),
	}
	for _, event := range steps[stepIndex].AudioEvents {
		if event.Kind == "media" {
			preview.Audio = append(preview.Audio, ReplayPreviewAudio{MIMEType: event.MIMEType, DataBase64: base64.StdEncoding.EncodeToString(event.Data)})
		}
	}
	return preview, nil
}

func (w *WailsWindow) StoreReplayFrame(session uint64, index int, encoded string) error {
	if len(encoded) > 32*1024*1024 {
		return errors.New("replay frame is too large")
	}
	frame, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return fmt.Errorf("decode replay frame: %w", err)
	}
	config, err := png.DecodeConfig(bytes.NewReader(frame))
	if err != nil || config.Width != replayVideoWidth || config.Height != replayVideoHeight {
		return errors.New("replay frame must be a 1920 by 1080 PNG")
	}
	w.replayMu.Lock()
	defer w.replayMu.Unlock()
	if session != w.replaySession || w.replayTimeline == nil || w.replayCancel != nil {
		return errors.New("replay review is no longer available")
	}
	if index < 0 || index >= len(w.replaySteps) {
		return fmt.Errorf("replay frame %d is unavailable", index+1)
	}
	w.replayFrames[index] = encoded
	return nil
}

func (w *WailsWindow) ExportReplay(session uint64, settings ReplayExportSettings) (string, error) {
	windowContext := w.ctx
	if windowContext == nil {
		return "", errors.New("video export is unavailable")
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
	if session == 0 || session != w.replaySession || w.replayTimeline == nil {
		w.replayMu.Unlock()
		return "", errors.New("replay review is no longer available")
	}
	timeline := *w.replayTimeline
	frames := make([]string, len(w.replaySteps))
	for index := range frames {
		frames[index] = w.replayFrames[index]
		if frames[index] == "" {
			w.replayMu.Unlock()
			return "", errors.New("review every replay frame before exporting")
		}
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

	if err := ExportReplayVideo(ctx, outputPath, timeline, settings, frames, func(progress float64) {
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
