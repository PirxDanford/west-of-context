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
