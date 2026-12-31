package gameui

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/PirxDanford/west-of-context/internal/game"
)

func TestDiagnosticReportUsesOnlyApprovedSnapshotFields(t *testing.T) {
	tests := []struct {
		name     string
		status   *ConnectionStatus
		listener string
		category string
	}{
		{"unavailable", nil, "unavailable", "unavailable"},
		{"running", &ConnectionStatus{Listening: true, Message: "private-message", LocalURL: "private-url"}, "running", "none"},
		{"credential error", &ConnectionStatus{ErrorCategory: ConnectionErrorCredentialStore, Message: "private-message"}, "stopped", "credential store unavailable"},
		{"listener error", &ConnectionStatus{ErrorCategory: ConnectionErrorListenerStart}, "stopped", "listener could not start"},
		{"stopped", &ConnectionStatus{ErrorCategory: ConnectionErrorListenerStopped}, "stopped", "listener stopped"},
		{"unknown error", &ConnectionStatus{ErrorCategory: "private-category"}, "stopped", "unavailable"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			actions := ConnectionActions{}
			if test.status != nil {
				actions.Status = func() ConnectionStatus {
					calls++
					return *test.status
				}
			}
			window := NewWailsWindow(nil, nil, actions)
			session := window.BeginDiagnosticReport()
			report, err := window.GetDiagnosticReport(session)
			if err != nil {
				t.Fatal(err)
			}
			for _, expected := range []string{
				"Report schema: 1",
				"Product version: " + game.CurrentGameVersion,
				"Operating system: " + runtime.GOOS,
				"MCP listener: " + test.listener,
				"Connection issue: " + test.category,
			} {
				if !strings.Contains(report, expected) {
					t.Errorf("report does not contain %q: %q", expected, report)
				}
			}
			if strings.Contains(report, "private-") {
				t.Errorf("report exposed unapproved connection data: %q", report)
			}
			if test.status != nil && calls != 1 {
				t.Errorf("connection status calls = %d, want one on-demand read", calls)
			}
		})
	}
}

func TestDiagnosticReportSharingRequiresCurrentReviewedReport(t *testing.T) {
	window := NewWailsWindow(nil, nil, ConnectionActions{})
	if err := window.CopyDiagnosticReport(0, "arbitrary report"); err == nil {
		t.Fatal("CopyDiagnosticReport() accepted a report before generation")
	}
	if err := window.OpenIssueForm(0); err == nil {
		t.Fatal("OpenIssueForm() opened without a generated report")
	}
	session := window.BeginDiagnosticReport()
	report, err := window.GetDiagnosticReport(session)
	if err != nil {
		t.Fatal(err)
	}
	if err := window.CopyDiagnosticReport(session, report+"\nchanged"); err == nil {
		t.Fatal("CopyDiagnosticReport() accepted content different from the generated report")
	}
	if err := window.CopyDiagnosticReport(session, report); err == nil {
		t.Fatal("CopyDiagnosticReport() should surface missing clipboard context")
	}
	window.CloseDiagnosticReport(session)
	if err := window.CopyDiagnosticReport(session, report); err == nil {
		t.Fatal("CopyDiagnosticReport() accepted a report after it was discarded")
	}
	if err := window.OpenIssueForm(session); err == nil {
		t.Fatal("OpenIssueForm() opened after the report was discarded")
	}
}

func TestDiagnosticReportSessionsDiscardStaleReviews(t *testing.T) {
	window := NewWailsWindow(nil, nil, ConnectionActions{})
	stale := window.BeginDiagnosticReport()
	current := window.BeginDiagnosticReport()
	window.CloseDiagnosticReport(stale)
	if _, err := window.GetDiagnosticReport(stale); err == nil {
		t.Fatal("GetDiagnosticReport() accepted a stale review")
	}
	if _, err := window.GetDiagnosticReport(current); err != nil {
		t.Fatalf("GetDiagnosticReport(current review) error = %v", err)
	}
	window.CloseDiagnosticReport(current)
	if _, err := window.GetDiagnosticReport(current); err == nil {
		t.Fatal("GetDiagnosticReport() accepted a closed review")
	}
}

func TestPlayActionRunsPuzzleInSelectedGame(t *testing.T) {
	engine := game.NewEngine("1.0.0")
	story := game.Storyline{ID: "test", Version: "1.0.0", Title: "Test", StartLocation: "room",
		Locations: map[string]game.Location{"room": {ID: "room", Name: "Room", Puzzles: []game.Puzzle{{
			ID: "riddle", Prompt: "Answer?", AcceptedAnswers: []string{"yes"}, SuccessOutcome: "Good.", FailureOutcome: "No.",
		}}}}}
	started, err := engine.StartGame(story)
	if err != nil {
		t.Fatal(err)
	}
	controller := NewController()
	controller.ShowGame(started.ID)
	window := NewWailsWindow(engine, controller, ConnectionActions{})
	if _, err := window.PlayAction(started.ID, "answer", "riddle", "yes"); err == nil {
		t.Fatal("PlayAction was available outside an isolated playtest")
	}
	window.EnablePlaytestControls()
	result, err := window.PlayAction(started.ID, "answer", "riddle", "yes")
	if err != nil || !strings.HasPrefix(result.Outcome, "Correct.") {
		t.Fatalf("PlayAction = %#v, %v", result, err)
	}
	dashboard := window.GetDashboardState()
	if len(dashboard.Puzzles) != 1 || !dashboard.Puzzles[0].Solved || dashboard.LatestOutcome != result.Outcome {
		t.Fatalf("dashboard = %#v", dashboard)
	}
	if _, err := window.PlayAction("different-game", "answer", "riddle", "yes"); err == nil {
		t.Fatal("PlayAction accepted a different game")
	}
}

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
	if timeline.GameID != started.ID || timeline.ActionCount != 2 || len(timeline.Events) != 6 {
		t.Fatalf("timeline metadata/events = %#v, want the initial scene and 5 ordered events", timeline)
	}
	wantKinds := []string{"initial", "action", "media", "media", "stop_audio", "action"}
	for index, want := range wantKinds {
		if timeline.Events[index].Kind != want {
			t.Fatalf("event %d kind = %q, want %q", index, timeline.Events[index].Kind, want)
		}
	}
	if timeline.Events[2].Sequence != 1 || timeline.Events[3].Sequence != 2 || timeline.Events[3].Volume != 0.5 || !timeline.Events[3].Loop {
		t.Fatalf("media events = %#v, want saved sequence and audio options", timeline.Events[2:4])
	}
	if timeline.Events[1].Outcome == "" || timeline.Events[1].Status != game.ActionApplied {
		t.Fatalf("action event = %#v, want player-facing outcome and status", timeline.Events[1])
	}
	steps := BuildReplaySteps(timeline)
	if len(steps) != 5 || steps[0].SceneName != "Start" || steps[1].ImageMIMEType != "image/png" || string(steps[1].ImageData) != "image" {
		t.Fatalf("replay steps = %#v, want image and separate audio events", steps)
	}
	if len(steps[2].AudioEvents) != 1 || steps[2].AudioEvents[0].Volume != 0.5 || len(steps[3].AudioEvents) != 1 || steps[3].AudioEvents[0].Kind != "stop_audio" {
		t.Fatalf("audio steps = %#v, want saved audio settings followed by stop", steps)
	}
}

func TestReplayStepsKeepImagesInOrderAndClearStaleImages(t *testing.T) {
	steps := BuildReplaySteps(ReplayTimeline{ActionCount: 2, Events: []ReplayEvent{
		{Kind: "action", ActionNumber: 1, StateRevision: 1},
		{Kind: "media", ActionNumber: 1, StateRevision: 1, MIMEType: "image/png", Data: []byte("first")},
		{Kind: "media", ActionNumber: 1, StateRevision: 1, MIMEType: "image/png", Data: []byte("second")},
		{Kind: "action", ActionNumber: 2, StateRevision: 2},
	}})
	if len(steps) != 3 || string(steps[0].ImageData) != "first" || string(steps[1].ImageData) != "second" || len(steps[2].ImageData) != 0 {
		t.Fatalf("replay steps = %#v; want both images in order and no stale image", steps)
	}
}

func TestReplayIncludesMediaBeforeFirstAction(t *testing.T) {
	engine := game.NewEngine("1.4.0")
	started, err := engine.StartGame(game.Storyline{
		ID: "test-story", Version: "1.0.0", Title: "Test", StartLocation: "start",
		Locations: map[string]game.Location{"start": {ID: "start", Name: "Starting room"}},
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := engine.AddPresentationArtifact(started.ID, started.StateRevision, "image/png", []byte("first"), false, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.AddPresentationArtifact(started.ID, started.StateRevision, "image/png", []byte("second"), false, 1); err != nil {
		t.Fatal(err)
	}
	timeline, err := BuildReplayTimeline(engine, started.ID)
	if err != nil {
		t.Fatal(err)
	}
	steps := BuildReplaySteps(timeline)
	if len(steps) != 2 || steps[0].SceneName != "Starting room" || string(steps[0].ImageData) != "first" || string(steps[1].ImageData) != "second" {
		t.Fatalf("initial replay steps = %#v; want both images in the starting scene", steps)
	}
}

func TestReplayReviewUsesFrozenSnapshot(t *testing.T) {
	engine := game.NewEngine("1.4.0")
	started, err := engine.StartGame(game.Storyline{
		ID: "test-story", Version: "1.0.0", Title: "Test", StartLocation: "start",
		Locations: map[string]game.Location{"start": {ID: "start", Name: "Starting room"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	window := NewWailsWindow(engine, nil, ConnectionActions{})
	before, err := engine.ExportSave(started.ID)
	if err != nil {
		t.Fatal(err)
	}
	session, err := window.BeginReplayReview(started.ID)
	if err != nil {
		t.Fatal(err)
	}
	after, err := engine.ExportSave(started.ID)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("starting replay review changed the source save")
	}
	if _, err := engine.Look(started.ID, game.VerbosityNormal); err != nil {
		t.Fatal(err)
	}
	timeline, err := window.replayReview(session)
	if err != nil {
		t.Fatal(err)
	}
	steps := BuildReplaySteps(timeline)
	if timeline.GameID != started.ID || timeline.ActionCount != 0 || len(steps) != 1 || steps[0].SceneName != "Starting room" {
		t.Fatalf("snapshot changed or lost initial scene: %#v %#v", timeline, steps)
	}
	next, err := window.BeginReplayReview(started.ID)
	if err != nil {
		t.Fatal(err)
	}
	window.CloseReplayReview(session)
	if _, err := window.replayReview(session); err == nil {
		t.Fatal("stale review remains available")
	}
	if timeline, err := window.replayReview(next); err != nil || timeline.ActionCount != 1 {
		t.Fatalf("new review = %#v, %v", timeline, err)
	}
	window.CloseReplayReview(next)
	if _, err := window.replayReview(next); err == nil {
		t.Fatal("closed review remains available")
	}
}

func TestReplayExcludesHiddenSaveContents(t *testing.T) {
	engine := game.NewEngine("1.4.0")
	started, err := engine.StartGame(game.Storyline{
		ID: "test-story", Version: "1.0.0", Title: "Test", StartLocation: "start",
		QuestFlags: map[string]bool{"private-quest-secret": true},
		Locations: map[string]game.Location{
			"start": {
				ID: "start", Name: "Starting room", Description: "Visible description",
				Entities: []game.Entity{{ID: "hidden-entity-secret", Name: "hidden-name-secret", Visible: false}},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := engine.ExportSave(started.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(saved, []byte("private-quest-secret")) || !bytes.Contains(saved, []byte("hidden-name-secret")) {
		t.Fatal("test save must contain the hidden data")
	}
	window := NewWailsWindow(engine, nil, ConnectionActions{})
	session, err := window.BeginReplayReview(started.ID)
	if err != nil {
		t.Fatal(err)
	}
	timeline, err := window.replayReview(session)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(timeline)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"private-quest-secret", "hidden-entity-secret", "hidden-name-secret"} {
		if bytes.Contains(encoded, []byte(secret)) {
			t.Fatalf("replay includes hidden save data %q", secret)
		}
	}
	preview, err := window.GetReplayPreview(session, 0, ReplayExportSettings{})
	if err != nil {
		t.Fatal(err)
	}
	if preview.SceneText != "Visible description" {
		t.Fatalf("preview scene = %q", preview.SceneText)
	}
}

func TestReplayShowsVisibleSceneAndRecentActions(t *testing.T) {
	engine := game.NewEngine("1.4.0")
	started, err := engine.StartGame(game.Storyline{
		ID: "test-story", Version: "1.0.0", Title: "Test", StartLocation: "start",
		Locations: map[string]game.Location{
			"start": {
				ID: "start", Name: "Start", Exits: map[string]string{"north": "hall"},
				Entities: []game.Entity{{ID: "lamp", Name: "Lamp", Visible: true}, {ID: "secret", Name: "Hidden", Visible: false}},
			},
			"hall": {ID: "hall", Name: "Hall", Entities: []game.Entity{{ID: "desk", Name: "Desk", Visible: true}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Move(started.ID, "north", game.VerbosityNormal); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Move(started.ID, "south", game.VerbosityNormal); err != nil {
		t.Fatal(err)
	}
	timeline, err := BuildReplayTimeline(engine, started.ID)
	if err != nil {
		t.Fatal(err)
	}
	steps := BuildReplaySteps(timeline)
	if len(steps) != 3 || strings.Join(steps[0].SceneEntities, ",") != "Lamp" || strings.Join(steps[0].SceneExits, ",") != "north: unexplored" {
		t.Fatalf("initial scene = %#v", steps)
	}
	last := steps[2]
	if last.SceneName != "Hall" || strings.Join(last.SceneEntities, ",") != "Desk" || len(last.RecentActions) != 2 ||
		last.RecentActions[0].Command != "move south" || last.RecentActions[0].Status != string(game.ActionRejected) ||
		last.RecentActions[1].Command != "move north" {
		t.Fatalf("final scene or action log = %#v", last)
	}
	for range liveActionLimit {
		if _, err := engine.Look(started.ID, game.VerbosityNormal); err != nil {
			t.Fatal(err)
		}
	}
	timeline, err = BuildReplayTimeline(engine, started.ID)
	if err != nil {
		t.Fatal(err)
	}
	steps = BuildReplaySteps(timeline)
	actions := steps[len(steps)-1].RecentActions
	if len(actions) != liveActionLimit || actions[0].Number != 14 || actions[len(actions)-1].Number != 3 {
		t.Fatalf("recent action limit/order = %#v", actions)
	}
}

func TestReplayFramesRequireValidReviewAndDimensions(t *testing.T) {
	engine := game.NewEngine("1.4.0")
	started, err := engine.StartGame(game.Storyline{
		ID: "test-story", Version: "1.0.0", Title: "Test", StartLocation: "start",
		Locations: map[string]game.Location{"start": {ID: "start", Name: "Start"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	window := NewWailsWindow(engine, nil, ConnectionActions{})
	session, err := window.BeginReplayReview(started.ID)
	if err != nil {
		t.Fatal(err)
	}
	frame, err := renderReplayIntro(ReplayTimeline{StoryTitle: "Test"}, ReplayExportSettings{IncludeTitle: true})
	if err != nil {
		t.Fatal(err)
	}
	encoded := base64.StdEncoding.EncodeToString(frame)
	if err := window.StoreReplayFrame(session, 0, encoded); err != nil {
		t.Fatal(err)
	}
	if window.replayFrames[0] != encoded {
		t.Fatal("reviewed frame was not stored")
	}
	timeline, err := window.replayReview(session)
	if err != nil {
		t.Fatal(err)
	}
	if err := ExportReplayVideo(context.Background(), filepath.Join(t.TempDir(), "incomplete.mp4"), timeline, ReplayExportSettings{}, nil, nil); err == nil {
		t.Fatal("accepted an export without a reviewed frame")
	}
	for _, invalid := range []struct {
		session uint64
		index   int
		frame   string
	}{
		{session, -1, encoded},
		{session, 1, encoded},
		{session, 0, base64.StdEncoding.EncodeToString([]byte("not a PNG"))},
		{session, 0, "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAusB9Y9ZlWQAAAAASUVORK5CYII="},
		{session + 1, 0, encoded},
	} {
		if err := window.StoreReplayFrame(invalid.session, invalid.index, invalid.frame); err == nil {
			t.Fatalf("accepted invalid review frame: session %d index %d", invalid.session, invalid.index)
		}
	}
	window.CloseReplayReview(session)
	if err := window.StoreReplayFrame(session, 0, encoded); err == nil {
		t.Fatal("accepted a frame for a closed review")
	}
}

func TestManualReplayDurations(t *testing.T) {
	durations, err := replayDurations(ReplayExportSettings{Pacing: "click", ManualDurations: []float64{0.1, 601}}, 2)
	if err != nil || len(durations) != 2 || durations[0] != 0.1 || durations[1] != 601 {
		t.Fatalf("manual durations = %v, %v", durations, err)
	}
	for _, durations := range [][]float64{{0}, {-1}, {1, 2}} {
		if _, err := replayDurations(ReplayExportSettings{Pacing: "click", ManualDurations: durations}, 1); err == nil {
			t.Fatalf("accepted invalid manual durations %v", durations)
		}
	}
}

func TestReplayIntroRejectsTitleThatCannotFit(t *testing.T) {
	if _, err := renderReplayIntro(ReplayTimeline{StoryTitle: strings.Repeat("W", 80)}, ReplayExportSettings{IncludeTitle: true}); err != nil {
		t.Fatalf("a title that fits at a smaller font size was rejected: %v", err)
	}
	_, err := renderReplayIntro(ReplayTimeline{StoryTitle: strings.Repeat("W", 10000)}, ReplayExportSettings{IncludeTitle: true})
	if err == nil {
		t.Fatal("accepted a title too long to fit in the intro")
	}
}

func TestReplayPaginatesLongTextWithoutRepeatingAudio(t *testing.T) {
	scene := "  First\nline  " + strings.Repeat("description ", 500) + strings.Repeat("x", 400)
	steps, err := prepareReplaySteps(ReplayTimeline{Events: []ReplayEvent{
		{Kind: "action", ActionNumber: 1, StateRevision: 1, SceneText: scene},
		{Kind: "media", ActionNumber: 1, StateRevision: 1, MIMEType: "audio/wav", Data: []byte("audio")},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) < 2 || len(steps[0].AudioEvents) != 1 {
		t.Fatalf("expected multiple pages with audio on the first: %d", len(steps))
	}
	var text strings.Builder
	for index, step := range steps {
		text.WriteString(step.SceneText)
		if index > 0 && len(step.AudioEvents) != 0 {
			t.Fatal("audio restarted on a continuation page")
		}
	}
	if text.String() != scene {
		t.Fatal("pagination lost scene text")
	}
}

func TestReplayVideoEncoderIntegration(t *testing.T) {
	helper := os.Getenv("WEST_OF_CONTEXT_REPLAY_ENCODER")
	if helper == "" {
		t.Skip("set WEST_OF_CONTEXT_REPLAY_ENCODER to test the compiled encoder")
	}
	output := filepath.Join(t.TempDir(), "replay.mp4")
	const samples = 44100 * 2
	wav := make([]byte, 44+samples*4)
	copy(wav, "RIFF")
	binary.LittleEndian.PutUint32(wav[4:], uint32(len(wav)-8))
	copy(wav[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(wav[16:], 16)
	binary.LittleEndian.PutUint16(wav[20:], 1)
	binary.LittleEndian.PutUint16(wav[22:], 2)
	binary.LittleEndian.PutUint32(wav[24:], 44100)
	binary.LittleEndian.PutUint32(wav[28:], 44100*4)
	binary.LittleEndian.PutUint16(wav[32:], 4)
	binary.LittleEndian.PutUint16(wav[34:], 16)
	copy(wav[36:], "data")
	binary.LittleEndian.PutUint32(wav[40:], samples*4)
	for i := 0; i < samples; i++ {
		sample := int16(12000 * math.Sin(2*math.Pi*440*float64(i)/44100))
		binary.LittleEndian.PutUint16(wav[44+i*4:], uint16(sample))
		binary.LittleEndian.PutUint16(wav[46+i*4:], uint16(sample))
	}
	decoded, err := decodeAudio(44100, "audio/wav", wav)
	if err != nil {
		t.Fatal(err)
	}
	pcm, err := io.ReadAll(decoded)
	if err != nil || len(pcm) == 0 || bytes.Count(pcm, []byte{0}) == len(pcm) {
		t.Fatal("test audio did not decode to audible samples")
	}
	timeline := ReplayTimeline{StoryTitle: "Test", Events: []ReplayEvent{
		{Kind: "action", ActionNumber: 1, StateRevision: 1, SceneName: "Room", Outcome: "You look around."},
		{Kind: "media", ActionNumber: 1, StateRevision: 1, MIMEType: "audio/wav", Data: wav, Volume: 1},
	}}
	frame, err := renderReplayIntro(timeline, ReplayExportSettings{IncludeTitle: true})
	if err != nil {
		t.Fatal(err)
	}
	frames := []string{base64.StdEncoding.EncodeToString(frame)}
	var progress float64
	err = ExportReplayVideo(context.Background(), output, timeline, ReplayExportSettings{
		Pacing: "click", ManualDurations: []float64{2}, AudioVolume: 1,
	}, frames, func(value float64) { progress = value })
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{"ftyp", "moov", "avc1", "mp4a"} {
		if !bytes.Contains(data, []byte(marker)) {
			t.Errorf("video missing MP4 marker %q", marker)
		}
	}
	if copyPath := os.Getenv("WEST_OF_CONTEXT_REPLAY_TEST_OUTPUT"); copyPath != "" {
		if err := os.WriteFile(copyPath, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if progress != 1 {
		t.Fatalf("final progress = %v", progress)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startedEncoding := false
	if err := ExportReplayVideo(ctx, output, timeline, ReplayExportSettings{
		Pacing: "click", ManualDurations: []float64{2}, AudioVolume: 1,
	}, frames, func(value float64) {
		if value > 0.1 && value < 1 {
			startedEncoding = true
			cancel()
		}
	}); err == nil {
		t.Fatal("canceled export succeeded")
	}
	if !startedEncoding {
		t.Fatal("export was not canceled during encoding")
	}
	after, err := os.ReadFile(output)
	if err != nil || !bytes.Equal(data, after) {
		t.Fatal("canceled export changed the existing video")
	}
}
