package gameui

import (
	"fmt"

	"github.com/PirxDanford/west-of-context/internal/game"
)

type ReplayTimeline struct {
	GameID        string        `json:"gameId"`
	GameVersion   string        `json:"gameVersion"`
	StoryID       string        `json:"storyId"`
	StoryTitle    string        `json:"storyTitle"`
	StateRevision uint64        `json:"stateRevision"`
	ActionCount   uint64        `json:"actionCount"`
	Events        []ReplayEvent `json:"events"`
}

type ReplayEvent struct {
	Kind          string            `json:"kind"`
	ActionNumber  uint64            `json:"actionNumber,omitempty"`
	StateRevision uint64            `json:"stateRevision"`
	Outcome       string            `json:"outcome,omitempty"`
	SceneName     string            `json:"sceneName,omitempty"`
	SceneText     string            `json:"sceneText,omitempty"`
	Status        game.ActionStatus `json:"status,omitempty"`
	Sequence      uint64            `json:"sequence,omitempty"`
	MIMEType      string            `json:"mimeType,omitempty"`
	Data          []byte            `json:"data,omitempty"`
	Loop          bool              `json:"loop,omitempty"`
	Volume        float64           `json:"volume,omitempty"`
}

type ReplayStep struct {
	ActionNumber  uint64            `json:"actionNumber"`
	StateRevision uint64            `json:"stateRevision"`
	Outcome       string            `json:"outcome,omitempty"`
	SceneName     string            `json:"sceneName,omitempty"`
	SceneText     string            `json:"sceneText,omitempty"`
	Status        game.ActionStatus `json:"status,omitempty"`
	ImageMIMEType string            `json:"imageMimeType,omitempty"`
	ImageData     []byte            `json:"imageData,omitempty"`
	AudioEvents   []ReplayEvent     `json:"audioEvents,omitempty"`
}

func BuildReplayTimeline(engine *game.Engine, gameID string) (ReplayTimeline, error) {
	context, err := engine.GetGameContext(gameID)
	if err != nil {
		return ReplayTimeline{}, err
	}
	actions, err := engine.ListGameActions(gameID, game.HistoryQuery{All: true})
	if err != nil {
		return ReplayTimeline{}, err
	}
	summaries, err := engine.ListPresentationArtifacts(gameID)
	if err != nil {
		return ReplayTimeline{}, err
	}

	artifactsByAction := make(map[uint64][]game.PresentationArtifact, len(summaries))
	for _, summary := range summaries {
		artifact, err := engine.GetPresentationArtifact(gameID, summary.Sequence)
		if err != nil {
			return ReplayTimeline{}, fmt.Errorf("read presentation artifact %d: %w", summary.Sequence, err)
		}
		artifactsByAction[artifact.ActionNumber] = append(artifactsByAction[artifact.ActionNumber], artifact)
	}

	timeline := ReplayTimeline{
		GameID:        context.GameID,
		GameVersion:   context.GameVersion,
		StoryID:       context.StoryID,
		StateRevision: context.StateRevision,
		ActionCount:   uint64(len(actions)),
		Events:        make([]ReplayEvent, 0, len(actions)+len(summaries)),
	}
	for _, summary := range engine.ListGames() {
		if summary.ID == gameID {
			timeline.StoryTitle = summary.StoryTitle
			break
		}
	}
	appendArtifacts := func(actionNumber uint64) {
		for _, artifact := range artifactsByAction[actionNumber] {
			timeline.Events = append(timeline.Events, ReplayEvent{
				Kind:          artifact.Kind,
				ActionNumber:  artifact.ActionNumber,
				StateRevision: artifact.StateRevision,
				Sequence:      artifact.Sequence,
				MIMEType:      artifact.MIMEType,
				Data:          artifact.Data,
				Loop:          artifact.Loop,
				Volume:        artifact.Volume,
			})
		}
	}
	scenes, err := engine.ListActionScenes(gameID)
	if err != nil {
		return ReplayTimeline{}, err
	}
	sceneByAction := make(map[uint64]game.ActionScene, len(scenes))
	for _, scene := range scenes {
		sceneByAction[scene.ActionNumber] = scene
	}
	appendArtifacts(0)
	for _, action := range actions {
		scene := sceneByAction[action.ActionNumber]
		timeline.Events = append(timeline.Events, ReplayEvent{
			Kind:          "action",
			ActionNumber:  action.ActionNumber,
			StateRevision: action.StateRevision,
			Outcome:       action.Outcome,
			SceneName:     scene.Name,
			SceneText:     scene.Description,
			Status:        action.Status,
		})
		appendArtifacts(action.ActionNumber)
	}
	return timeline, nil
}

func BuildReplaySteps(timeline ReplayTimeline) []ReplayStep {
	steps := make([]ReplayStep, 0, timeline.ActionCount)
	pending := make([]ReplayEvent, 0)
	var currentImage ReplayEvent
	for _, event := range timeline.Events {
		if event.Kind == "action" {
			step := ReplayStep{
				ActionNumber:  event.ActionNumber,
				StateRevision: event.StateRevision,
				Outcome:       event.Outcome,
				SceneName:     event.SceneName,
				SceneText:     event.SceneText,
				Status:        event.Status,
				ImageMIMEType: currentImage.MIMEType,
				ImageData:     append([]byte(nil), currentImage.Data...),
				AudioEvents:   append([]ReplayEvent(nil), pending...),
			}
			pending = pending[:0]
			steps = append(steps, step)
			continue
		}
		if event.MIMEType == "image/png" || event.MIMEType == "image/jpeg" {
			currentImage = event
			if len(steps) > 0 && steps[len(steps)-1].ActionNumber == event.ActionNumber {
				steps[len(steps)-1].ImageMIMEType = event.MIMEType
				steps[len(steps)-1].ImageData = append([]byte(nil), event.Data...)
			}
			continue
		}
		if event.MIMEType == "audio/wav" || event.MIMEType == "audio/ogg" || event.MIMEType == "audio/mpeg" || event.Kind == "stop_audio" {
			if len(steps) > 0 && steps[len(steps)-1].ActionNumber == event.ActionNumber {
				steps[len(steps)-1].AudioEvents = append(steps[len(steps)-1].AudioEvents, event)
			} else {
				pending = append(pending, event)
			}
		}
	}
	if len(steps) == 0 && (len(pending) > 0 || len(currentImage.Data) > 0) {
		steps = append(steps, ReplayStep{
			ImageMIMEType: currentImage.MIMEType,
			ImageData:     append([]byte(nil), currentImage.Data...),
			AudioEvents:   append([]ReplayEvent(nil), pending...),
		})
	}
	return steps
}
