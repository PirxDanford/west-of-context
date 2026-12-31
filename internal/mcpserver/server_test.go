package mcpserver

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PirxDanford/west-of-context/internal/game"
	"github.com/PirxDanford/west-of-context/internal/gameui"
	"github.com/PirxDanford/west-of-context/internal/storylib"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPPuzzleAnswersDoNotExposeSolutions(t *testing.T) {
	story := testStory()
	location := story.Locations[story.StartLocation]
	location.Puzzles = []game.Puzzle{{
		ID: "riddle", Prompt: "Choose.", Choices: []string{"moon", "sun"}, AcceptedAnswers: []string{"sun"},
		SuccessOutcome: "Correct door opens.", FailureOutcome: "Nothing happens.",
		Hint: "Look up.", HintTrigger: "request",
	}}
	story.Locations[story.StartLocation] = location
	engine := game.NewEngine("1.4.0")
	session := connectTestClient(t, New(engine, "1.4.0", map[string]game.Storyline{"demo": story}))
	started := callTool[game.GameSummary](t, session, "start_game", map[string]any{"story_id": "demo"})
	state := callTool[game.GameContext](t, session, "get_game_context", map[string]any{"game_id": started.ID})
	raw, err := json.Marshal(state)
	if err != nil || strings.Contains(string(raw), "accepted_answers") || strings.Contains(string(raw), "Look up.") {
		t.Fatalf("puzzle context leaks answer metadata or hint: %s (%v)", raw, err)
	}
	hint := callTool[game.ActionResult](t, session, "request_puzzle_hint", map[string]any{"game_id": started.ID, "puzzle_id": "riddle"})
	if hint.Outcome != "Look up." {
		t.Fatalf("hint = %#v", hint)
	}
	answer := callTool[game.ActionResult](t, session, "answer_puzzle", map[string]any{"game_id": started.ID, "puzzle_id": "riddle", "answer": " SUN "})
	if !strings.HasPrefix(answer.Outcome, "Correct.") {
		t.Fatalf("answer = %#v", answer)
	}
}

func TestMCPToolsStartGameMoveAndReadContextAndHistory(t *testing.T) {
	engine := game.NewEngine("1.4.0")
	server := New(engine, "0.3.0", map[string]game.Storyline{"demo": testStory()})
	clientSession := connectTestClient(t, server)
	if capabilities := clientSession.InitializeResult().Capabilities; capabilities == nil || capabilities.Logging != nil {
		t.Fatalf("MCP server capabilities = %#v, want logging capability disabled", capabilities)
	}

	tools, err := clientSession.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools() error = %v", err)
	}
	for _, name := range []string{"start_game", "list_games", "get_storyline_presentation_profiles", "get_game_context", "get_game_options", "set_game_options", "save_game", "load_game", "move", "interact", "take_item", "talk", "use_item", "answer_puzzle", "request_puzzle_hint", "list_game_actions", "get_game_action", "list_game_media", "get_game_media"} {
		if !hasTool(tools.Tools, name) {
			t.Errorf("MCP server did not advertise tool %q", name)
		}
	}

	started := callTool[game.GameSummary](t, clientSession, "start_game", map[string]any{"story_id": "demo"})
	if started.ID == "" || started.GameVersion != "1.4.0" {
		t.Fatalf("start_game result = %#v", started)
	}
	options := callTool[game.GameOptions](t, clientSession, "get_game_options", map[string]any{"game_id": started.ID})
	if !options.ShowTextAnswer || options.Verbosity != game.VerbosityNormal || options.WaitForMedia || options.MediaWaitTimeoutSeconds != 0 {
		t.Fatalf("default MCP game options = %#v", options)
	}
	updated := callTool[game.GameOptions](t, clientSession, "set_game_options", map[string]any{
		"game_id":                    started.ID,
		"show_text_answer":           false,
		"verbosity":                  "low",
		"wait_for_media":             true,
		"media_wait_timeout_seconds": 600,
	})
	if updated.ShowTextAnswer || updated.Verbosity != game.VerbosityLow || !updated.WaitForMedia || updated.MediaWaitTimeoutSeconds != 600 {
		t.Fatalf("updated MCP game options = %#v", updated)
	}
	look := callTool[game.ActionResult](t, clientSession, "look", map[string]any{"game_id": started.ID})
	if look.Verbosity != game.VerbosityLow {
		t.Fatalf("look verbosity = %q, want saved game preference low", look.Verbosity)
	}
	invalidVerbosity, err := clientSession.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "look",
		Arguments: map[string]any{"game_id": started.ID, "verbosity": "verbose"},
	})
	if err != nil {
		t.Fatalf("CallTool(look invalid verbosity) protocol error = %v, want tool error result", err)
	}
	if !invalidVerbosity.IsError {
		t.Fatal("look with unknown verbosity should return a tool error")
	}
	if len(invalidVerbosity.Content) != 1 {
		t.Fatalf("invalid verbosity error content = %#v, want one JSON text item", invalidVerbosity.Content)
	}
	errorText, ok := invalidVerbosity.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("invalid verbosity error content type = %T, want *mcp.TextContent", invalidVerbosity.Content[0])
	}
	var toolError struct {
		Reason              string `json:"reason"`
		SuggestedCorrection string `json:"suggested_correction"`
	}
	if err := json.Unmarshal([]byte(errorText.Text), &toolError); err != nil {
		t.Fatalf("decode invalid verbosity error: %v; text=%q", err, errorText.Text)
	}
	if toolError.Reason == "" || toolError.SuggestedCorrection == "" {
		t.Fatalf("invalid verbosity error = %#v, want separate reason and correction", toolError)
	}

	moved := callTool[game.ActionResult](t, clientSession, "move", map[string]any{
		"game_id":   started.ID,
		"direction": "east",
		"verbosity": "normal",
	})
	if moved.Status != game.ActionApplied || moved.ActionNumber != 2 || moved.StateRevision != 2 {
		t.Fatalf("move result = %#v", moved)
	}

	contextResult := callTool[game.GameContext](t, clientSession, "get_game_context", map[string]any{"game_id": started.ID})
	if contextResult.Location.ID != "garden" || contextResult.StateRevision != 2 {
		t.Fatalf("get_game_context result = %#v", contextResult)
	}

	scene, err := clientSession.ReadResource(context.Background(), &mcp.ReadResourceParams{URI: "woc://game/" + started.ID + "/scene"})
	if err != nil {
		t.Fatalf("ReadResource(scene) error = %v", err)
	}
	var sceneData struct {
		Location struct {
			ID string `json:"id"`
		} `json:"location"`
	}
	if len(scene.Contents) != 1 {
		t.Fatalf("scene resource returned %d contents, want 1", len(scene.Contents))
	}
	if err := json.Unmarshal([]byte(scene.Contents[0].Text), &sceneData); err != nil {
		t.Fatalf("decode scene resource: %v", err)
	}
	if sceneData.Location.ID != "garden" {
		t.Fatalf("scene resource location = %q, want garden", sceneData.Location.ID)
	}
	_, resourceErr := clientSession.ReadResource(context.Background(), &mcp.ReadResourceParams{URI: "woc://game/missing/scene"})
	if resourceErr == nil || !strings.Contains(resourceErr.Error(), `"suggested_correction"`) {
		t.Fatalf("ReadResource(missing game) error = %v, want reason/correction JSON", resourceErr)
	}

	from, to := uint64(2), uint64(2)
	actions := callTool[[]game.GameAction](t, clientSession, "list_game_actions", map[string]any{
		"game_id": started.ID,
		"from":    from,
		"to":      to,
	})
	if len(actions) != 1 || actions[0].Command != "move east" {
		t.Fatalf("list_game_actions result = %#v", actions)
	}
	saved := callTool[saveGameResult](t, clientSession, "save_game", map[string]any{"game_id": started.ID})
	if saved.GameID != started.ID || saved.FormatVersion != game.SaveFormatVersion || saved.SaveBase64 == "" {
		t.Fatalf("save_game result = %#v", saved)
	}
	loaded := callTool[game.GameSummary](t, clientSession, "load_game", map[string]any{"save_base64": saved.SaveBase64})
	if loaded.ID == started.ID || loaded.StoryID != started.StoryID || loaded.StateRevision != 2 {
		t.Fatalf("load_game result = %#v, want a new game at revision 2", loaded)
	}
	loadedContext := callTool[game.GameContext](t, clientSession, "get_game_context", map[string]any{"game_id": loaded.ID})
	if loadedContext.Location.ID != "garden" || loadedContext.StateRevision != 2 {
		t.Fatalf("loaded game context = %#v", loadedContext)
	}
	rejected := callTool[game.ActionResult](t, clientSession, "move", map[string]any{"game_id": loaded.ID, "direction": "north"})
	if rejected.Status != game.ActionRejected || rejected.Reason == "" || rejected.SuggestedCorrection == "" {
		t.Fatalf("rejected move = %#v, want reason and separate correction", rejected)
	}
	action := callTool[game.GameAction](t, clientSession, "get_game_action", map[string]any{"game_id": loaded.ID, "action_number": rejected.ActionNumber})
	if action.SuggestedCorrection != rejected.SuggestedCorrection {
		t.Fatalf("history correction = %q, want %q", action.SuggestedCorrection, rejected.SuggestedCorrection)
	}
}

func TestMCPSceneResourceIncludesStorySpatialRelationsAndPerspectives(t *testing.T) {
	engine := game.NewEngine("1.4.0")
	story := testStory()
	location := story.Locations["hall"]
	location.Entities = append(location.Entities,
		game.Entity{ID: "lamp", Name: "Desk lamp", Visible: true},
		game.Entity{ID: "clock", Name: "Wall clock", Visible: true},
	)
	location.SpatialRelations = []game.SpatialRelation{{SubjectID: "lamp", Relation: "behind", ObjectID: "clock"}}
	location.AvailablePerspectives = []game.ScenePerspective{{ID: "doorway", Label: "From the doorway"}}
	story.Locations["hall"] = location
	server := New(engine, "0.3.0", map[string]game.Storyline{"demo": story})
	clientSession := connectTestClient(t, server)
	started := callTool[game.GameSummary](t, clientSession, "start_game", map[string]any{"story_id": "demo"})

	scene, err := clientSession.ReadResource(context.Background(), &mcp.ReadResourceParams{URI: "woc://game/" + started.ID + "/scene"})
	if err != nil {
		t.Fatalf("ReadResource(scene) error = %v", err)
	}
	if len(scene.Contents) != 1 {
		t.Fatalf("scene resource returned %d contents, want 1", len(scene.Contents))
	}
	var sceneData struct {
		Location game.LocationContext `json:"location"`
	}
	if err := json.Unmarshal([]byte(scene.Contents[0].Text), &sceneData); err != nil {
		t.Fatalf("decode scene resource: %v", err)
	}
	if len(sceneData.Location.SpatialRelations) != 1 || sceneData.Location.SpatialRelations[0].Relation != "behind" {
		t.Fatalf("scene spatial relations = %#v, want authored relation", sceneData.Location.SpatialRelations)
	}
	if len(sceneData.Location.AvailablePerspectives) != 1 || sceneData.Location.AvailablePerspectives[0].ID != "doorway" {
		t.Fatalf("scene perspectives = %#v, want authored doorway perspective", sceneData.Location.AvailablePerspectives)
	}
}

func TestMCPTakeItemAddsInventoryAndStopsOfferingPickup(t *testing.T) {
	story := testStory()
	location := story.Locations["hall"]
	location.Entities = []game.Entity{{ID: "coin", Name: "Silver coin", Visible: true, PickupItem: "silver-coin"}}
	story.Locations["hall"] = location
	engine := game.NewEngine("1.4.0")
	server := New(engine, "0.3.0", map[string]game.Storyline{"demo": story})
	clientSession := connectTestClient(t, server)
	started := callTool[game.GameSummary](t, clientSession, "start_game", map[string]any{"story_id": "demo"})

	context := callTool[game.GameContext](t, clientSession, "get_game_context", map[string]any{"game_id": started.ID})
	if len(context.Location.Entities) != 1 || !context.Location.Entities[0].CanPickUp {
		t.Fatalf("initial entities = %#v, want the coin available to pick up", context.Location.Entities)
	}
	pickedUp := callTool[game.ActionResult](t, clientSession, "take_item", map[string]any{
		"game_id": started.ID, "target_id": "coin",
	})
	if pickedUp.Status != game.ActionApplied {
		t.Fatalf("take_item result = %#v, want applied", pickedUp)
	}
	context = callTool[game.GameContext](t, clientSession, "get_game_context", map[string]any{"game_id": started.ID})
	if context.Location.Entities[0].CanPickUp || len(context.Inventory) != 1 || context.Inventory[0] != "silver-coin" {
		t.Fatalf("context after pickup = %#v, want coin unavailable and in inventory", context)
	}
}

func TestMCPUseItemReturnsAndRecordsPublicCheck(t *testing.T) {
	engine := game.NewEngine("0.2.0")
	story := testStory()
	story.Inventory = []string{"ratchet_key"}
	location := story.Locations["hall"]
	location.Entities = []game.Entity{{
		ID: "pressure_wheel", Name: "Pressure-balancing wheel", Visible: true,
		ItemUses: []game.ItemUse{{
			Item: "ratchet_key", Outcome: "The pressure wheel settles.",
			FailureOutcome: "The ratchet slips; try again.", QuestFlag: "pressure_balanced",
			Check: &game.CheckSpec{
				RuleID: "pressure-wheel-check", DiceSides: []uint32{20}, Selection: game.RollSelectionSum,
				Target: 1, Operator: game.CheckGreaterThanOrEqual, Disclosure: game.RollDisclosurePublic,
			},
		}},
	}}
	story.Locations["hall"] = location
	server := New(engine, "0.3.0", map[string]game.Storyline{"demo": story})
	clientSession := connectTestClient(t, server)
	started := callTool[game.GameSummary](t, clientSession, "start_game", map[string]any{"story_id": "demo"})

	result := callTool[game.ActionResult](t, clientSession, "use_item", map[string]any{
		"game_id": started.ID, "item": "ratchet_key", "target_id": "pressure_wheel",
	})
	if result.Status != game.ActionApplied || len(result.Checks) != 1 || !result.Checks[0].Passed {
		t.Fatalf("use_item result = %#v, want successful public check", result)
	}
	history := callTool[[]game.GameAction](t, clientSession, "list_game_actions", map[string]any{"game_id": started.ID, "all": true})
	if len(history) != 1 || len(history[0].Checks) != 1 || history[0].Checks[0].RuleID != "pressure-wheel-check" {
		t.Fatalf("action history = %#v, want recorded public check", history)
	}
}

func TestMCPDisplayedMediaIsSavedAndReplayable(t *testing.T) {
	engine := game.NewEngine("0.3.0")
	ui := gameui.NewController()
	server := NewWithUI(engine, "0.3.0", map[string]game.Storyline{"demo": testStory()}, ui)
	clientSession := connectTestClient(t, server)
	started := callTool[game.GameSummary](t, clientSession, "start_game", map[string]any{"story_id": "demo"})
	context := callTool[game.GameContext](t, clientSession, "get_game_context", map[string]any{"game_id": started.ID})
	imageData := testPNG(t)
	displayed := callTool[displayGameImageInfo](t, clientSession, "display_game_image", map[string]any{
		"game_id": started.ID, "state_revision": context.StateRevision,
		"mime_type": "image/png", "image_base64": base64.StdEncoding.EncodeToString(imageData),
	})
	if !displayed.Displayed || displayed.ArtifactSequence != 1 {
		t.Fatalf("display_game_image result = %#v, want recorded artifact 1", displayed)
	}
	audioData := []byte("captured-audio")
	if _, err := engine.AddPresentationArtifact(started.ID, context.StateRevision, "audio/ogg", audioData, true, 0.7); err != nil {
		t.Fatalf("AddPresentationArtifact(audio) error = %v", err)
	}
	stopped := callTool[gameAudioInfo](t, clientSession, "stop_game_audio", map[string]any{"game_id": started.ID})
	if stopped.Playing || stopped.ArtifactSequence != 3 {
		t.Fatalf("stop_game_audio result = %#v, want recorded stop event 3", stopped)
	}
	media := callTool[[]game.PresentationArtifactSummary](t, clientSession, "list_game_media", map[string]any{"game_id": started.ID})
	if len(media) != 3 || media[0].Sequence != 1 || media[0].MIMEType != "image/png" || media[1].Sequence != 2 || media[1].MIMEType != "audio/ogg" || media[2].Sequence != 3 || media[2].Kind != "stop_audio" {
		t.Fatalf("list_game_media = %#v, want image, audio, and stop event in sequence", media)
	}
	saved := callTool[saveGameResult](t, clientSession, "save_game", map[string]any{"game_id": started.ID})
	loaded := callTool[game.GameSummary](t, clientSession, "load_game", map[string]any{"save_base64": saved.SaveBase64})
	for _, expected := range []struct {
		sequence uint64
		mimeType string
		data     []byte
	}{{1, "image/png", imageData}, {2, "audio/ogg", audioData}} {
		replayed := callTool[savedPresentationArtifact](t, clientSession, "get_game_media", map[string]any{"game_id": loaded.ID, "sequence": expected.sequence})
		replayedData, err := base64.StdEncoding.DecodeString(replayed.DataBase64)
		if err != nil || replayed.MIMEType != expected.mimeType || !bytes.Equal(replayedData, expected.data) {
			t.Fatalf("get_game_media sequence %d after load = %#v, decode error = %v, want original bytes", expected.sequence, replayed, err)
		}
	}
	replayedMedia := callTool[[]game.PresentationArtifactSummary](t, clientSession, "list_game_media", map[string]any{"game_id": loaded.ID})
	if len(replayedMedia) != 3 || replayedMedia[2].Kind != "stop_audio" {
		t.Fatalf("list_game_media after load = %#v, want media and stop event preserved", replayedMedia)
	}
}

func TestMCPCommittedActionPersistenceFailureHasStructuredRecoveryHint(t *testing.T) {
	persistenceDir := filepath.Join(t.TempDir(), "saves")
	engine := game.NewEngine("1.4.0")
	if err := engine.EnablePersistence(persistenceDir); err != nil {
		t.Fatalf("EnablePersistence() error = %v", err)
	}
	server := New(engine, "0.3.0", map[string]game.Storyline{"demo": testStory()})
	clientSession := connectTestClient(t, server)
	started := callTool[game.GameSummary](t, clientSession, "start_game", map[string]any{"story_id": "demo"})

	if err := os.RemoveAll(persistenceDir); err != nil {
		t.Fatalf("RemoveAll(persistenceDir) error = %v", err)
	}
	if err := os.WriteFile(persistenceDir, []byte("block directory creation"), 0o600); err != nil {
		t.Fatalf("WriteFile(persistenceDir) error = %v", err)
	}

	result, err := clientSession.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "move",
		Arguments: map[string]any{"game_id": started.ID, "direction": "east"},
	})
	if err != nil {
		t.Fatalf("CallTool(move) transport error = %v", err)
	}
	if !result.IsError || len(result.Content) != 1 {
		t.Fatalf("CallTool(move) result = %#v, want one error content item", result)
	}
	errorText, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("CallTool(move) content type = %T, want *mcp.TextContent", result.Content[0])
	}
	var toolError struct {
		Reason              string `json:"reason"`
		SuggestedCorrection string `json:"suggested_correction"`
	}
	if err := json.Unmarshal([]byte(errorText.Text), &toolError); err != nil {
		t.Fatalf("decode CallTool(move) error = %v; text=%q", err, errorText.Text)
	}
	if !strings.Contains(toolError.Reason, "Action 1 committed") || !strings.Contains(toolError.SuggestedCorrection, "action history") {
		t.Fatalf("persistence error payload = %#v, want committed action and history-recovery hint", toolError)
	}

	contextResult := callTool[game.GameContext](t, clientSession, "get_game_context", map[string]any{"game_id": started.ID})
	if contextResult.Location.ID != "garden" || contextResult.StateRevision != 2 {
		t.Fatalf("context after persistence error = %#v, want committed move", contextResult)
	}
	actions := callTool[[]game.GameAction](t, clientSession, "list_game_actions", map[string]any{"game_id": started.ID, "all": true})
	if len(actions) != 1 || actions[0].Status != game.ActionApplied || actions[0].ActionNumber != 1 {
		t.Fatalf("history after persistence error = %#v, want committed action 1", actions)
	}
}

func TestMCPStorylineLibraryPreviewInstallStartAndRemove(t *testing.T) {
	engine := game.NewEngine(game.CurrentGameVersion)
	library, err := storylib.New(t.TempDir(), game.CurrentGameVersion)
	if err != nil {
		t.Fatalf("storylib.New() error = %v", err)
	}
	if err := library.SeedDefault(); err != nil {
		t.Fatalf("SeedDefault() error = %v", err)
	}
	ui := gameui.NewController()
	server := NewWithLibrary(engine, "1.0.0", library, ui)
	if ui.Snapshot().StorylineCount != 4 {
		t.Fatalf("initial UI storyline count = %d, want 4", ui.Snapshot().StorylineCount)
	}
	clientSession := connectTestClient(t, server)

	tools, err := clientSession.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools() error = %v", err)
	}
	for _, name := range []string{"list_storylines", "preview_story_import", "install_storyline", "remove_storyline", "play_game_audio", "stop_game_audio"} {
		if !hasTool(tools.Tools, name) {
			t.Errorf("MCP server did not advertise tool %q", name)
		}
	}
	listed := callTool[storylib.ListResult](t, clientSession, "list_storylines", map[string]any{})
	storyIDs := make(map[string]bool, len(listed.Stories))
	for _, story := range listed.Stories {
		storyIDs[story.ID] = true
		if story.ContentAdvisory.Status != "unrated" {
			t.Errorf("unassessed built-in story advisory = %#v", story.ContentAdvisory)
		}
	}
	if len(listed.Stories) != 4 || !storyIDs[storylib.DefaultDemoStoryID] || !storyIDs[storylib.DefaultStoryID] || !storyIDs[storylib.DecayOrbitStoryID] || !storyIDs[storylib.DawnbellStoryID] || len(listed.Unavailable) != 0 {
		t.Fatalf("list_storylines result = %#v", listed)
	}

	storyID := "1c2b3a49-5d6e-4f70-8123-abcdef012345"
	source := map[string]any{
		"manifest": map[string]any{
			"format_version": "1.0.0", "story_id": storyID, "story_version": "1.0.0",
			"title": "Imported Test", "language": "en", "minimum_game_version": game.CurrentGameVersion,
			"age_assessments": []map[string]string{{"system": "pegi", "level": "12"}},
		},
		"story": map[string]any{
			"id": storyID, "version": "1.0.0", "title": "Imported Test", "start_location": "room",
			"locations": map[string]any{"room": map[string]any{"id": "room", "name": "Imported Room"}},
		},
	}
	sourceJSON, err := json.Marshal(source)
	if err != nil {
		t.Fatalf("marshal import source: %v", err)
	}
	arguments := map[string]any{"source_json": string(sourceJSON)}
	preview := callTool[storyImportPreview](t, clientSession, "preview_story_import", arguments)
	if !preview.Valid || preview.Story == nil || preview.Story.ID != storyID {
		t.Fatalf("preview_story_import result = %#v", preview)
	}
	if len(library.List().Stories) != 4 {
		t.Fatal("preview changed the installed story library")
	}
	installed := callTool[storyImportPreview](t, clientSession, "install_storyline", arguments)
	if !installed.Valid || installed.Story == nil || installed.Story.ID != storyID {
		t.Fatalf("install_storyline result = %#v", installed)
	}
	listed = callTool[storylib.ListResult](t, clientSession, "list_storylines", map[string]any{})
	var advisory *storylib.ContentAdvisory
	for _, story := range listed.Stories {
		if story.ID == storyID {
			advisory = &story.ContentAdvisory
		}
	}
	if advisory == nil || advisory.Status != "author_assessed" || len(advisory.Assessments) != 1 || advisory.Assessments[0].System != "pegi" {
		t.Fatalf("listed story advisory = %#v", advisory)
	}
	if ui.Snapshot().StorylineCount != 5 {
		t.Fatalf("UI storyline count after install = %d, want 5", ui.Snapshot().StorylineCount)
	}
	duplicate, err := clientSession.CallTool(context.Background(), &mcp.CallToolParams{Name: "install_storyline", Arguments: arguments})
	if err != nil || !duplicate.IsError {
		t.Fatalf("duplicate install_storyline = (%v, %v), want replacement opt-in error", duplicate, err)
	}
	started := callTool[startGameResult](t, clientSession, "start_game", map[string]any{"story_id": storyID})
	if started.ID == "" || started.StoryID != storyID {
		t.Fatalf("start_game result = %#v", started)
	}
	if started.ContentAdvisory.Status != "author_assessed" || len(started.ContentAdvisory.Assessments) != 1 {
		t.Fatalf("start_game advisory = %#v", started.ContentAdvisory)
	}
	source["manifest"].(map[string]any)["story_version"] = "2.0.0"
	source["story"].(map[string]any)["version"] = "2.0.0"
	secondVersion, err := json.Marshal(source)
	if err != nil {
		t.Fatal(err)
	}
	callTool[storyImportPreview](t, clientSession, "install_storyline", map[string]any{"source_json": string(secondVersion)})
	latest := callTool[game.GameSummary](t, clientSession, "start_game", map[string]any{"story_id": storyID})
	if latest.StoryVersion != "2.0.0" {
		t.Fatalf("default start selected version %q, want 2.0.0", latest.StoryVersion)
	}
	older := callTool[game.GameSummary](t, clientSession, "start_game", map[string]any{"story_id": storyID, "story_version": "1.0.0"})
	if older.StoryVersion != "1.0.0" {
		t.Fatalf("explicit start selected version %q, want 1.0.0", older.StoryVersion)
	}
	ambiguous, err := clientSession.CallTool(context.Background(), &mcp.CallToolParams{Name: "remove_storyline", Arguments: map[string]any{"story_id": storyID}})
	if err != nil || !ambiguous.IsError {
		t.Fatalf("ambiguous remove = (%v, %v), want tool error", ambiguous, err)
	}
	callTool[storyRemovalResult](t, clientSession, "remove_storyline", map[string]any{"story_id": storyID, "story_version": "2.0.0"})
	removed := callTool[storyRemovalResult](t, clientSession, "remove_storyline", map[string]any{"story_id": storyID})
	if !removed.Removed || removed.StoryID != storyID {
		t.Fatalf("remove_storyline result = %#v", removed)
	}
	if ui.Snapshot().StorylineCount != 4 {
		t.Fatalf("UI storyline count after remove = %d, want 4", ui.Snapshot().StorylineCount)
	}
	if _, err := engine.GetGameContext(started.ID); err != nil {
		t.Fatalf("running game after package removal error = %v", err)
	}
	failedStart, err := clientSession.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "start_game", Arguments: map[string]any{"story_id": storyID},
	})
	if err != nil || !failedStart.IsError {
		t.Fatalf("start_game after removal = (%v, %v), want tool error", failedStart, err)
	}
}

func TestMCPStartGameSelectsAuthoredPresentationProfile(t *testing.T) {
	engine := game.NewEngine(game.CurrentGameVersion)
	library, err := storylib.New(t.TempDir(), game.CurrentGameVersion)
	if err != nil {
		t.Fatalf("storylib.New() error = %v", err)
	}
	if err := library.SeedDefault(); err != nil {
		t.Fatalf("SeedDefault() error = %v", err)
	}
	server := NewWithLibrary(engine, "1.0.0", library, nil)
	clientSession := connectTestClient(t, server)
	profiles := callTool[storyPresentationProfilesResult](t, clientSession, "get_storyline_presentation_profiles", map[string]any{"story_id": storylib.DefaultStoryID})
	if !profiles.PlayerMaySelectAtStart || profiles.DefaultProfileID != "storybook" || len(profiles.Profiles) != 2 {
		t.Fatalf("get_storyline_presentation_profiles = %#v", profiles)
	}
	started := callTool[game.GameSummary](t, clientSession, "start_game", map[string]any{
		"story_id": storylib.DefaultStoryID, "presentation_profile_id": "cinematic",
	})
	if started.PresentationProfileID != "cinematic" {
		t.Fatalf("start_game profile = %q, want cinematic", started.PresentationProfileID)
	}
	gameContext := callTool[game.GameContext](t, clientSession, "get_game_context", map[string]any{"game_id": started.ID})
	if gameContext.PresentationProfile == nil || gameContext.PresentationProfile.ID != "cinematic" || len(gameContext.AvailablePresentationProfiles) != 2 {
		t.Fatalf("get_game_context presentation profiles = %#v/%#v", gameContext.PresentationProfile, gameContext.AvailablePresentationProfiles)
	}

	invalid, err := clientSession.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "start_game",
		Arguments: map[string]any{"story_id": storylib.DefaultStoryID, "presentation_profile_id": "invented"},
	})
	if err != nil || !invalid.IsError || len(invalid.Content) != 1 {
		t.Fatalf("start_game(invalid profile) = (%#v, %v), want structured tool error", invalid, err)
	}
	errorText, ok := invalid.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("invalid profile error content type = %T", invalid.Content[0])
	}
	var payload struct {
		Reason              string `json:"reason"`
		SuggestedCorrection string `json:"suggested_correction"`
	}
	if err := json.Unmarshal([]byte(errorText.Text), &payload); err != nil || payload.SuggestedCorrection == "" {
		t.Fatalf("invalid profile error payload = %q, error = %v", errorText.Text, err)
	}
}

func TestSceneImageAcceptsMaximumBase64Size(t *testing.T) {
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, maxSceneImageBytes)
	copy(data, encoded.Bytes())
	loaded, _, _, _, err := loadSceneImage(displayGameImageInput{ImageBase64: base64.StdEncoding.EncodeToString(data)})
	if err != nil || len(loaded) != maxSceneImageBytes {
		t.Fatalf("loadSceneImage(maximum-size image) length = %d, error = %v", len(loaded), err)
	}
}

func TestMCPDisplaysClientImageForCurrentRevision(t *testing.T) {
	engine := game.NewEngine("1.4.0")
	ui := gameui.NewController()
	server := NewWithUI(engine, "0.3.0", map[string]game.Storyline{"demo": testStory()}, ui)
	clientSession := connectTestClient(t, server)
	started := callTool[game.GameSummary](t, clientSession, "start_game", map[string]any{"story_id": "demo"})
	gameContext := callTool[game.GameContext](t, clientSession, "get_game_context", map[string]any{"game_id": started.ID})
	imageData := testPNG(t)

	info := callTool[displayGameImageInfo](t, clientSession, "display_game_image", map[string]any{
		"game_id":        started.ID,
		"state_revision": gameContext.StateRevision,
		"mime_type":      "image/png",
		"image_base64":   base64.StdEncoding.EncodeToString(imageData),
	})
	if !info.Displayed || info.GameID != started.ID || info.StateRevision != gameContext.StateRevision || info.Width != 2 || info.Height != 2 {
		t.Fatalf("display_game_image result = %#v", info)
	}
	shownImage, ok := ui.GetSceneImage(started.ID)
	if !ok || shownImage.MIMEType != "image/png" || !bytes.Equal(shownImage.Data, imageData) {
		t.Fatalf("native UI image = %#v, want uploaded PNG", shownImage)
	}

	move := callTool[game.ActionResult](t, clientSession, "move", map[string]any{
		"game_id": started.ID, "direction": "east",
	})
	if move.Status != game.ActionApplied || move.StateRevision != gameContext.StateRevision+1 {
		t.Fatalf("move result = %#v", move)
	}
	stale, err := clientSession.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "display_game_image",
		Arguments: map[string]any{
			"game_id": started.ID, "state_revision": gameContext.StateRevision,
			"mime_type": "image/png", "image_base64": base64.StdEncoding.EncodeToString(imageData),
		},
	})
	if err != nil {
		t.Fatalf("CallTool(stale display_game_image) transport error = %v", err)
	}
	if !stale.IsError {
		t.Fatal("display_game_image accepted an image for an outdated state revision")
	}
}

func TestMCPDisplaysClientImageFromPath(t *testing.T) {
	engine := game.NewEngine("1.4.0")
	ui := gameui.NewController()
	server := NewWithUI(engine, "0.3.0", map[string]game.Storyline{"demo": testStory()}, ui)
	clientSession := connectTestClient(t, server)
	started := callTool[game.GameSummary](t, clientSession, "start_game", map[string]any{"story_id": "demo"})
	gameContext := callTool[game.GameContext](t, clientSession, "get_game_context", map[string]any{"game_id": started.ID})
	imageData := testPNG(t)
	imagePath := filepath.Join(t.TempDir(), "scene.png")
	if err := os.WriteFile(imagePath, imageData, 0o600); err != nil {
		t.Fatal(err)
	}

	info := callTool[displayGameImageInfo](t, clientSession, "display_game_image", map[string]any{
		"game_id": started.ID, "state_revision": gameContext.StateRevision, "image_path": imagePath,
	})
	if !info.Displayed || info.MIMEType != "image/png" || info.Width != 2 || info.Height != 2 {
		t.Fatalf("display_game_image(path) result = %#v", info)
	}
	shownImage, ok := ui.GetSceneImage(started.ID)
	if !ok || !bytes.Equal(shownImage.Data, imageData) {
		t.Fatalf("native UI image = %#v, want file contents", shownImage)
	}

	textPath := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(textPath, []byte("not an image"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string]map[string]any{
		"relative path":  {"image_path": "scene.png"},
		"non-image file": {"image_path": textPath},
		"missing file":   {"image_path": filepath.Join(t.TempDir(), "missing.png")},
		"both sources":   {"image_path": imagePath, "image_base64": base64.StdEncoding.EncodeToString(imageData)},
		"no source":      {},
		"mime mismatch":  {"image_path": imagePath, "mime_type": "image/jpeg"},
	} {
		args["game_id"], args["state_revision"] = started.ID, gameContext.StateRevision
		result, err := clientSession.CallTool(context.Background(), &mcp.CallToolParams{Name: "display_game_image", Arguments: args})
		if err != nil || !result.IsError {
			t.Fatalf("display_game_image(%s) = (%#v, %v), want tool error", name, result, err)
		}
	}
}

func TestHTTPTransportStoryAndImagePermissions(t *testing.T) {
	for _, local := range []bool{true, false} {
		t.Run(fmt.Sprintf("local=%t", local), func(t *testing.T) {
			engine := game.NewEngine(game.CurrentGameVersion)
			library, err := storylib.New(t.TempDir(), game.CurrentGameVersion)
			if err != nil {
				t.Fatal(err)
			}
			ui := gameui.NewController()
			session := connectTestClient(t, NewHTTPWithLibrary(engine, game.CurrentGameVersion, library, ui, local))
			tools, err := session.ListTools(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			if !hasTool(tools.Tools, "list_storylines") {
				t.Fatal("HTTP client cannot list storylines")
			}
			for _, name := range []string{"preview_story_import", "install_storyline", "remove_storyline"} {
				if hasTool(tools.Tools, name) {
					t.Errorf("HTTP client can access stdio-only tool %q", name)
				}
			}
			started, err := engine.StartGame(testStory())
			if err != nil {
				t.Fatal(err)
			}
			image := testPNG(t)
			path := filepath.Join(t.TempDir(), "scene.png")
			if err := os.WriteFile(path, image, 0o600); err != nil {
				t.Fatal(err)
			}
			result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
				Name: "display_game_image",
				Arguments: map[string]any{
					"game_id": started.ID, "state_revision": started.StateRevision, "image_path": path,
				},
			})
			if err != nil || result.IsError == local {
				t.Fatalf("path display = (%#v, %v), local = %t", result, err, local)
			}
			if !local {
				if _, ok := ui.GetSceneImage(started.ID); ok {
					t.Fatal("rejected remote path displayed an image")
				}
			}
			info := callTool[displayGameImageInfo](t, session, "display_game_image", map[string]any{
				"game_id": started.ID, "state_revision": started.StateRevision,
				"image_base64": base64.StdEncoding.EncodeToString(image),
			})
			if !info.Displayed {
				t.Fatal("base64 image was not displayed")
			}
		})
	}
}

func TestMCPDisplaysClientSVGForCurrentRevision(t *testing.T) {
	engine := game.NewEngine("1.4.0")
	ui := gameui.NewController()
	server := NewWithUI(engine, "0.3.0", map[string]game.Storyline{"demo": testStory()}, ui)
	clientSession := connectTestClient(t, server)
	started := callTool[game.GameSummary](t, clientSession, "start_game", map[string]any{"story_id": "demo"})
	gameContext := callTool[game.GameContext](t, clientSession, "get_game_context", map[string]any{"game_id": started.ID})
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="32" height="24" viewBox="0 0 32 24"><rect width="32" height="24" fill="#123456"/></svg>`

	info := callTool[displayGameImageInfo](t, clientSession, "display_game_svg", map[string]any{
		"game_id":        started.ID,
		"state_revision": gameContext.StateRevision,
		"svg":            svg,
	})
	if !info.Displayed || info.GameID != started.ID || info.StateRevision != gameContext.StateRevision || info.Width != 32 || info.Height != 24 || info.MIMEType != "image/png" {
		t.Fatalf("display_game_svg result = %#v", info)
	}
	shownImage, ok := ui.GetSceneImage(started.ID)
	if !ok || shownImage.MIMEType != "image/png" {
		t.Fatalf("native UI image = %#v, want rendered PNG", shownImage)
	}
	decoded, format, err := image.Decode(bytes.NewReader(shownImage.Data))
	if err != nil || format != "png" || decoded.Bounds().Dx() != 32 || decoded.Bounds().Dy() != 24 {
		t.Fatalf("rendered SVG image = (%v, %q, %v), want 32x24 PNG", decoded, format, err)
	}

	move := callTool[game.ActionResult](t, clientSession, "move", map[string]any{"game_id": started.ID, "direction": "east"})
	if move.Status != game.ActionApplied {
		t.Fatalf("move result = %#v", move)
	}
	stale, err := clientSession.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "display_game_svg",
		Arguments: map[string]any{
			"game_id": started.ID, "state_revision": gameContext.StateRevision, "svg": svg,
		},
	})
	if err != nil {
		t.Fatalf("CallTool(stale display_game_svg) transport error = %v", err)
	}
	if !stale.IsError {
		t.Fatal("display_game_svg accepted SVG for an outdated state revision")
	}
}

func testPNG(t *testing.T) []byte {
	t.Helper()
	imageData := image.NewRGBA(image.Rect(0, 0, 2, 2))
	imageData.Set(0, 0, color.RGBA{R: 240, G: 20, B: 30, A: 255})
	imageData.Set(1, 0, color.RGBA{R: 20, G: 220, B: 40, A: 255})
	imageData.Set(0, 1, color.RGBA{R: 20, G: 40, B: 240, A: 255})
	imageData.Set(1, 1, color.RGBA{R: 240, G: 220, B: 30, A: 255})
	var output bytes.Buffer
	if err := png.Encode(&output, imageData); err != nil {
		t.Fatalf("encode test PNG: %v", err)
	}
	return output.Bytes()
}

func TestMCPControlsTheNativeGameView(t *testing.T) {
	engine := game.NewEngine("1.4.0")
	ui := gameui.NewController()
	server := NewWithUI(engine, "0.3.0", map[string]game.Storyline{"demo": testStory()}, ui)
	clientSession := connectTestClient(t, server)

	started := callTool[game.GameSummary](t, clientSession, "start_game", map[string]any{"story_id": "demo"})
	state := ui.Snapshot()
	if state.View != gameui.ViewGame || state.GameID != started.ID || state.ActionTracker != 0 {
		t.Fatalf("UI after start_game = %#v, want selected game %q at tracker 0", state, started.ID)
	}

	moved := callTool[game.ActionResult](t, clientSession, "move", map[string]any{
		"game_id": started.ID, "direction": "east",
	})
	if moved.Status != game.ActionApplied {
		t.Fatalf("move result = %#v", moved)
	}
	state = callTool[gameui.State](t, clientSession, "get_game_ui_state", map[string]any{})
	if state.View != gameui.ViewGame || state.GameID != started.ID || state.LastOutcome != moved.Outcome || state.LastOperation != "Action 1 completed" || state.ActionTracker != 1 {
		t.Fatalf("UI after move = %#v, want metadata-only operation status and tracker 1", state)
	}

	shown := callTool[gameui.State](t, clientSession, "show_game_library", map[string]any{})
	if shown.View != gameui.ViewLibrary || shown.GameID != "" {
		t.Fatalf("UI after show_game_library = %#v, want library", shown)
	}
	shown = callTool[gameui.State](t, clientSession, "show_game_view", map[string]any{"game_id": started.ID})
	if shown.View != gameui.ViewGame || shown.GameID != started.ID || shown.ActionTracker != 1 {
		t.Fatalf("UI after show_game_view = %#v, want game %q with tracker 1", shown, started.ID)
	}

	rejected := callTool[game.ActionResult](t, clientSession, "move", map[string]any{
		"game_id": started.ID, "direction": "north",
	})
	if rejected.Status != game.ActionRejected {
		t.Fatalf("move result = %#v, want rejected action", rejected)
	}
	state = ui.Snapshot()
	if state.LastOutcome != rejected.Outcome || !strings.Contains(state.LastOperation, "rejected") || !strings.Contains(state.LastOperation, rejected.SuggestedCorrection) {
		t.Fatalf("UI after rejected move = %#v, want engine outcome and recovery guidance", state)
	}
}

func TestInvalidStoryStartIsToolErrorAndDoesNotCreateGame(t *testing.T) {
	engine := game.NewEngine("1.4.0")
	ui := gameui.NewController()
	ui.ShowGame("previous-game")
	server := NewWithUI(engine, "0.3.0", map[string]game.Storyline{"demo": testStory()}, ui)
	clientSession := connectTestClient(t, server)

	result, err := clientSession.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "start_game",
		Arguments: map[string]any{"story_id": "missing"},
	})
	if err != nil {
		t.Fatalf("CallTool(start_game) protocol error = %v, want tool error result", err)
	}
	if !result.IsError {
		t.Fatalf("start_game IsError = false, want true; result = %#v", result)
	}
	uiState := ui.Snapshot()
	if uiState.View != gameui.ViewLibrary || !strings.Contains(uiState.LastOperation, "list_storylines") {
		t.Fatalf("UI after failed start = %#v, want dashboard with recovery guidance", uiState)
	}

	games := callTool[[]game.GameSummary](t, clientSession, "list_games", map[string]any{})
	if len(games) != 0 {
		t.Fatalf("list_games returned %d games after failed start, want 0", len(games))
	}
}

func TestMCPInteractionToolsAndJournalResource(t *testing.T) {
	story := testStory()
	story.Inventory = []string{"key"}
	story.Journal = []string{"The brass lamp is unlit."}
	hall := story.Locations["hall"]
	hall.Entities = []game.Entity{{
		ID:          "lamp",
		Name:        "Brass lamp",
		Visible:     true,
		Description: "A brass lamp with a dark wick.",
		Dialogue:    []game.DialogueLine{{Topic: "help", Response: "The key fits the lamp's base."}},
		ItemUses: []game.ItemUse{{
			Item:        "key",
			Outcome:     "The key turns and the lamp lights.",
			Consume:     true,
			JournalFact: "The lamp is lit.",
			QuestFlag:   "lamp_lit",
		}},
	}}
	story.Locations["hall"] = hall
	engine := game.NewEngine("1.4.0")
	server := New(engine, "0.3.0", map[string]game.Storyline{"demo": story})
	clientSession := connectTestClient(t, server)
	started := callTool[game.GameSummary](t, clientSession, "start_game", map[string]any{"story_id": "demo"})
	hall.Entities[0].Dialogue[0].Response = "Changed after game start."
	hall.Entities[0].ItemUses[0].Outcome = "Changed after game start."
	story.Locations["hall"] = hall

	interacted := callTool[game.ActionResult](t, clientSession, "interact", map[string]any{
		"game_id": started.ID, "target_id": "lamp",
	})
	if interacted.Status != game.ActionApplied || !strings.Contains(interacted.Outcome, "dark wick") {
		t.Fatalf("interact result = %#v", interacted)
	}
	talked := callTool[game.ActionResult](t, clientSession, "talk", map[string]any{
		"game_id": started.ID, "target_id": "lamp", "topic": "help",
	})
	if talked.Status != game.ActionApplied || !strings.Contains(talked.Outcome, "key fits") {
		t.Fatalf("talk result = %#v", talked)
	}
	used := callTool[game.ActionResult](t, clientSession, "use_item", map[string]any{
		"game_id": started.ID, "item": "key", "target_id": "lamp",
	})
	if used.Status != game.ActionApplied || used.StateRevision != 2 || used.ActionNumber != 3 {
		t.Fatalf("use_item result = %#v", used)
	}

	stateContext := callTool[game.GameContext](t, clientSession, "get_game_context", map[string]any{"game_id": started.ID})
	if len(stateContext.Inventory) != 0 || len(stateContext.Journal) != 2 || stateContext.Journal[1] != "The lamp is lit." {
		t.Fatalf("context after use_item = %#v", stateContext)
	}
	journal, err := clientSession.ReadResource(context.Background(), &mcp.ReadResourceParams{URI: "woc://game/" + started.ID + "/journal"})
	if err != nil {
		t.Fatalf("ReadResource(journal) error = %v", err)
	}
	var journalData struct {
		GameID        string   `json:"game_id"`
		StateRevision uint64   `json:"state_revision"`
		Facts         []string `json:"facts"`
	}
	if len(journal.Contents) != 1 {
		t.Fatalf("journal resource returned %d contents, want 1", len(journal.Contents))
	}
	if err := json.Unmarshal([]byte(journal.Contents[0].Text), &journalData); err != nil {
		t.Fatalf("decode journal resource: %v", err)
	}
	if journalData.GameID != started.ID || journalData.StateRevision != 2 || len(journalData.Facts) != 2 {
		t.Fatalf("journal resource = %#v", journalData)
	}
	action := callTool[game.GameAction](t, clientSession, "get_game_action", map[string]any{
		"game_id": started.ID, "action_number": uint64(3),
	})
	if action.Command != "use_item key on lamp" || action.GameVersion != "1.4.0" || action.StateRevision != 2 {
		t.Fatalf("get_game_action result = %#v", action)
	}
}

func connectTestClient(t *testing.T, server *Server) *mcp.ClientSession {
	t.Helper()

	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(context.Background(), serverTransport, nil)
	if err != nil {
		t.Fatalf("server.Connect() error = %v", err)
	}
	t.Cleanup(func() { _ = serverSession.Close() })

	client := mcp.NewClient(&mcp.Implementation{Name: "test-player-client", Version: "1.0.0"}, nil)
	clientSession, err := client.Connect(context.Background(), clientTransport, nil)
	if err != nil {
		t.Fatalf("client.Connect() error = %v", err)
	}
	t.Cleanup(func() { _ = clientSession.Close() })
	return clientSession
}

func callTool[Out any](t *testing.T, session *mcp.ClientSession, name string, arguments map[string]any) Out {
	t.Helper()

	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		t.Fatalf("CallTool(%s) error = %v", name, err)
	}
	if result.IsError {
		t.Fatalf("CallTool(%s) returned tool error: %v", name, result.GetError())
	}
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatalf("Marshal(%s result) error = %v", name, err)
	}
	var output Out
	if err := json.Unmarshal(encoded, &output); err != nil {
		t.Fatalf("Unmarshal(%s result) error = %v", name, err)
	}
	return output
}

func hasTool(tools []*mcp.Tool, name string) bool {
	for _, tool := range tools {
		if tool.Name == name {
			return true
		}
	}
	return false
}

func testStory() game.Storyline {
	return game.Storyline{
		ID:            "demo",
		Version:       "1.0.0",
		Title:         "Demo Story",
		StartLocation: "hall",
		Locations: map[string]game.Location{
			"hall":   {ID: "hall", Name: "Hall", Exits: map[string]string{"east": "garden"}},
			"garden": {ID: "garden", Name: "Garden", Exits: map[string]string{"west": "hall"}},
		},
	}
}
