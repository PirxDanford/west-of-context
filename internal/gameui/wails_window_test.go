package gameui

import (
	"encoding/base64"
	"testing"

	"github.com/PirxDanford/west-of-context/internal/game"
)

func TestWailsWindowProjectsDashboardAndSessionMetadata(t *testing.T) {
	engine := game.NewEngine("1.4.0")
	controller := NewController()
	controller.SetStorylineCount(2)
	controller.SetLastOperation("Action 3 completed")
	controller.SetLastOutcome("The gate opens.")
	window := NewWailsWindow(engine, controller, ConnectionActions{
		Status: func() ConnectionStatus {
			return ConnectionStatus{Listening: true, LocalURL: "http://127.0.0.1:9000/mcp"}
		},
	})

	dashboard := window.GetDashboardState()
	if !dashboard.Connection.Listening || dashboard.Connection.LocalURL != "http://127.0.0.1:9000/mcp" {
		t.Fatalf("connection projection = %#v", dashboard.Connection)
	}
	if dashboard.StorylineCount != 2 || dashboard.LatestOperation != "Action 3 completed" || dashboard.LatestOutcome != "The gate opens." || dashboard.Session != nil {
		t.Fatalf("library projection = %#v", dashboard)
	}

	story := game.Storyline{
		ID:            "test-story",
		Version:       "1.0.0",
		Title:         "Test Story",
		StartLocation: "start",
		Locations: map[string]game.Location{
			"start": {ID: "start", Name: "Start"},
		},
	}
	started, err := engine.StartGame(story)
	if err != nil {
		t.Fatalf("StartGame() error = %v", err)
	}
	for range 3 {
		if _, err := engine.Look(started.ID, game.VerbosityNormal); err != nil {
			t.Fatalf("Look() error = %v", err)
		}
	}
	controller.ShowGame(started.ID)

	dashboard = window.GetDashboardState()
	if dashboard.Session == nil || dashboard.Session.GameID != started.ID || dashboard.Session.StoryID != story.ID || dashboard.Session.ActionCount != 3 {
		t.Fatalf("session projection = %#v", dashboard.Session)
	}
	if dashboard.Scene == nil || dashboard.Scene.Name != "Start" || len(dashboard.RecentActions) != 3 || dashboard.RecentActions[0].Number != 3 {
		t.Fatalf("live projection = %#v / %#v", dashboard.Scene, dashboard.RecentActions)
	}
}

func TestWailsWindowProjectsOnlyCurrentSceneImage(t *testing.T) {
	engine := game.NewEngine("1.4.0")
	started, err := engine.StartGame(game.Storyline{
		ID:            "test-story",
		Version:       "1.0.0",
		Title:         "Test Story",
		StartLocation: "start",
		Locations: map[string]game.Location{
			"start": {ID: "start", Name: "Start"},
		},
	})
	if err != nil {
		t.Fatalf("StartGame() error = %v", err)
	}
	context, err := engine.GetGameContext(started.ID)
	if err != nil {
		t.Fatalf("GetGameContext() error = %v", err)
	}
	controller := NewController()
	controller.ShowGame(started.ID)
	window := NewWailsWindow(engine, controller, ConnectionActions{})
	imageData := []byte("png-data")
	controller.SetSceneImage(started.ID, context.StateRevision, "image/png", imageData)
	if dashboard := window.GetDashboardState(); dashboard.SceneSequence != 1 {
		t.Fatalf("scene sequence = %d, want 1", dashboard.SceneSequence)
	}

	presentation := window.GetScenePresentation()
	if presentation == nil || presentation.GameID != started.ID || presentation.StateRevision != context.StateRevision || presentation.DataBase64 != base64.StdEncoding.EncodeToString(imageData) {
		t.Fatalf("scene presentation = %#v", presentation)
	}

	controller.SetSceneImage(started.ID, context.StateRevision+1, "image/png", imageData)
	if presentation := window.GetScenePresentation(); presentation != nil {
		t.Fatalf("stale scene presentation = %#v, want nil", presentation)
	}
}

func TestBuildReplayTimelinePreservesActionAndArtifactOrder(t *testing.T) {
	engine := game.NewEngine("1.4.0")
	started, err := engine.StartGame(game.Storyline{
		ID:            "test-story",
		Version:       "1.0.0",
		Title:         "Test Story",
		StartLocation: "start",
		Locations: map[string]game.Location{
			"start": {ID: "start", Name: "Start"},
		},
	})
	if err != nil {
		t.Fatalf("StartGame() error = %v", err)
	}
	first, err := engine.Look(started.ID, game.VerbosityNormal)
	if err != nil {
		t.Fatalf("Look() error = %v", err)
	}
	if _, err := engine.AddPresentationArtifact(started.ID, first.StateRevision, "image/png", []byte("image"), false, 1); err != nil {
		t.Fatalf("AddPresentationArtifact(image) error = %v", err)
	}
	if _, err := engine.AddPresentationArtifact(started.ID, first.StateRevision, "audio/wav", []byte("audio"), true, 0.5); err != nil {
		t.Fatalf("AddPresentationArtifact(audio) error = %v", err)
	}
	if _, err := engine.RecordPresentationEvent(started.ID, first.StateRevision, "stop_audio"); err != nil {
		t.Fatalf("RecordPresentationEvent() error = %v", err)
	}
	if _, err := engine.Look(started.ID, game.VerbosityNormal); err != nil {
		t.Fatalf("second Look() error = %v", err)
	}

	timeline, err := BuildReplayTimeline(engine, started.ID)
	if err != nil {
		t.Fatalf("BuildReplayTimeline() error = %v", err)
	}
	if timeline.GameID != started.ID || timeline.ActionCount != 2 || len(timeline.Events) != 5 {
		t.Fatalf("timeline metadata/events = %#v, want 2 actions and 5 ordered events", timeline)
	}
	wantKinds := []string{"action", "media", "media", "stop_audio", "action"}
	for index, want := range wantKinds {
		if timeline.Events[index].Kind != want {
			t.Fatalf("event %d kind = %q, want %q", index, timeline.Events[index].Kind, want)
		}
	}
	if timeline.Events[1].Sequence != 1 || timeline.Events[2].Sequence != 2 || timeline.Events[2].Volume != 0.5 || !timeline.Events[2].Loop {
		t.Fatalf("media events = %#v, want saved sequence and audio options", timeline.Events[1:3])
	}
	if timeline.Events[0].Outcome == "" || timeline.Events[0].Status != game.ActionApplied {
		t.Fatalf("action event = %#v, want player-facing outcome and status", timeline.Events[0])
	}
	steps := BuildReplaySteps(timeline)
	if len(steps) != 2 || steps[0].ImageMIMEType != "image/png" || string(steps[0].ImageData) != "image" {
		t.Fatalf("replay steps = %#v, want image associated with first action", steps)
	}
	if len(steps[0].AudioEvents) != 2 || steps[0].AudioEvents[0].Volume != 0.5 || steps[0].AudioEvents[1].Kind != "stop_audio" {
		t.Fatalf("audio events = %#v, want saved audio settings followed by stop", steps[0].AudioEvents)
	}
}
