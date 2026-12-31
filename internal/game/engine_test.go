package game

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testStory() Storyline {
	return Storyline{
		ID:            "test-story",
		Version:       "1.0.0",
		Title:         "Test Story",
		StartLocation: "hall",
		Locations: map[string]Location{
			"hall": {
				ID:          "hall",
				Name:        "Old Hall",
				Description: "A quiet stone hall.",
				Exits:       map[string]string{"east": "garden"},
				Entities: []Entity{
					{ID: "lamp", Name: "Brass lamp", Visible: true},
					{ID: "key", Name: "Hidden key", Visible: false},
				},
			},
			"garden": {
				ID:          "garden",
				Name:        "Garden",
				Description: "A small walled garden.",
				Exits:       map[string]string{"west": "hall"},
			},
		},
	}
}

func TestDiscoveredMapHidesUnvisitedDestinationsAndSurvivesSave(t *testing.T) {
	story := testStory()
	story.Locations["garden"] = Location{ID: "garden", Name: "Garden", Exits: map[string]string{"west": "hall", "east": "vault"}}
	story.Locations["vault"] = Location{ID: "vault", Name: "Secret Vault"}
	engine := NewEngine("1.0.0")
	started, err := engine.StartGame(story)
	if err != nil {
		t.Fatal(err)
	}
	initial, err := engine.GetGameContext(started.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(initial.DiscoveredMap) != 1 || len(initial.Location.Exits) != 1 ||
		initial.Location.Exits[0].Location != "" || initial.Location.Exits[0].Name != "" {
		t.Fatalf("initial context exposes undiscovered places: %#v", initial)
	}
	if _, err := engine.Move(started.ID, "east", VerbosityNormal); err != nil {
		t.Fatal(err)
	}
	data, err := engine.ExportSave(started.ID)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := engine.ImportSave(data)
	if err != nil {
		t.Fatal(err)
	}
	context, err := engine.GetGameContext(restored.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(context.DiscoveredMap) != 2 || len(context.Location.Exits) != 2 ||
		context.Location.Exits[0].Name != "" || context.Location.Exits[0].Location != "" ||
		context.Location.Exits[1].Name != "Old Hall" || context.Location.Exits[1].Location != "hall" {
		t.Fatalf("restored discovered map = %#v; exits = %#v", context.DiscoveredMap, context.Location.Exits)
	}
	for _, location := range context.DiscoveredMap {
		if location.ID == "vault" || location.Name == "Secret Vault" {
			t.Fatalf("undiscovered location is visible: %#v", location)
		}
	}
	initialScene, err := engine.InitialScene(restored.ID)
	if err != nil || initialScene.Exits[0].Name != "" {
		t.Fatalf("initial replay leaks a future destination: %#v, %v", initialScene, err)
	}
}

func TestPuzzleAnswersHintsAndEffectsSurviveSave(t *testing.T) {
	story := testStory()
	story.QuestFlags = map[string]bool{"opened": false}
	story.Events = map[string]StoryEvent{"solved": {GrantItems: []string{"key"}}}
	hall := story.Locations["hall"]
	hall.Puzzles = []Puzzle{{
		ID: "riddle", Prompt: "What shines?", AcceptedAnswers: []string{"sun", "star"},
		SuccessOutcome: "The lock opens.", FailureOutcome: "Try again.", QuestFlag: "opened",
		JournalFact: "The lock is open.", EventID: "solved", Hint: "Look up.",
		HintTrigger: "after_attempts", HintAfter: 1, CloseAfter: 2,
		CloseExit: &PuzzleExit{Location: "hall", Direction: "east"},
	}}
	story.Locations["hall"] = hall
	engine := NewEngine("1.0.0")
	started, err := engine.StartGame(story)
	if err != nil {
		t.Fatal(err)
	}
	context, err := engine.GetGameContext(started.ID)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(context)
	if err != nil || strings.Contains(string(raw), "sun") || strings.Contains(string(raw), "Look up.") {
		t.Fatalf("puzzle context exposes secret: %s (%v)", raw, err)
	}
	failed, err := engine.AnswerPuzzle(started.ID, "riddle", "moon", VerbosityNormal)
	if err != nil || !strings.Contains(failed.Outcome, "Incorrect.") || !strings.Contains(failed.Outcome, "Look up.") {
		t.Fatalf("failed answer = %#v, %v", failed, err)
	}
	data, err := engine.ExportSave(started.ID)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := engine.ImportSave(data)
	if err != nil {
		t.Fatal(err)
	}
	solved, err := engine.AnswerPuzzle(restored.ID, "riddle", "  StAr  ", VerbosityNormal)
	if err != nil || !strings.Contains(solved.Outcome, "Correct.") {
		t.Fatalf("correct answer = %#v, %v", solved, err)
	}
	context, err = engine.GetGameContext(restored.ID)
	if err != nil || !contains(context.Inventory, "key") || !contains(context.Journal, "The lock is open.") ||
		len(context.Location.Puzzles) != 1 || !context.Location.Puzzles[0].Solved || context.Location.Puzzles[0].Attempts != 2 {
		t.Fatalf("puzzle result = %#v, %v", context, err)
	}
	moved, err := engine.Move(restored.ID, "east", VerbosityNormal)
	if err != nil || moved.Status != ActionApplied {
		t.Fatalf("correct answer must not count as a closing failure: %#v, %v", moved, err)
	}
}

func TestPuzzleFailurePermanentlyClosesExitAfterReload(t *testing.T) {
	story := testStory()
	hall := story.Locations["hall"]
	hall.Puzzles = []Puzzle{{
		ID: "lock", Prompt: "Choose.", Choices: []string{"yes", "no"}, AcceptedAnswers: []string{"yes"},
		SuccessOutcome: "Open.", FailureOutcome: "Wrong.", AttemptLimit: 2,
		CloseAfter: 1, CloseExit: &PuzzleExit{Location: "hall", Direction: "east"},
		Hint: "Pick yes.", HintTrigger: "request",
	}}
	story.Locations["hall"] = hall
	engine := NewEngine("1.0.0")
	started, err := engine.StartGame(story)
	if err != nil {
		t.Fatal(err)
	}
	if result, err := engine.AnswerPuzzle(started.ID, "lock", "invalid", VerbosityNormal); err != nil || result.Status != ActionRejected {
		t.Fatalf("invalid choice = %#v, %v", result, err)
	}
	if result, err := engine.RequestPuzzleHint(started.ID, "lock", VerbosityNormal); err != nil || result.Outcome != "Pick yes." {
		t.Fatalf("requested hint = %#v, %v", result, err)
	}
	if _, err := engine.AnswerPuzzle(started.ID, "lock", "no", VerbosityNormal); err != nil {
		t.Fatal(err)
	}
	data, err := engine.ExportSave(started.ID)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := engine.ImportSave(data)
	if err != nil {
		t.Fatal(err)
	}
	if result, err := engine.Move(restored.ID, "east", VerbosityNormal); err != nil || result.ReasonCode != "exit_closed" {
		t.Fatalf("closed exit = %#v, %v", result, err)
	}
}

func startTestGame(t *testing.T, engine *Engine) string {
	t.Helper()

	created, err := engine.StartGame(testStory())
	if err != nil {
		t.Fatalf("StartGame() error = %v", err)
	}
	if created.ID == "" {
		t.Fatal("StartGame() returned an empty game ID")
	}
	if created.GameVersion != "1.4.0" {
		t.Fatalf("GameVersion = %q, want 1.4.0", created.GameVersion)
	}
	return created.ID
}

func TestReleaseCandidateSaveRoundTripAndVersionOrdering(t *testing.T) {
	engine := NewEngine(CurrentGameVersion)
	started, err := engine.StartGame(testStory())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Look(started.ID, VerbosityNormal); err != nil {
		t.Fatal(err)
	}
	data, err := engine.ExportSave(started.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.ImportSave(data); err != nil {
		t.Fatalf("ImportSave(release candidate) error = %v", err)
	}
	for _, test := range []struct {
		saved, current string
		want           bool
	}{
		{"1.0.0-rc.1", "1.0.0-rc.1", true},
		{"1.0.0-rc.1", "1.0.0-rc.2", true},
		{"1.0.0-rc.2", "1.0.0-rc.1", false},
		{"1.0.0", "1.0.0-rc.1", false},
		{"1.0.0-rc.1", "1.0.0", true},
		{"1.0.0-", "1.0.0", false},
	} {
		if got := gameVersionSupportedBy(test.saved, test.current); got != test.want {
			t.Errorf("gameVersionSupportedBy(%q, %q) = %v, want %v", test.saved, test.current, got, test.want)
		}
	}
}

func TestSessionTimestampsPersistAndLegacySavesUseFileTime(t *testing.T) {
	saveDir := t.TempDir()
	engine := NewEngine("1.4.0")
	if err := engine.EnablePersistence(saveDir); err != nil {
		t.Fatalf("EnablePersistence() error = %v", err)
	}
	gameID := startTestGame(t, engine)
	started := engine.ListGames()[0]
	if started.CreatedAt == "" || started.UpdatedAt != started.CreatedAt {
		t.Fatalf("new game timestamps = %q/%q, want equal non-empty values", started.CreatedAt, started.UpdatedAt)
	}

	restarted := NewEngine("1.4.0")
	if err := restarted.EnablePersistence(saveDir); err != nil {
		t.Fatalf("EnablePersistence() after restart error = %v", err)
	}
	if got := restarted.ListGames()[0]; got.CreatedAt != started.CreatedAt || got.UpdatedAt != started.UpdatedAt {
		t.Fatalf("restored timestamps = %q/%q, want %q/%q", got.CreatedAt, got.UpdatedAt, started.CreatedAt, started.UpdatedAt)
	}

	// Simulate a save written before timestamps existed.
	instance, err := restarted.game(gameID)
	if err != nil {
		t.Fatal(err)
	}
	instance.createdAt, instance.updatedAt = time.Time{}, time.Time{}
	if err := restarted.writeGameSave(gameID); err != nil {
		t.Fatal(err)
	}
	old := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(saveDir, gameID+".json"), old, old); err != nil {
		t.Fatal(err)
	}
	legacy := NewEngine("1.4.0")
	if err := legacy.EnablePersistence(saveDir); err != nil {
		t.Fatalf("EnablePersistence() legacy error = %v", err)
	}
	if got := legacy.ListGames()[0]; got.UpdatedAt != "2020-01-02T03:04:05Z" || got.CreatedAt != got.UpdatedAt {
		t.Fatalf("legacy timestamps = %q/%q, want file modification time", got.CreatedAt, got.UpdatedAt)
	}
}

func TestPersistenceRestoresAutosavedGame(t *testing.T) {
	saveDir := t.TempDir()
	engine := NewEngine("1.4.0")
	if err := engine.EnablePersistence(saveDir); err != nil {
		t.Fatalf("EnablePersistence() error = %v", err)
	}
	gameID := startTestGame(t, engine)
	if _, err := engine.Move(gameID, "east", VerbosityNormal); err != nil {
		t.Fatalf("Move() error = %v", err)
	}

	restarted := NewEngine("1.4.0")
	if err := restarted.EnablePersistence(saveDir); err != nil {
		t.Fatalf("EnablePersistence() after restart error = %v", err)
	}
	games := restarted.ListGames()
	if len(games) != 1 || games[0].ID != gameID || games[0].StateRevision != 2 {
		t.Fatalf("restored games = %#v, want original game ID at revision 2", games)
	}
	context, err := restarted.GetGameContext(gameID)
	if err != nil {
		t.Fatalf("GetGameContext() after restart error = %v", err)
	}
	if context.Location.ID != "garden" {
		t.Fatalf("restored location = %q, want garden", context.Location.ID)
	}
	history, err := restarted.ListGameActions(gameID, HistoryQuery{All: true})
	if err != nil {
		t.Fatalf("ListGameActions() after restart error = %v", err)
	}
	if len(history) != 1 || history[0].Command != "move east" {
		t.Fatalf("restored history = %#v, want move east", history)
	}
}

func TestStartGameCopiesStoryAndContextOmitsHistory(t *testing.T) {
	engine := NewEngine("1.4.0")
	story := testStory()
	created, err := engine.StartGame(story)
	if err != nil {
		t.Fatalf("StartGame() error = %v", err)
	}
	if created.ID == "" {
		t.Fatal("StartGame() returned an empty game ID")
	}
	story.Inventory = []string{"changed key"}
	story.Journal = []string{"changed fact"}

	story.Locations["hall"] = Location{ID: "hall", Name: "Mutated Source"}

	context, err := engine.GetGameContext(created.ID)
	if err != nil {
		t.Fatalf("GetGameContext() error = %v", err)
	}
	if context.GameID != created.ID {
		t.Fatalf("GameID = %q, want %q", context.GameID, created.ID)
	}
	if context.GameVersion != "1.4.0" {
		t.Fatalf("GameVersion = %q, want 1.4.0", context.GameVersion)
	}
	if context.Location.Name != "Old Hall" {
		t.Fatalf("Location.Name = %q, want copied story value Old Hall", context.Location.Name)
	}
	if got := len(context.Location.Entities); got != 1 || context.Location.Entities[0].ID != "lamp" {
		t.Fatalf("visible entities = %#v, want only the lamp", context.Location.Entities)
	}
}

func TestMoveUpdatesContextAndActionHistory(t *testing.T) {
	engine := NewEngine("1.4.0")
	gameID := startTestGame(t, engine)

	look, err := engine.Look(gameID, VerbosityLow)
	if err != nil {
		t.Fatalf("Look() error = %v", err)
	}
	if look.ActionNumber != 1 || look.StateRevision != 1 {
		t.Fatalf("Look() number/revision = %d/%d, want 1/1", look.ActionNumber, look.StateRevision)
	}

	move, err := engine.Move(gameID, "east", VerbosityNormal)
	if err != nil {
		t.Fatalf("Move() error = %v", err)
	}
	if move.Status != ActionApplied || move.ActionNumber != 2 || move.StateRevision != 2 {
		t.Fatalf("Move() = %#v, want applied action 2 at revision 2", move)
	}

	context, err := engine.GetGameContext(gameID)
	if err != nil {
		t.Fatalf("GetGameContext() error = %v", err)
	}
	if context.Location.ID != "garden" {
		t.Fatalf("Location.ID = %q, want garden", context.Location.ID)
	}
	if context.StateRevision != 2 {
		t.Fatalf("StateRevision = %d, want 2", context.StateRevision)
	}
}

func TestRejectedMoveDoesNotChangeStateButIsRecorded(t *testing.T) {
	engine := NewEngine("1.4.0")
	gameID := startTestGame(t, engine)

	result, err := engine.Move(gameID, "north", VerbosityLow)
	if err != nil {
		t.Fatalf("Move() error = %v", err)
	}
	if result.Status != ActionRejected || result.ActionNumber != 1 || result.StateRevision != 1 {
		t.Fatalf("Move() = %#v, want rejected action 1 at unchanged revision 1", result)
	}
	if result.ReasonCode == "" || result.Reason == "" {
		t.Fatalf("rejected result lacks reason code/message: %#v", result)
	}
	if result.SuggestedCorrection == "" {
		t.Fatalf("rejected result lacks a suggested correction: %#v", result)
	}

	context, err := engine.GetGameContext(gameID)
	if err != nil {
		t.Fatalf("GetGameContext() error = %v", err)
	}
	if context.Location.ID != "hall" || context.StateRevision != 1 {
		t.Fatalf("rejected move changed state: location=%q revision=%d", context.Location.ID, context.StateRevision)
	}

	action, err := engine.GetGameAction(gameID, 1)
	if err != nil {
		t.Fatalf("GetGameAction() error = %v", err)
	}
	if action.Status != ActionRejected {
		t.Fatalf("history action status = %q, want rejected", action.Status)
	}
	if action.SuggestedCorrection != result.SuggestedCorrection {
		t.Fatalf("history correction = %q, want %q", action.SuggestedCorrection, result.SuggestedCorrection)
	}
	save, err := engine.ExportSave(gameID)
	if err != nil {
		t.Fatalf("ExportSave() error = %v", err)
	}
	loaded, err := engine.ImportSave(save)
	if err != nil {
		t.Fatalf("ImportSave() error = %v", err)
	}
	loadedAction, err := engine.GetGameAction(loaded.ID, 1)
	if err != nil || loadedAction.SuggestedCorrection != result.SuggestedCorrection {
		t.Fatalf("loaded correction = %q, error = %v, want %q", loadedAction.SuggestedCorrection, err, result.SuggestedCorrection)
	}
}

func TestToolErrorCarriesReasonAndSeparateCorrection(t *testing.T) {
	err := AsToolError(ErrInvalidGameOptions)
	var payload struct {
		Reason              string `json:"reason"`
		SuggestedCorrection string `json:"suggested_correction"`
	}
	if decodeErr := json.Unmarshal([]byte(err.Error()), &payload); decodeErr != nil {
		t.Fatalf("ToolError is not JSON: %v", decodeErr)
	}
	if payload.Reason == "" || payload.SuggestedCorrection == "" {
		t.Fatalf("ToolError payload = %#v, want separate reason and correction", payload)
	}
	if !errors.Is(err, ErrInvalidGameOptions) {
		t.Fatalf("ToolError does not preserve cause: %v", err)
	}
}

func TestRejectedActionDoesNotConsumeRandomState(t *testing.T) {
	engine := NewEngine("1.4.0")
	gameID := startTestGame(t, engine)
	instance, err := engine.game(gameID)
	if err != nil {
		t.Fatal(err)
	}
	instance.random = newRandomStreamFromSeed(42)
	initialState := instance.random.state

	spec := CheckSpec{
		RuleID: "rejected-check", DiceSides: []uint32{20}, Selection: RollSelectionSum,
		Target: 10, Operator: CheckGreaterThanOrEqual, Disclosure: RollDisclosurePublic,
	}
	result, err := engine.runAction(gameID, "rejected check", VerbosityNormal, true, func(instance *gameInstance) actionOutcome {
		_, audit, err := instance.resolveCheck(spec)
		if err != nil {
			t.Fatalf("resolveCheck() error = %v", err)
		}
		return actionOutcome{status: ActionRejected, outcome: "The action is rejected.", randomEvents: []RandomEvent{audit}}
	})
	if err != nil {
		t.Fatalf("runAction() error = %v", err)
	}
	if result.Status != ActionRejected || len(result.Checks) != 0 {
		t.Fatalf("rejected resolution = %#v", result)
	}
	if instance.random.state != initialState {
		t.Fatalf("rejected action advanced RNG state from %d to %d", initialState, instance.random.state)
	}
	if len(instance.randomEvents) != 0 {
		t.Fatalf("rejected action retained random audit: %#v", instance.randomEvents)
	}
}

func TestCheckResolutionExposesOnlyPublicAudit(t *testing.T) {
	engine := NewEngine("1.4.0")
	gameID := startTestGame(t, engine)
	instance, err := engine.game(gameID)
	if err != nil {
		t.Fatal(err)
	}
	instance.random = newRandomStreamFromSeed(42)
	publicSpec := CheckSpec{
		RuleID: "guard-check", DiceSides: []uint32{20, 20}, Selection: RollSelectionHighest,
		Modifiers: []RuleModifier{{Source: "agility", Value: 2}}, Target: 12,
		Operator: CheckGreaterThanOrEqual, Disclosure: RollDisclosurePublic,
	}
	resolve := func(spec CheckSpec) ActionResult {
		result, err := engine.runAction(gameID, "test check", VerbosityNormal, true, func(instance *gameInstance) actionOutcome {
			_, audit, err := instance.resolveCheck(spec)
			if err != nil {
				t.Fatalf("resolveCheck() error = %v", err)
			}
			return actionOutcome{status: ActionApplied, outcome: "The check is resolved.", randomEvents: []RandomEvent{audit}}
		})
		if err != nil {
			t.Fatalf("runAction() error = %v", err)
		}
		return result
	}

	publicResult := resolve(publicSpec)
	if len(publicResult.Checks) != 1 || publicResult.Checks[0].RuleID != publicSpec.RuleID {
		t.Fatalf("public check result = %#v", publicResult.Checks)
	}
	check := publicResult.Checks[0]
	if len(check.Dice) != 2 || check.Dice[0].Value != 7 || check.Dice[1].Value != 10 || check.Total != 12 || !check.Passed {
		t.Fatalf("resolved check = %#v, want dice 7/10, total 12, passed", check)
	}
	if publicResult.StateRevision != 2 {
		t.Fatalf("random resolution revision = %d, want 2", publicResult.StateRevision)
	}
	hiddenSpec := publicSpec
	hiddenSpec.RuleID = "secret-check"
	hiddenSpec.Disclosure = RollDisclosureHidden
	hiddenResult := resolve(hiddenSpec)
	if len(hiddenResult.Checks) != 0 {
		t.Fatalf("hidden check leaked through action result: %#v", hiddenResult.Checks)
	}
	actions, err := engine.ListGameActions(gameID, HistoryQuery{All: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(actions) != 2 || len(actions[0].Checks) != 1 || len(actions[1].Checks) != 0 {
		t.Fatalf("player-visible action history leaked hidden audit: %#v", actions)
	}
	if len(instance.randomEvents) != 2 || instance.randomEvents[1].Result.RuleID != "secret-check" {
		t.Fatalf("engine did not retain full private random audit: %#v", instance.randomEvents)
	}
}

func TestUseItemCheckFailureIsRetryableAndSuccessAppliesEffects(t *testing.T) {
	story := testStory()
	story.Inventory = []string{"ratchet_key"}
	story.Journal = []string{}
	story.QuestFlags = map[string]bool{"pressure_balanced": false}
	story.Locations["hall"] = Location{
		ID: "hall", Name: "Pressure Gallery",
		Entities: []Entity{{
			ID: "pressure_wheel", Name: "Pressure-balancing wheel", Visible: true,
			ItemUses: []ItemUse{{
				Item: "ratchet_key", Outcome: "The regulator settles and the pressure needles reach the green.",
				FailureOutcome: "The ratchet catches and slips; the pressure remains unbalanced. You can try again.",
				JournalFact:    "Steam pressure is balanced.", QuestFlag: "pressure_balanced",
				Check: &CheckSpec{
					RuleID: "pressure-wheel-check", DiceSides: []uint32{20}, Selection: RollSelectionSum,
					Target: 8, Operator: CheckGreaterThanOrEqual, Disclosure: RollDisclosurePublic,
				},
			}},
		}},
	}

	engine := NewEngine("1.4.0")
	created, err := engine.StartGame(story)
	if err != nil {
		t.Fatalf("StartGame() error = %v", err)
	}
	sourceCheck := story.Locations["hall"].Entities[0].ItemUses[0].Check
	sourceCheck.Target = 1
	sourceCheck.DiceSides[0] = 1
	instance, err := engine.game(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	instance.random = newRandomStreamFromSeed(42)

	failed, err := engine.UseItem(created.ID, "ratchet_key", "pressure_wheel", VerbosityNormal)
	if err != nil {
		t.Fatalf("UseItem(failed check) error = %v", err)
	}
	if failed.Status != ActionApplied || failed.ActionNumber != 1 || len(failed.Checks) != 1 || failed.Checks[0].Passed {
		t.Fatalf("failed check result = %#v, want resolved failed roll", failed)
	}
	if !strings.Contains(failed.Outcome, "try again") {
		t.Fatalf("failed check outcome = %q, want retry guidance", failed.Outcome)
	}
	context, err := engine.GetGameContext(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(context.Inventory) != 1 || len(context.Journal) != 0 || context.StateRevision != 2 {
		t.Fatalf("state after failed check = %#v, want no item/quest effects and RNG revision 2", context)
	}
	if instance.questFlags["pressure_balanced"] {
		t.Fatal("failed check set the pressure-balanced quest flag")
	}

	succeeded, err := engine.UseItem(created.ID, "ratchet_key", "pressure_wheel", VerbosityNormal)
	if err != nil {
		t.Fatalf("UseItem(successful retry) error = %v", err)
	}
	if succeeded.Status != ActionApplied || succeeded.ActionNumber != 2 || len(succeeded.Checks) != 1 || !succeeded.Checks[0].Passed {
		t.Fatalf("successful retry result = %#v, want resolved successful roll", succeeded)
	}
	context, err = engine.GetGameContext(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(context.Inventory) != 1 || len(context.Journal) != 1 || context.StateRevision != 3 || !instance.questFlags["pressure_balanced"] {
		t.Fatalf("state after successful check = %#v, quest flag=%v", context, instance.questFlags["pressure_balanced"])
	}
}

func TestStoryPresentationProfileSelectionTransitionAndSave(t *testing.T) {
	story := testStory()
	story.Inventory = []string{"key"}
	story.PresentationProfiles = []PresentationProfile{
		{ID: "storybook", Label: "Storybook", NarrationIntensity: "gentle", VoiceStyle: "warm", VisualStyle: "illustrated"},
		{ID: "cinematic", Label: "Cinematic", NarrationIntensity: "dramatic", VoiceStyle: "measured", VisualStyle: "cinematic", AuthorGuidance: "Emphasize the changing viewpoint."},
	}
	story.DefaultPresentationProfileID = "storybook"
	story.AllowPresentationProfileSelection = true
	story.PresentationProfileTransitions = []PresentationProfileTransition{{EventID: "viewpoint-shifts", ProfileID: "cinematic"}}
	story.QuestFlags = map[string]bool{"viewpoint_changed": false}
	location := story.Locations["hall"]
	location.Entities[0].ItemUses = []ItemUse{{
		Item: "key", Outcome: "The mechanism turns and the viewpoint shifts.",
		EventID: "viewpoint-shifts", QuestFlag: "viewpoint_changed",
	}}
	story.Locations["hall"] = location

	engine := NewEngine("1.4.0")
	created, err := engine.StartGameWithPresentationProfile(story, "storybook")
	if err != nil {
		t.Fatalf("StartGameWithPresentationProfile() error = %v", err)
	}
	context, err := engine.GetGameContext(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if context.PresentationProfile == nil || context.PresentationProfile.ID != "storybook" || len(context.AvailablePresentationProfiles) != 2 {
		t.Fatalf("starting presentation profile context = %#v", context)
	}

	result, err := engine.UseItem(created.ID, "key", "lamp", VerbosityNormal)
	if err != nil {
		t.Fatalf("UseItem(profile event) error = %v", err)
	}
	if result.PresentationProfileID != "cinematic" || len(result.PresentationProfileChanges) != 1 {
		t.Fatalf("UseItem(profile event) = %#v, want cinematic profile transition", result)
	}
	context, err = engine.GetGameContext(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if context.PresentationProfile == nil || context.PresentationProfile.ID != "cinematic" {
		t.Fatalf("context after profile event = %#v, want cinematic", context.PresentationProfile)
	}

	save, err := engine.ExportSave(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := engine.ImportSave(save)
	if err != nil {
		t.Fatalf("ImportSave() error = %v", err)
	}
	loadedContext, err := engine.GetGameContext(loaded.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loadedContext.PresentationProfile == nil || loadedContext.PresentationProfile.ID != "cinematic" {
		t.Fatalf("loaded profile = %#v, want cinematic", loadedContext.PresentationProfile)
	}
}

func TestSceneSpatialRelationsAndPerspectivesPersistAndProject(t *testing.T) {
	story := testStory()
	location := story.Locations["hall"]
	location.Entities = append(location.Entities, Entity{ID: "clock", Name: "Wall clock", Visible: true})
	location.SpatialRelations = []SpatialRelation{{SubjectID: "lamp", Relation: "behind", ObjectID: "clock"}}
	location.AvailablePerspectives = []ScenePerspective{{ID: "from_doorway", Label: "From the doorway", Description: "Look toward the lamp and clock."}}
	story.Locations["hall"] = location

	engine := NewEngine("1.4.0")
	started, err := engine.StartGame(story)
	if err != nil {
		t.Fatalf("StartGame() error = %v", err)
	}
	story.Locations["hall"].SpatialRelations[0].Relation = "changed after start"
	context, err := engine.GetGameContext(started.ID)
	if err != nil {
		t.Fatalf("GetGameContext() error = %v", err)
	}
	if len(context.Location.SpatialRelations) != 1 || context.Location.SpatialRelations[0].Relation != "behind" {
		t.Fatalf("spatial relations = %#v, want cloned authored relation", context.Location.SpatialRelations)
	}
	if len(context.Location.AvailablePerspectives) != 1 || context.Location.AvailablePerspectives[0].ID != "from_doorway" {
		t.Fatalf("available perspectives = %#v, want authored doorway view", context.Location.AvailablePerspectives)
	}

	save, err := engine.ExportSave(started.ID)
	if err != nil {
		t.Fatalf("ExportSave() error = %v", err)
	}
	loaded, err := engine.ImportSave(save)
	if err != nil {
		t.Fatalf("ImportSave() error = %v", err)
	}
	loadedContext, err := engine.GetGameContext(loaded.ID)
	if err != nil {
		t.Fatalf("GetGameContext(loaded) error = %v", err)
	}
	if len(loadedContext.Location.SpatialRelations) != 1 || len(loadedContext.Location.AvailablePerspectives) != 1 {
		t.Fatalf("loaded scene data = %#v, want authored relations and perspectives", loadedContext.Location)
	}
}

func TestValidateStoryRequiresSpatialRelationsToUseVisibleEntities(t *testing.T) {
	story := testStory()
	location := story.Locations["hall"]
	location.SpatialRelations = []SpatialRelation{{SubjectID: "lamp", Relation: "behind", ObjectID: "key"}}
	location.AvailablePerspectives = []ScenePerspective{
		{ID: "doorway", Label: "Doorway"},
		{ID: "doorway", Label: "Another doorway"},
	}
	story.Locations["hall"] = location
	if err := ValidateStory(story); !errors.Is(err, ErrInvalidStory) {
		t.Fatalf("ValidateStory(invalid scene annotations) error = %v, want ErrInvalidStory", err)
	}
}

func TestImportSaveRejectsUnsupportedStoryFormatWithScenePerspectives(t *testing.T) {
	story := testStory()
	location := story.Locations["hall"]
	location.Entities = append(location.Entities, Entity{ID: "clock", Name: "Wall clock", Visible: true})
	location.SpatialRelations = []SpatialRelation{{SubjectID: "lamp", Relation: "behind", ObjectID: "clock"}}
	location.AvailablePerspectives = []ScenePerspective{{ID: "doorway", Label: "From the doorway"}}
	story.Locations["hall"] = location

	engine := NewEngine("1.4.0")
	started, err := engine.StartGame(story)
	if err != nil {
		t.Fatalf("StartGame() error = %v", err)
	}
	save, err := engine.ExportSave(started.ID)
	if err != nil {
		t.Fatalf("ExportSave() error = %v", err)
	}
	var envelope saveEnvelope
	if err := json.Unmarshal(save, &envelope); err != nil {
		t.Fatalf("unmarshal save: %v", err)
	}
	envelope.StoryFormatVersion = "2.0.0"
	oldFormatWithSceneFields, err := marshalSave(envelope)
	if err != nil {
		t.Fatalf("marshal downgraded save: %v", err)
	}
	if _, err := engine.ImportSave(oldFormatWithSceneFields); !errors.Is(err, ErrSaveIncompatible) {
		t.Fatalf("ImportSave(unsupported story format) error = %v, want ErrSaveIncompatible", err)
	}
}

func TestValidateStoryRequiresCompleteItemUseCheck(t *testing.T) {
	story := testStory()
	location := story.Locations["hall"]
	location.Entities[0].ItemUses = []ItemUse{{
		Item: "key", Outcome: "The lock opens.",
		Check: &CheckSpec{
			RuleID: "lock-check", DiceSides: []uint32{20}, Selection: RollSelectionSum,
			Target: 8, Operator: CheckGreaterThanOrEqual, Disclosure: RollDisclosurePublic,
		},
	}}
	story.Locations["hall"] = location
	if err := ValidateStory(story); !errors.Is(err, ErrInvalidStory) {
		t.Fatalf("ValidateStory(missing failure outcome) error = %v, want ErrInvalidStory", err)
	}

	location = story.Locations["hall"]
	location.Entities[0].ItemUses[0].FailureOutcome = "The lock resists; try again."
	location.Entities[0].ItemUses[0].Check.Operator = "unsupported"
	story.Locations["hall"] = location
	if err := ValidateStory(story); !errors.Is(err, ErrInvalidStory) {
		t.Fatalf("ValidateStory(invalid check) error = %v, want ErrInvalidStory", err)
	}
}

func TestPresentationProfileAuthorGuidanceLimit(t *testing.T) {
	story := testStory()
	story.PresentationProfiles = []PresentationProfile{{
		ID: "profile", Label: "Profile", AuthorGuidance: strings.Repeat("a", MaxAuthorGuidanceBytes),
	}}
	story.DefaultPresentationProfileID = "profile"
	if err := ValidateStory(story); err != nil {
		t.Fatalf("ValidateStory(guidance at byte limit) error = %v", err)
	}

	story.PresentationProfiles[0].AuthorGuidance += "a"
	if err := ValidateStory(story); !errors.Is(err, ErrInvalidStory) {
		t.Fatalf("ValidateStory(guidance over byte limit) error = %v, want ErrInvalidStory", err)
	}

	story.PresentationProfiles[0].AuthorGuidance = string([]byte{0xff})
	if err := ValidateStory(story); !errors.Is(err, ErrInvalidStory) {
		t.Fatalf("ValidateStory(invalid UTF-8 guidance) error = %v, want ErrInvalidStory", err)
	}
}

func TestRandomStreamGoldenVector(t *testing.T) {
	stream := newRandomStreamFromSeed(42)
	got := []uint32{stream.nextUint32(), stream.nextUint32(), stream.nextUint32(), stream.nextUint32()}
	want := []uint32{3270867926, 1795671209, 1924641435, 1143034755}
	if !equalUint32s(got, want) {
		t.Fatalf("PCG golden vector = %v, want %v", got, want)
	}
}

func TestBusyMoveReturnsStructuredRejectionWithoutRecordingAction(t *testing.T) {
	engine := NewEngine("1.4.0")
	gameID := startTestGame(t, engine)
	instance, err := engine.game(gameID)
	if err != nil {
		t.Fatalf("engine.game() error = %v", err)
	}
	instance.actionMu.Lock()

	result, err := engine.Move(gameID, "east", VerbosityLow)
	instance.actionMu.Unlock()
	if err != nil {
		t.Fatalf("Move() error = %v, want structured rejection", err)
	}
	if result.Status != ActionRejected || result.ReasonCode != "game_busy" {
		t.Fatalf("Move() result = %#v, want game_busy rejection", result)
	}
	if !strings.Contains(result.Reason, "not run") {
		t.Fatalf("busy reason = %q, want explanation that action was not run", result.Reason)
	}
	actions, err := engine.ListGameActions(gameID, HistoryQuery{All: true})
	if err != nil {
		t.Fatalf("ListGameActions() error = %v", err)
	}
	if len(actions) != 0 {
		t.Fatalf("busy command was recorded as an action: %#v", actions)
	}
}

func TestListActionsUsesInclusiveRangesAndRequiresAllOptIn(t *testing.T) {
	engine := NewEngine("1.4.0")
	gameID := startTestGame(t, engine)
	if _, err := engine.Look(gameID, VerbosityLow); err != nil {
		t.Fatalf("Look() error = %v", err)
	}
	if _, err := engine.Move(gameID, "north", VerbosityLow); err != nil {
		t.Fatalf("Move() error = %v", err)
	}
	if _, err := engine.Inventory(gameID, VerbosityLow); err != nil {
		t.Fatalf("Inventory() error = %v", err)
	}

	from, to := uint64(2), uint64(3)
	items, err := engine.ListGameActions(gameID, HistoryQuery{From: &from, To: &to})
	if err != nil {
		t.Fatalf("ListGameActions(range) error = %v", err)
	}
	if len(items) != 2 || items[0].ActionNumber != 2 || items[1].ActionNumber != 3 {
		t.Fatalf("range entries = %#v, want actions 2 and 3", items)
	}

	if _, err := engine.ListGameActions(gameID, HistoryQuery{}); !errors.Is(err, ErrHistoryRangeRequired) {
		t.Fatalf("ListGameActions(empty query) error = %v, want ErrHistoryRangeRequired", err)
	}
	all, err := engine.ListGameActions(gameID, HistoryQuery{All: true})
	if err != nil {
		t.Fatalf("ListGameActions(all) error = %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("all entries = %d, want 3", len(all))
	}
	if _, err := engine.ListGameActions(gameID, HistoryQuery{From: &to, To: &from}); !errors.Is(err, ErrInvalidHistoryRange) {
		t.Fatalf("ListGameActions(reversed range) error = %v, want ErrInvalidHistoryRange", err)
	}
}

func TestStartGameRejectsInvalidStoryWithoutAddingGame(t *testing.T) {
	engine := NewEngine("1.4.0")
	story := testStory()
	story.StartLocation = "missing"
	if _, err := engine.StartGame(story); !errors.Is(err, ErrInvalidStory) {
		t.Fatalf("StartGame() error = %v, want ErrInvalidStory", err)
	}
	if got := len(engine.ListGames()); got != 0 {
		t.Fatalf("ListGames() returned %d games after failed start, want 0", got)
	}
}

func TestStartGameCreatesDistinctLocalIDs(t *testing.T) {
	engine := NewEngine("1.4.0")
	first := startTestGame(t, engine)
	second := startTestGame(t, engine)
	if first == second {
		t.Fatalf("two games received the same ID %q", first)
	}
	if got := len(engine.ListGames()); got != 2 {
		t.Fatalf("ListGames() returned %d games, want 2", got)
	}
}

func TestSaveRoundTripCreatesNewGameAndPreservesStateAndHistory(t *testing.T) {
	engine := NewEngine("1.4.0")
	originalID := startTestGame(t, engine)
	if _, err := engine.Look(originalID, VerbosityLow); err != nil {
		t.Fatalf("Look() error = %v", err)
	}
	if _, err := engine.Move(originalID, "east", VerbosityNormal); err != nil {
		t.Fatalf("Move() error = %v", err)
	}
	data, err := engine.ExportSave(originalID)
	if err != nil {
		t.Fatalf("ExportSave() error = %v", err)
	}
	created, err := engine.ImportSave(data)
	if err != nil {
		t.Fatalf("ImportSave() error = %v", err)
	}
	if created.ID == originalID || created.StateRevision != 2 {
		t.Fatalf("imported summary = %#v, want a new ID at revision 2", created)
	}
	context, err := engine.GetGameContext(created.ID)
	if err != nil {
		t.Fatalf("GetGameContext(imported) error = %v", err)
	}
	if context.Location.ID != "garden" || context.StateRevision != 2 {
		t.Fatalf("imported context = %#v, want garden at revision 2", context)
	}
	actions, err := engine.ListGameActions(created.ID, HistoryQuery{All: true})
	if err != nil {
		t.Fatalf("ListGameActions(imported) error = %v", err)
	}
	if len(actions) != 2 || actions[0].GameID != created.ID || actions[1].Command != "move east" {
		t.Fatalf("imported actions = %#v", actions)
	}
}

func TestSaveRoundTripPreservesResolvedRollsWithoutSavingGeneratorState(t *testing.T) {
	engine := NewEngine("1.4.0")
	gameID := startTestGame(t, engine)
	instance, err := engine.game(gameID)
	if err != nil {
		t.Fatal(err)
	}
	instance.random = newRandomStreamFromSeed(2026)
	spec := CheckSpec{
		RuleID: "secret-door", DiceSides: []uint32{6}, Selection: RollSelectionSum,
		Target: 4, Operator: CheckGreaterThanOrEqual, Disclosure: RollDisclosureHidden,
	}
	_, err = engine.runAction(gameID, "test check", VerbosityNormal, true, func(instance *gameInstance) actionOutcome {
		_, audit, err := instance.resolveCheck(spec)
		if err != nil {
			t.Fatalf("resolveCheck() error = %v", err)
		}
		return actionOutcome{status: ActionApplied, outcome: "The check is resolved.", randomEvents: []RandomEvent{audit}}
	})
	if err != nil {
		t.Fatal(err)
	}

	save, err := engine.ExportSave(gameID)
	if err != nil {
		t.Fatal(err)
	}
	var envelope saveEnvelope
	if err := json.Unmarshal(save, &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.FormatVersion != SaveFormatVersion || len(envelope.Payload.RandomEvents) != 1 {
		t.Fatalf("save format/audit = %q/%#v", envelope.FormatVersion, envelope.Payload.RandomEvents)
	}
	if strings.Contains(string(save), "random_seed") || strings.Contains(string(save), "random_state") {
		t.Fatal("save contains generator seed or internal state")
	}
	originalOutcome := envelope.Payload.RandomEvents[0]
	loaded, err := engine.ImportSave(save)
	if err != nil {
		t.Fatalf("ImportSave() error = %v", err)
	}
	loadedInstance, err := engine.game(loaded.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(loadedInstance.randomEvents) != 1 || loadedInstance.randomEvents[0].Result.Dice[0] != originalOutcome.Result.Dice[0] {
		t.Fatalf("restored random outcomes = %#v, want saved result %#v", loadedInstance.randomEvents, originalOutcome)
	}
	if loadedInstance.random.algorithm != RandomAlgorithmVersion {
		t.Fatalf("restored game random algorithm = %q", loadedInstance.random.algorithm)
	}
}

func TestPresentationArtifactsPersistAndCanBeReplayedInSequence(t *testing.T) {
	engine := NewEngine("1.4.0")
	gameID := startTestGame(t, engine)
	firstData := []byte("first-image")
	first, err := engine.AddPresentationArtifact(gameID, 1, "image/png", firstData, false, 0)
	if err != nil {
		t.Fatalf("AddPresentationArtifact(first) error = %v", err)
	}
	if first.Sequence != 1 || first.StateRevision != 1 || first.ActionNumber != 0 {
		t.Fatalf("first artifact metadata = %#v", first)
	}
	if _, err := engine.Move(gameID, "east", VerbosityNormal); err != nil {
		t.Fatalf("Move() error = %v", err)
	}
	secondData := []byte("second-audio")
	second, err := engine.AddPresentationArtifact(gameID, 2, "audio/ogg", secondData, true, 0.7)
	if err != nil {
		t.Fatalf("AddPresentationArtifact(second) error = %v", err)
	}
	if second.Sequence != 2 || second.StateRevision != 2 || second.ActionNumber != 1 {
		t.Fatalf("second artifact metadata = %#v", second)
	}
	stopped, err := engine.RecordPresentationEvent(gameID, 2, "stop_audio")
	if err != nil || stopped.Sequence != 3 || stopped.Kind != "stop_audio" {
		t.Fatalf("RecordPresentationEvent() = %#v, error = %v, want ordered stop event 3", stopped, err)
	}

	save, err := engine.ExportSave(gameID)
	if err != nil {
		t.Fatalf("ExportSave() error = %v", err)
	}
	loaded, err := engine.ImportSave(save)
	if err != nil {
		t.Fatalf("ImportSave() error = %v", err)
	}
	artifacts, err := engine.ListPresentationArtifacts(loaded.ID)
	if err != nil {
		t.Fatalf("ListPresentationArtifacts() error = %v", err)
	}
	if len(artifacts) != 3 || artifacts[0].Sequence != 1 || artifacts[1].Sequence != 2 || artifacts[2].Kind != "stop_audio" {
		t.Fatalf("replay artifact sequence = %#v, want media 1, media 2, stop event 3", artifacts)
	}
	replayed, err := engine.GetPresentationArtifact(loaded.ID, 2)
	if err != nil || string(replayed.Data) != string(secondData) || replayed.MIMEType != "audio/ogg" {
		t.Fatalf("GetPresentationArtifact(2) = %#v, error = %v", replayed, err)
	}
}

func TestImportSaveRejectsInvalidPresentationArtifactSequence(t *testing.T) {
	engine := NewEngine("1.4.0")
	gameID := startTestGame(t, engine)
	if _, err := engine.AddPresentationArtifact(gameID, 1, "image/png", []byte("image"), false, 0); err != nil {
		t.Fatalf("AddPresentationArtifact() error = %v", err)
	}
	save, err := engine.ExportSave(gameID)
	if err != nil {
		t.Fatalf("ExportSave() error = %v", err)
	}
	var envelope saveEnvelope
	if err := json.Unmarshal(save, &envelope); err != nil {
		t.Fatalf("unmarshal save: %v", err)
	}
	envelope.Payload.PresentationArtifacts[0].Sequence = 2
	corrupted, err := marshalSave(envelope)
	if err != nil {
		t.Fatalf("marshal malformed save: %v", err)
	}
	if _, err := engine.ImportSave(corrupted); !errors.Is(err, ErrSaveCorrupt) {
		t.Fatalf("ImportSave(invalid artifact sequence) error = %v, want ErrSaveCorrupt", err)
	}
}

func TestPresentationArtifactLimitsAndSaveFormatGate(t *testing.T) {
	engine := NewEngine("1.4.0")
	gameID := startTestGame(t, engine)
	if _, err := engine.AddPresentationArtifact(gameID, 2, "image/png", []byte("stale"), false, 0); err == nil {
		t.Fatal("AddPresentationArtifact(stale revision) succeeded")
	}
	if _, err := engine.AddPresentationArtifact(gameID, 1, "video/mp4", []byte("video"), false, 0); err == nil {
		t.Fatal("AddPresentationArtifact(unsupported MIME) succeeded")
	}
	for range MaxPresentationArtifactCount {
		if _, err := engine.AddPresentationArtifact(gameID, 1, "image/png", []byte("image"), false, 0); err != nil {
			t.Fatalf("AddPresentationArtifact(within limit) error = %v", err)
		}
	}
	if _, err := engine.AddPresentationArtifact(gameID, 1, "image/png", []byte("extra"), false, 0); !errors.Is(err, ErrPresentationArtifactLimit) {
		t.Fatalf("AddPresentationArtifact(over count) error = %v, want ErrPresentationArtifactLimit", err)
	}

	mediaEngine := NewEngine("1.4.0")
	mediaGameID := startTestGame(t, mediaEngine)
	if _, err := mediaEngine.AddPresentationArtifact(mediaGameID, 1, "image/png", []byte("image"), false, 0); err != nil {
		t.Fatalf("AddPresentationArtifact() error = %v", err)
	}
	data, err := mediaEngine.ExportSave(mediaGameID)
	if err != nil {
		t.Fatalf("ExportSave() error = %v", err)
	}
	var envelope saveEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		t.Fatalf("decode save: %v", err)
	}
	envelope.FormatVersion = "1.1.0"
	oldFormatWithMedia, err := marshalSave(envelope)
	if err != nil {
		t.Fatalf("marshal downgraded save: %v", err)
	}
	if _, err := mediaEngine.ImportSave(oldFormatWithMedia); !errors.Is(err, ErrSaveIncompatible) {
		t.Fatalf("ImportSave(unreleased format with media) error = %v, want ErrSaveIncompatible", err)
	}
}

func TestImportSaveRejectsUnreleasedFormatVersions(t *testing.T) {
	engine := NewEngine("1.0.0")
	for _, formatVersion := range []string{"1.1.0", "1.4.0", "2.0.0"} {
		t.Run(formatVersion, func(t *testing.T) {
			data, err := marshalSave(saveEnvelope{
				FormatVersion: formatVersion, GameVersion: "1.0.0", StoryID: "test-story",
				StoryVersion: "1.0.0", StoryFormatVersion: StorylineFormatVersion,
				Payload: savePayload{
					Story: testStory(), LocationID: "hall", Options: DefaultGameOptions(), StateRevision: 1,
					Actions: []GameAction{},
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := engine.ImportSave(data); !errors.Is(err, ErrSaveIncompatible) {
				t.Fatalf("ImportSave(format %s) error = %v, want ErrSaveIncompatible", formatVersion, err)
			}
		})
	}
}

func TestEnablePersistenceRejectsUnreleasedSaveFormat(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "legacy-game.json")
	legacy, err := marshalSave(saveEnvelope{
		FormatVersion: "1.2.0", GameVersion: "1.0.0", StoryID: "test-story",
		StoryVersion: "1.0.0", StoryFormatVersion: StorylineFormatVersion,
		Payload: savePayload{
			Story: testStory(), LocationID: "hall", Options: DefaultGameOptions(), StateRevision: 1,
			Actions: []GameAction{},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, legacy, 0o600); err != nil {
		t.Fatal(err)
	}

	engine := NewEngine("1.0.0")
	if err := engine.EnablePersistence(root); !errors.Is(err, ErrSaveIncompatible) {
		t.Fatalf("EnablePersistence() error = %v, want ErrSaveIncompatible", err)
	}
}

func TestDeleteGameRemovesLocalSaveButNotExportedCopy(t *testing.T) {
	root := t.TempDir()
	engine := NewEngine("1.4.0")
	if err := engine.EnablePersistence(root); err != nil {
		t.Fatal(err)
	}
	gameID := startTestGame(t, engine)
	exported, err := engine.ExportSave(gameID)
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.DeleteGame(gameID); err != nil {
		t.Fatalf("DeleteGame() error = %v", err)
	}
	if games := engine.ListGames(); len(games) != 0 {
		t.Fatalf("ListGames() after deletion = %#v, want no games", games)
	}
	if _, err := os.Stat(filepath.Join(root, gameID+".json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("local save still exists or could not be checked: %v", err)
	}
	if _, err := NewEngine("1.4.0").ImportSave(exported); err != nil {
		t.Fatalf("ImportSave(exported copy) after local deletion error = %v", err)
	}
}

func TestPersistenceFailureReportsCommittedAction(t *testing.T) {
	engine := NewEngine("1.4.0")
	if err := engine.EnablePersistence(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	gameID := startTestGame(t, engine)
	engine.mu.Lock()
	engine.persistenceDir = filepath.Join(t.TempDir(), "missing")
	engine.mu.Unlock()

	result, err := engine.Move(gameID, "east", VerbosityNormal)
	if err == nil || !strings.Contains(err.Error(), "committed in memory") {
		t.Fatalf("Move() error = %v, want explicit committed-action persistence error", err)
	}
	if result.Status != ActionApplied || result.ActionNumber != 1 {
		t.Fatalf("Move() result = %#v, want committed action 1", result)
	}
	context, contextErr := engine.GetGameContext(gameID)
	if contextErr != nil || context.Location.ID != "garden" || context.StateRevision != 2 {
		t.Fatalf("committed state = %#v, error = %v", context, contextErr)
	}
	action, actionErr := engine.GetGameAction(gameID, 1)
	if actionErr != nil || action.Status != ActionApplied {
		t.Fatalf("committed history action = %#v, error = %v", action, actionErr)
	}
}

func equalUint32s(left, right []uint32) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func TestImportSaveAcceptsOlderGameVersionAndRejectsFutureVersion(t *testing.T) {
	engine := NewEngine("1.4.0")
	gameID := startTestGame(t, engine)
	if _, err := engine.Look(gameID, VerbosityNormal); err != nil {
		t.Fatalf("Look() error = %v", err)
	}
	data, err := engine.ExportSave(gameID)
	if err != nil {
		t.Fatalf("ExportSave() error = %v", err)
	}
	corrupt := append([]byte(nil), data...)
	corrupt[len(corrupt)-1] ^= 1
	if _, err := engine.ImportSave(corrupt); !errors.Is(err, ErrSaveCorrupt) {
		t.Fatalf("ImportSave(corrupt) error = %v, want ErrSaveCorrupt", err)
	}
	var envelope saveEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		t.Fatalf("unmarshal save: %v", err)
	}
	envelope.StoryFormatVersion = "1.0.0"
	olderStoryFormatSave, err := marshalSave(envelope)
	if err != nil {
		t.Fatalf("marshal older-story-format save: %v", err)
	}
	if _, err := engine.ImportSave(olderStoryFormatSave); err != nil {
		t.Fatalf("ImportSave(older supported story format) error = %v", err)
	}

	envelope.Payload.Story.Events = map[string]StoryEvent{"reward": {GrantItems: []string{"token"}}}
	unsupportedFeatureSave, err := marshalSave(envelope)
	if err != nil {
		t.Fatalf("marshal save with unsupported story feature: %v", err)
	}
	if _, err := engine.ImportSave(unsupportedFeatureSave); !errors.Is(err, ErrSaveCorrupt) {
		t.Fatalf("ImportSave(unsupported feature in older story format) error = %v, want ErrSaveCorrupt", err)
	}

	envelope.GameVersion = "1.3.0"
	envelope.Payload.Story.Events = nil
	for index := range envelope.Payload.Actions {
		envelope.Payload.Actions[index].GameVersion = "1.3.0"
	}
	envelope.StoryFormatVersion = StorylineFormatVersion
	olderVersionSave, err := marshalSave(envelope)
	if err != nil {
		t.Fatalf("marshal older-version save: %v", err)
	}
	imported, err := engine.ImportSave(olderVersionSave)
	if err != nil {
		t.Fatalf("ImportSave(older game version) error = %v", err)
	}
	reexported, err := engine.ExportSave(imported.ID)
	if err != nil {
		t.Fatalf("ExportSave(imported older game) error = %v", err)
	}
	if _, err := engine.ImportSave(reexported); err != nil {
		t.Fatalf("ImportSave(re-exported older game) error = %v", err)
	}

	futureVersionSave := strings.Replace(string(data), `"game_version": "1.4.0"`, `"game_version": "1.5.0"`, 1)
	if _, err := engine.ImportSave([]byte(futureVersionSave)); !errors.Is(err, ErrSaveIncompatible) {
		t.Fatalf("ImportSave(future game version) error = %v, want ErrSaveIncompatible", err)
	}
	envelope.StoryFormatVersion = "1.3.0"
	futureStoryFormatSave, err := marshalSave(envelope)
	if err != nil {
		t.Fatalf("marshal future-story-format save: %v", err)
	}
	if _, err := engine.ImportSave(futureStoryFormatSave); !errors.Is(err, ErrSaveIncompatible) {
		t.Fatalf("ImportSave(future story format) error = %v, want ErrSaveIncompatible", err)
	}
	versionField := `"format_version": "` + SaveFormatVersion + `"`
	duplicate := strings.Replace(string(data), versionField, versionField+`, "format_version": "`+SaveFormatVersion+`"`, 1)
	if _, err := engine.ImportSave([]byte(duplicate)); !errors.Is(err, ErrSaveCorrupt) {
		t.Fatalf("ImportSave(duplicate key) error = %v, want ErrSaveCorrupt", err)
	}
}

func TestGameOptionsDefaultsAndDoNotChangeWorldRevision(t *testing.T) {
	engine := NewEngine("1.4.0")
	gameID := startTestGame(t, engine)

	options, err := engine.GetGameOptions(gameID)
	if err != nil {
		t.Fatalf("GetGameOptions() error = %v", err)
	}
	if !options.ShowTextAnswer || options.Verbosity != VerbosityNormal || options.WaitForMedia || options.MediaWaitTimeoutSeconds != 0 {
		t.Fatalf("default options = %#v", options)
	}

	updated := GameOptions{
		ShowTextAnswer:          false,
		Verbosity:               VerbosityHigh,
		WaitForMedia:            true,
		MediaWaitTimeoutSeconds: 600,
	}
	options, err = engine.SetGameOptions(gameID, updated)
	if err != nil {
		t.Fatalf("SetGameOptions() error = %v", err)
	}
	if options != updated {
		t.Fatalf("SetGameOptions() = %#v, want %#v", options, updated)
	}

	context, err := engine.GetGameContext(gameID)
	if err != nil {
		t.Fatalf("GetGameContext() error = %v", err)
	}
	if context.StateRevision != 1 {
		t.Fatalf("presentation preference change advanced state revision to %d, want 1", context.StateRevision)
	}
}

func TestGameOptionsRejectInvalidVerbosity(t *testing.T) {
	engine := NewEngine("1.4.0")
	gameID := startTestGame(t, engine)

	_, err := engine.SetGameOptions(gameID, GameOptions{Verbosity: "verbose"})
	if !errors.Is(err, ErrInvalidGameOptions) {
		t.Fatalf("SetGameOptions() error = %v, want ErrInvalidGameOptions", err)
	}
	options, err := engine.GetGameOptions(gameID)
	if err != nil {
		t.Fatalf("GetGameOptions() error = %v", err)
	}
	if options.Verbosity != VerbosityNormal {
		t.Fatalf("verbosity after invalid update = %q, want normal", options.Verbosity)
	}
}

func TestInteractTalkUseItemAndJournal(t *testing.T) {
	engine := NewEngine("1.4.0")
	story := testStory()
	story.Inventory = []string{"key"}
	story.Journal = []string{"The garden gate is locked."}
	location := story.Locations["hall"]
	location.Entities[0].Description = "A brass lamp with a dark wick."
	location.Entities[0].Dialogue = []DialogueLine{{Topic: "help", Response: "The key fits the lamp's base."}}
	location.Entities[0].ItemUses = []ItemUse{{
		Item:        "key",
		Outcome:     "The key turns and the lamp lights.",
		Consume:     true,
		JournalFact: "The lamp is lit.",
		QuestFlag:   "lamp_lit",
	}}
	story.Locations["hall"] = location

	created, err := engine.StartGame(story)
	if err != nil {
		t.Fatalf("StartGame() error = %v", err)
	}
	gameID := created.ID

	interacted, err := engine.Interact(gameID, "lamp", VerbosityNormal)
	if err != nil || interacted.Status != ActionApplied || !strings.Contains(interacted.Outcome, "dark wick") {
		t.Fatalf("Interact() = %#v, error = %v", interacted, err)
	}
	talked, err := engine.Talk(gameID, "lamp", "help", VerbosityNormal)
	if err != nil || talked.Status != ActionApplied || !strings.Contains(talked.Outcome, "key fits") {
		t.Fatalf("Talk() = %#v, error = %v", talked, err)
	}
	used, err := engine.UseItem(gameID, "key", "lamp", VerbosityNormal)
	if err != nil || used.Status != ActionApplied || used.StateRevision != 2 || used.ActionNumber != 3 {
		t.Fatalf("UseItem() = %#v, error = %v", used, err)
	}

	context, err := engine.GetGameContext(gameID)
	if err != nil {
		t.Fatalf("GetGameContext() error = %v", err)
	}
	if context.StateRevision != 2 || len(context.Inventory) != 0 {
		t.Fatalf("context revision/inventory = %d/%v, want 2/empty", context.StateRevision, context.Inventory)
	}
	if len(context.Journal) != 2 || context.Journal[1] != "The lamp is lit." {
		t.Fatalf("context journal = %v, want initial and newly learned facts", context.Journal)
	}
	instance, err := engine.game(gameID)
	if err != nil {
		t.Fatalf("engine.game() error = %v", err)
	}
	instance.mu.RLock()
	questFlagSet := instance.questFlags["lamp_lit"]
	instance.mu.RUnlock()
	if !questFlagSet {
		t.Fatal("item use did not set the authoritative quest flag")
	}

	rejected, err := engine.Talk(gameID, "lamp", "secret", VerbosityLow)
	if err != nil || rejected.Status != ActionRejected || rejected.ReasonCode != "unknown_topic" || rejected.StateRevision != 2 {
		t.Fatalf("Talk(unknown topic) = %#v, error = %v", rejected, err)
	}
}

func TestTakeItemIsExplicitAndRemainsCollectedAfterConsumptionAndReload(t *testing.T) {
	engine := NewEngine("1.4.0")
	story := testStory()
	location := story.Locations["hall"]
	location.Entities[0].ItemUses = []ItemUse{{Item: "relic", Outcome: "The relic is absorbed by the lamp.", Consume: true}}
	location.Entities = append(location.Entities, Entity{
		ID: "relic", Name: "Stone pedestal", Visible: true, PickupItem: "relic", PickupEventID: "relic-found",
	})
	story.Locations["hall"] = location
	story.Events = map[string]StoryEvent{"relic-found": {GrantItems: []string{"shard"}}}

	started, err := engine.StartGame(story)
	if err != nil {
		t.Fatalf("StartGame() error = %v", err)
	}
	gameID := started.ID
	context, err := engine.GetGameContext(gameID)
	if err != nil {
		t.Fatalf("GetGameContext() error = %v", err)
	}
	if !context.Location.Entities[1].CanPickUp {
		t.Fatal("visible pickup object was not marked available")
	}

	pickedUp, err := engine.TakeItem(gameID, "relic", VerbosityNormal)
	if err != nil || pickedUp.Status != ActionApplied || pickedUp.StateRevision != 2 {
		t.Fatalf("TakeItem() = %#v, error = %v", pickedUp, err)
	}
	if pickedUp.Outcome != "You obtain relic from Stone pedestal." {
		t.Fatalf("pickup outcome = %q", pickedUp.Outcome)
	}
	context, err = engine.GetGameContext(gameID)
	if err != nil {
		t.Fatalf("GetGameContext() after pickup error = %v", err)
	}
	if context.Location.Entities[1].CanPickUp || len(context.Inventory) != 2 || context.Inventory[0] != "relic" || context.Inventory[1] != "shard" {
		t.Fatalf("context after pickup = %#v, want unavailable object and relic plus event reward", context)
	}

	if used, err := engine.UseItem(gameID, "relic", "lamp", VerbosityNormal); err != nil || used.Status != ActionApplied {
		t.Fatalf("UseItem() = %#v, error = %v", used, err)
	}
	repeated, err := engine.TakeItem(gameID, "relic", VerbosityNormal)
	if err != nil || repeated.Status != ActionRejected || repeated.ReasonCode != "item_already_taken" {
		t.Fatalf("TakeItem() after consuming item = %#v, error = %v", repeated, err)
	}

	save, err := engine.ExportSave(gameID)
	if err != nil {
		t.Fatalf("ExportSave() error = %v", err)
	}
	loaded, err := engine.ImportSave(save)
	if err != nil {
		t.Fatalf("ImportSave() error = %v", err)
	}
	context, err = engine.GetGameContext(loaded.ID)
	if err != nil {
		t.Fatalf("GetGameContext() after reload error = %v", err)
	}
	if context.Location.Entities[1].CanPickUp || len(context.Inventory) != 1 || context.Inventory[0] != "shard" {
		t.Fatalf("context after reload = %#v, want collected object and remaining event reward", context)
	}
}

func TestLocationEventGrantsItemsOnceIncludingAtGameStartAndAfterReload(t *testing.T) {
	engine := NewEngine("1.4.0")
	story := testStory()
	hall := story.Locations["hall"]
	hall.EventID = "first-arrival"
	story.Locations["hall"] = hall
	garden := story.Locations["garden"]
	garden.EventID = "garden-arrival"
	story.Locations["garden"] = garden
	story.Events = map[string]StoryEvent{
		"first-arrival":  {GrantItems: []string{"welcome-token"}},
		"garden-arrival": {GrantItems: []string{"map-fragment"}},
	}

	started, err := engine.StartGame(story)
	if err != nil {
		t.Fatalf("StartGame() error = %v", err)
	}
	context, err := engine.GetGameContext(started.ID)
	if err != nil || len(context.Inventory) != 1 || context.Inventory[0] != "welcome-token" {
		t.Fatalf("starting context inventory = %v, error = %v", context.Inventory, err)
	}
	for _, direction := range []string{"east", "west", "east"} {
		if _, err := engine.Move(started.ID, direction, VerbosityNormal); err != nil {
			t.Fatalf("Move(%q) error = %v", direction, err)
		}
	}
	context, err = engine.GetGameContext(started.ID)
	if err != nil || len(context.Inventory) != 2 || context.Inventory[1] != "map-fragment" {
		t.Fatalf("inventory after repeated entry = %v, error = %v", context.Inventory, err)
	}

	save, err := engine.ExportSave(started.ID)
	if err != nil {
		t.Fatalf("ExportSave() error = %v", err)
	}
	loaded, err := engine.ImportSave(save)
	if err != nil {
		t.Fatalf("ImportSave() error = %v", err)
	}
	if _, err := engine.Move(loaded.ID, "west", VerbosityNormal); err != nil {
		t.Fatalf("Move(west) after reload error = %v", err)
	}
	if _, err := engine.Move(loaded.ID, "east", VerbosityNormal); err != nil {
		t.Fatalf("Move(east) after reload error = %v", err)
	}
	context, err = engine.GetGameContext(loaded.ID)
	if err != nil || len(context.Inventory) != 2 {
		t.Fatalf("inventory after reloading and re-entering = %v, error = %v", context.Inventory, err)
	}
}

func TestSuccessfulItemUseEventGrantsOnlyOnce(t *testing.T) {
	engine := NewEngine("1.4.0")
	story := testStory()
	story.Inventory = []string{"key"}
	location := story.Locations["hall"]
	location.Entities[0].ItemUses = []ItemUse{{Item: "key", Outcome: "The machine bursts.", EventID: "machine-bursts"}}
	story.Locations["hall"] = location
	story.Events = map[string]StoryEvent{"machine-bursts": {GrantItems: []string{"gear"}}}
	started, err := engine.StartGame(story)
	if err != nil {
		t.Fatalf("StartGame() error = %v", err)
	}

	first, err := engine.UseItem(started.ID, "key", "lamp", VerbosityNormal)
	if err != nil || first.Status != ActionApplied || first.StateRevision != 2 {
		t.Fatalf("first UseItem() = %#v, error = %v", first, err)
	}
	second, err := engine.UseItem(started.ID, "key", "lamp", VerbosityNormal)
	if err != nil || second.Status != ActionApplied || second.StateRevision != 2 {
		t.Fatalf("second UseItem() = %#v, error = %v", second, err)
	}
	context, err := engine.GetGameContext(started.ID)
	if err != nil || len(context.Inventory) != 2 || context.Inventory[1] != "gear" {
		t.Fatalf("inventory after repeated event = %v, error = %v", context.Inventory, err)
	}
}

func TestValidateStoryRejectsUnavailablePickupsAndUntriggeredEventEffects(t *testing.T) {
	story := testStory()
	location := story.Locations["hall"]
	location.Entities = append(location.Entities, Entity{
		ID: "hidden-relic", Name: "Hidden relic", Visible: false, PickupItem: "relic",
	})
	story.Locations["hall"] = location
	story.Events = map[string]StoryEvent{"unused-event": {GrantItems: []string{"token"}}}

	err := ValidateStory(story)
	if !errors.Is(err, ErrInvalidStory) {
		t.Fatalf("ValidateStory() error = %v, want ErrInvalidStory", err)
	}
	var validationErr *StoryValidationError
	if !errors.As(err, &validationErr) {
		t.Fatalf("ValidateStory() error type = %T, want *StoryValidationError", err)
	}
	paths := make(map[string]bool, len(validationErr.Issues))
	for _, issue := range validationErr.Issues {
		paths[issue.Path] = true
	}
	if !paths[`story.locations["hall"].entities[2].pickup_item`] || !paths[`story.events["unused-event"]`] {
		t.Fatalf("validation paths = %v, want hidden pickup and untriggered event errors", paths)
	}
}

func TestQuestFlagRequirementsGateItemsAndExits(t *testing.T) {
	engine := NewEngine("1.4.0")
	story := testStory()
	story.Inventory = []string{"mirror", "key"}
	story.QuestFlags = map[string]bool{"riddle_solved": false, "door_open": false}
	location := story.Locations["hall"]
	location.ExitRequirements = map[string][]string{"east": {"door_open"}}
	location.Entities = []Entity{
		{
			ID: "riddle", Name: "Riddle plate", Visible: true,
			ItemUses: []ItemUse{{Item: "mirror", Outcome: "The reflected inscription reveals the answer.", QuestFlag: "riddle_solved"}},
		},
		{
			ID: "door", Name: "Locked door", Visible: true,
			ItemUses: []ItemUse{{Item: "key", Outcome: "The lock turns and the door opens.", QuestFlag: "door_open", RequiredQuestFlags: []string{"riddle_solved"}}},
		},
	}
	story.Locations["hall"] = location

	created, err := engine.StartGame(story)
	if err != nil {
		t.Fatalf("StartGame() error = %v", err)
	}
	gameID := created.ID

	lockedMove, err := engine.Move(gameID, "east", VerbosityNormal)
	if err != nil || lockedMove.Status != ActionRejected || lockedMove.ReasonCode != "exit_locked" || lockedMove.StateRevision != 1 {
		t.Fatalf("Move(locked exit) = %#v, error = %v", lockedMove, err)
	}
	lockedUse, err := engine.UseItem(gameID, "key", "door", VerbosityNormal)
	if err != nil || lockedUse.Status != ActionRejected || lockedUse.ReasonCode != "puzzle_locked" || lockedUse.StateRevision != 1 {
		t.Fatalf("UseItem(locked door) = %#v, error = %v", lockedUse, err)
	}

	riddle, err := engine.UseItem(gameID, "mirror", "riddle", VerbosityNormal)
	if err != nil || riddle.Status != ActionApplied || riddle.StateRevision != 2 {
		t.Fatalf("UseItem(solve riddle) = %#v, error = %v", riddle, err)
	}
	opened, err := engine.UseItem(gameID, "key", "door", VerbosityNormal)
	if err != nil || opened.Status != ActionApplied || opened.StateRevision != 3 {
		t.Fatalf("UseItem(open door) = %#v, error = %v", opened, err)
	}
	move, err := engine.Move(gameID, "east", VerbosityNormal)
	if err != nil || move.Status != ActionApplied || move.StateRevision != 4 {
		t.Fatalf("Move(open exit) = %#v, error = %v", move, err)
	}
}

func TestLowVerbosityOmitsOptionalChangeDetails(t *testing.T) {
	engine := NewEngine("1.4.0")
	gameID := startTestGame(t, engine)

	result, err := engine.Move(gameID, "east", VerbosityLow)
	if err != nil {
		t.Fatalf("Move() error = %v", err)
	}
	if result.Status != ActionApplied || len(result.Changes) != 0 || result.Outcome == "" {
		t.Fatalf("low-verbosity Move() = %#v, want essential outcome without optional changes", result)
	}
	actions, err := engine.ListGameActions(gameID, HistoryQuery{All: true})
	if err != nil || len(actions) != 1 || len(actions[0].Changes) != 1 || actions[0].Changes[0] != "location:garden" {
		t.Fatalf("low-verbosity action history = %#v, error = %v; want recorded location", actions, err)
	}
	for _, legacy := range []bool{false, true} {
		if legacy {
			instance, err := engine.game(gameID)
			if err != nil {
				t.Fatal(err)
			}
			instance.actions[0].Changes = nil
		}
		scenes, err := engine.ListActionScenes(gameID)
		if err != nil || len(scenes) != 1 || scenes[0].Name != "Garden" {
			t.Fatalf("ListActionScenes(legacy=%v) = %#v, error = %v; want Garden", legacy, scenes, err)
		}
	}
}

func TestStartGameRejectsMissingStoryPackageAssets(t *testing.T) {
	story := testStory()
	room := story.Locations["hall"]
	room.AssetPaths = []string{"assets/room.png"}
	story.Locations["hall"] = room
	if _, err := NewEngine("1.4.0").StartGame(story); !errors.Is(err, ErrInvalidStory) || !strings.Contains(err.Error(), "image assets are missing") {
		t.Fatalf("StartGame() error = %v, want missing package error", err)
	}
}

func TestImportSaveRejectsIncompleteOrInvalidStoryPackage(t *testing.T) {
	engine := NewEngine("1.4.0")
	gameID := startTestGame(t, engine)
	data, err := engine.ExportSave(gameID)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		modify func(*saveEnvelope)
	}{
		{"missing assets", func(envelope *saveEnvelope) {
			room := envelope.Payload.Story.Locations["hall"]
			room.AssetPaths = []string{"assets/room.png"}
			envelope.Payload.Story.Locations["hall"] = room
		}},
		{"invalid archive", func(envelope *saveEnvelope) {
			envelope.Payload.StoryPackage = []byte("not an archive")
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var envelope saveEnvelope
			if err := json.Unmarshal(data, &envelope); err != nil {
				t.Fatal(err)
			}
			test.modify(&envelope)
			modified, err := marshalSave(envelope)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := engine.ImportSave(modified); !errors.Is(err, ErrSaveCorrupt) {
				t.Fatalf("ImportSave() error = %v, want corrupt save", err)
			}
		})
	}
}

func TestMalformedMoveAndStoryValidationDiagnostics(t *testing.T) {
	engine := NewEngine("1.4.0")
	gameID := startTestGame(t, engine)
	if _, err := engine.Move(gameID, "  ", VerbosityNormal); !errors.Is(err, ErrInvalidCommand) {
		t.Fatalf("Move(blank direction) error = %v, want ErrInvalidCommand", err)
	}
	actions, err := engine.ListGameActions(gameID, HistoryQuery{All: true})
	if err != nil || len(actions) != 0 {
		t.Fatalf("history after malformed move = %#v, error = %v; want no recorded action", actions, err)
	}

	invalid := testStory()
	invalid.Locations["hall"] = Location{
		ID:    "wrong-id",
		Name:  "",
		Exits: map[string]string{"north": "missing"},
		Entities: []Entity{{
			ID:       "lamp",
			Name:     "Lamp",
			Dialogue: []DialogueLine{{Topic: "", Response: ""}},
		}},
	}
	_, err = engine.StartGame(invalid)
	var validationError *StoryValidationError
	if !errors.As(err, &validationError) {
		t.Fatalf("StartGame(invalid story) error = %v, want StoryValidationError", err)
	}
	if len(validationError.Issues) < 4 {
		t.Fatalf("validation issues = %#v, want all detected location/entity issues", validationError.Issues)
	}
	for _, issue := range validationError.Issues {
		if issue.Path == "" || issue.Message == "" || issue.SuggestedFix == "" {
			t.Errorf("validation issue is missing path, explanation, or suggested fix: %#v", issue)
		}
	}
	if got := len(engine.ListGames()); got != 1 {
		t.Fatalf("failed StartGame added a game: count = %d, want only original game", got)
	}
}
