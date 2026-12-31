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
	Command       string            `json:"command,omitempty"`
	SceneName     string            `json:"sceneName,omitempty"`
	SceneText     string            `json:"sceneText,omitempty"`
	SceneEntities []string          `json:"sceneEntities,omitempty"`
	SceneExits    []string          `json:"sceneExits,omitempty"`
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
	SceneEntities []string          `json:"sceneEntities,omitempty"`
	SceneExits    []string          `json:"sceneExits,omitempty"`
	RecentActions []LiveAction      `json:"recentActions,omitempty"`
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
	initialScene, err := engine.InitialScene(gameID)
	if err != nil {
		return ReplayTimeline{}, err
	}
	sceneFields := func(scene game.ActionScene) ([]string, []string) {
		var entities, exits []string
		for _, entity := range scene.Entities {
			entities = append(entities, entity.Name)
		}
		for _, exit := range scene.Exits {
			exits = append(exits, formatExit(exit))
		}

		return entities, exits
	}
	initialEntities, initialExits := sceneFields(initialScene)
	appendArtifacts := func(actionNumber uint64) {
		for _, artifact := range artifactsByAction[actionNumber] {
			event := ReplayEvent{
				Kind:          artifact.Kind,
				ActionNumber:  artifact.ActionNumber,
				StateRevision: artifact.StateRevision,
				Sequence:      artifact.Sequence,
				MIMEType:      artifact.MIMEType,
				Data:          artifact.Data,
				Loop:          artifact.Loop,
				Volume:        artifact.Volume,
			}
			if actionNumber == 0 {
				event.SceneName = initialScene.Name
				event.SceneText = initialScene.Description
				event.SceneEntities = initialEntities
				event.SceneExits = initialExits
			}
			timeline.Events = append(timeline.Events, event)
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
	if len(artifactsByAction[0]) == 0 {
		timeline.Events = append(timeline.Events, ReplayEvent{
			Kind: "initial", StateRevision: 1, SceneName: initialScene.Name, SceneText: initialScene.Description,
			SceneEntities: initialEntities, SceneExits: initialExits,
		})
	}
	appendArtifacts(0)
	for _, action := range actions {
		scene := sceneByAction[action.ActionNumber]
		entities, exits := sceneFields(scene)
		timeline.Events = append(timeline.Events, ReplayEvent{
			Kind:          "action",
			ActionNumber:  action.ActionNumber,
			StateRevision: action.StateRevision,
			Outcome:       action.Outcome,
			Command:       action.Command,
			SceneName:     scene.Name,
			SceneText:     scene.Description,
			SceneEntities: entities,
			SceneExits:    exits,
			Status:        action.Status,
		})
		appendArtifacts(action.ActionNumber)
	}
	return timeline, nil
}

func BuildReplaySteps(timeline ReplayTimeline) []ReplayStep {
	steps := make([]ReplayStep, 0, timeline.ActionCount)
	var current ReplayStep
	var recentActions []LiveAction
	hasCurrent := false
	actionWithoutArtifact := false
	for _, event := range timeline.Events {
		if event.Kind == "action" || event.Kind == "initial" {
			if event.Kind == "action" {
				recentActions = append([]LiveAction{{Number: event.ActionNumber, Command: event.Command, Outcome: event.Outcome, Status: string(event.Status)}}, recentActions...)
				if len(recentActions) > liveActionLimit {
					recentActions = recentActions[:liveActionLimit]
				}
			}
			if hasCurrent && current.StateRevision != event.StateRevision {
				current.ImageMIMEType = ""
				current.ImageData = nil
			}
			current = ReplayStep{
				ActionNumber:  event.ActionNumber,
				StateRevision: event.StateRevision,
				Outcome:       event.Outcome,
				SceneName:     event.SceneName,
				SceneText:     event.SceneText,
				SceneEntities: event.SceneEntities,
				SceneExits:    event.SceneExits,
				RecentActions: append([]LiveAction(nil), recentActions...),
				Status:        event.Status,
				ImageMIMEType: current.ImageMIMEType,
				ImageData:     append([]byte(nil), current.ImageData...),
			}
			steps = append(steps, current)
			hasCurrent = true
			actionWithoutArtifact = true
			continue
		}
		isImage := event.MIMEType == "image/png" || event.MIMEType == "image/jpeg"
		isAudio := event.MIMEType == "audio/wav" || event.MIMEType == "audio/ogg" || event.MIMEType == "audio/mpeg" || event.Kind == "stop_audio"
		if !isImage && !isAudio {
			continue
		}
		if !hasCurrent {
			current = ReplayStep{ActionNumber: event.ActionNumber, StateRevision: event.StateRevision, SceneName: event.SceneName, SceneText: event.SceneText, SceneEntities: event.SceneEntities, SceneExits: event.SceneExits}
			hasCurrent = true
		} else {
			current.AudioEvents = nil
		}
		if isImage {
			current.ImageMIMEType = event.MIMEType
			current.ImageData = append([]byte(nil), event.Data...)
		} else {
			current.AudioEvents = []ReplayEvent{event}
		}
		if actionWithoutArtifact {
			steps[len(steps)-1] = current
		} else {
			steps = append(steps, current)
		}
		actionWithoutArtifact = false
	}
	return steps
}
