package gameui

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"strings"
)

type ReplayExportSettings struct {
	Pacing            string    `json:"pacing"`
	AudioMuted        bool      `json:"audioMuted"`
	AudioVolume       float64   `json:"audioVolume"`
	IncludeTitle      bool      `json:"includeTitle"`
	IncludeDisclaimer bool      `json:"includeDisclaimer"`
	ManualDurations   []float64 `json:"manualDurations,omitempty"`
}

func ExportReplayVideo(ctx context.Context, outputPath string, timeline ReplayTimeline, settings ReplayExportSettings, onProgress func(float64)) error {
	if outputPath == "" {
		return fmt.Errorf("choose an output file")
	}
	if !strings.EqualFold(filepath.Ext(outputPath), ".mp4") {
		return fmt.Errorf("video export requires an .mp4 filename")
	}
	steps := BuildReplaySteps(timeline)
	if len(steps) == 0 {
		return fmt.Errorf("this session has no replay events to export")
	}
	durations, err := replayDurations(settings, len(steps))
	if err != nil {
		return err
	}
	return encodeReplayMP4(ctx, outputPath, timeline, steps, durations, settings, onProgress)
}

func replayDurations(settings ReplayExportSettings, count int) ([]float64, error) {
	var duration float64
	switch settings.Pacing {
	case "slow":
		duration = 6
	case "normal", "":
		duration = 4
	case "fast":
		duration = 2
	case "click":
		if len(settings.ManualDurations) != count {
			return nil, fmt.Errorf("advance-on-click needs one recorded duration per action")
		}
		durations := append([]float64(nil), settings.ManualDurations...)
		for _, value := range durations {
			if value < 0.5 || value > 300 || math.IsNaN(value) || math.IsInf(value, 0) {
				return nil, fmt.Errorf("manual replay durations must be between 0.5 and 300 seconds")
			}
		}
		return durations, nil
	default:
		return nil, fmt.Errorf("unsupported replay pacing %q", settings.Pacing)
	}
	durations := make([]float64, count)
	for index := range durations {
		durations[index] = duration
	}
	return durations, nil
}
