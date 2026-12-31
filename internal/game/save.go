package game

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
)

const (
	SaveFormatVersion      = "1.0.0"
	StorylineFormatVersion = "1.2.0"
	MaxSaveBytes           = 128 << 20
)

var (
	ErrSaveCorrupt      = errors.New("corrupt save")
	ErrSaveIncompatible = errors.New("incompatible save")
)

type saveEnvelope struct {
	FormatVersion      string      `json:"format_version"`
	GameVersion        string      `json:"game_version"`
	StoryID            string      `json:"story_id"`
	StoryVersion       string      `json:"story_version"`
	StoryFormatVersion string      `json:"story_format_version"`
	Payload            savePayload `json:"payload"`
	PayloadSHA256      string      `json:"payload_sha256"`
}

type savePayload struct {
	Story                        Storyline              `json:"story"`
	StoryPackage                 []byte                 `json:"story_package,omitempty"`
	LocationID                   string                 `json:"location_id"`
	Inventory                    []string               `json:"inventory"`
	Character                    CharacterSheet         `json:"character"`
	Journal                      []string               `json:"journal"`
	QuestFlags                   map[string]bool        `json:"quest_flags"`
	Options                      GameOptions            `json:"options"`
	StateRevision                uint64                 `json:"state_revision"`
	Actions                      []GameAction           `json:"actions"`
	RandomEvents                 []RandomEvent          `json:"random_events,omitempty"`
	InitialPresentationProfileID string                 `json:"initial_presentation_profile_id,omitempty"`
	PresentationProfileID        string                 `json:"presentation_profile_id,omitempty"`
	PresentationArtifacts        []PresentationArtifact `json:"presentation_artifacts,omitempty"`
	CollectedPickups             []savedPickup          `json:"collected_pickups,omitempty"`
	FiredStoryEvents             []string               `json:"fired_story_events,omitempty"`
	PuzzleProgress               []savedPuzzleProgress  `json:"puzzle_progress,omitempty"`
	CreatedAt                    string                 `json:"created_at,omitempty"`
	UpdatedAt                    string                 `json:"updated_at,omitempty"`
}

type savedPickup struct {
	LocationID string `json:"location_id"`
	EntityID   string `json:"entity_id"`
}

type savedPuzzleProgress struct {
	LocationID string `json:"location_id"`
	PuzzleID   string `json:"puzzle_id"`
	PuzzleProgress
}

// ExportSave serializes one authoritative game snapshot and its structured history.
func (e *Engine) ExportSave(gameID string) ([]byte, error) {
	instance, err := e.game(gameID)
	if err != nil {
		return nil, err
	}
	instance.actionMu.Lock()
	defer instance.actionMu.Unlock()
	instance.mu.RLock()
	story := cloneStory(instance.story)
	storyPackage := story.PackageData
	story.PackageData = nil
	payload := savePayload{
		Story:                        story,
		StoryPackage:                 storyPackage,
		LocationID:                   instance.locationID,
		Inventory:                    append([]string(nil), instance.inventory...),
		Character:                    cloneCharacter(instance.character),
		Journal:                      append([]string(nil), instance.journal...),
		QuestFlags:                   cloneBoolMap(instance.questFlags),
		Options:                      instance.options,
		StateRevision:                instance.stateRevision,
		Actions:                      cloneActionsForSave(instance.actions),
		RandomEvents:                 cloneRandomEvents(instance.randomEvents),
		InitialPresentationProfileID: instance.initialPresentationProfileID,
		PresentationProfileID:        instance.presentationProfileID,
		PresentationArtifacts:        clonePresentationArtifacts(instance.presentationArtifacts),
		CollectedPickups:             sortedCollectedPickups(instance.collectedPickups),
		FiredStoryEvents:             sortedTrueMapKeys(instance.firedStoryEvents),
		PuzzleProgress:               savedPuzzles(instance.puzzleProgress),
		CreatedAt:                    formatGameTime(instance.createdAt),
		UpdatedAt:                    formatGameTime(instance.updatedAt),
	}
	gameVersion := instance.gameVersion
	storyID := instance.story.ID
	storyVersion := instance.story.Version
	instance.mu.RUnlock()

	return marshalSave(saveEnvelope{
		FormatVersion:      SaveFormatVersion,
		GameVersion:        gameVersion,
		StoryID:            storyID,
		StoryVersion:       storyVersion,
		StoryFormatVersion: StorylineFormatVersion,
		Payload:            payload,
	})
}

// ImportSave validates a portable snapshot and creates a new local game instance.
func (e *Engine) ImportSave(data []byte) (GameSummary, error) {
	return e.importSave(data, "", true)
}

func (e *Engine) importSave(data []byte, localGameID string, persist bool) (GameSummary, error) {
	if len(data) == 0 || len(data) > MaxSaveBytes {
		return GameSummary{}, fmt.Errorf("%w: save size is outside the supported limit", ErrSaveCorrupt)
	}
	if err := rejectDuplicateJSON(data); err != nil {
		return GameSummary{}, fmt.Errorf("%w: %v", ErrSaveCorrupt, err)
	}
	var envelope saveEnvelope
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&envelope); err != nil {
		return GameSummary{}, fmt.Errorf("%w: invalid JSON: %v", ErrSaveCorrupt, err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return GameSummary{}, fmt.Errorf("%w: save contains trailing data", ErrSaveCorrupt)
	}
	if envelope.FormatVersion != SaveFormatVersion || !storyFormatVersionSupportedBy(envelope.StoryFormatVersion) {
		return GameSummary{}, fmt.Errorf("%w: unsupported save or storyline format", ErrSaveIncompatible)
	}
	if !gameVersionSupportedBy(envelope.GameVersion, e.gameVersion) {
		return GameSummary{}, fmt.Errorf("%w: save requires game version %s", ErrSaveIncompatible, envelope.GameVersion)
	}
	payloadData, err := json.Marshal(envelope.Payload)
	if err != nil || envelope.PayloadSHA256 != digestSave(payloadData) {
		return GameSummary{}, fmt.Errorf("%w: payload digest does not match", ErrSaveCorrupt)
	}
	if envelope.StoryID != envelope.Payload.Story.ID || envelope.StoryVersion != envelope.Payload.Story.Version {
		return GameSummary{}, fmt.Errorf("%w: save identity does not match its payload", ErrSaveCorrupt)
	}
	payload := envelope.Payload
	payload.Story.PackageData = payload.StoryPackage
	if err := ValidateStory(payload.Story); err != nil {
		return GameSummary{}, fmt.Errorf("%w: embedded story is invalid: %v", ErrSaveCorrupt, err)
	}
	if err := validateStoryPackage(payload.Story); err != nil {
		return GameSummary{}, fmt.Errorf("%w: embedded story package is invalid: %v", ErrSaveCorrupt, err)
	}
	if !storyFormatSupportsChecks(envelope.StoryFormatVersion) && storyHasChecks(payload.Story) {
		return GameSummary{}, fmt.Errorf("%w: embedded story uses checks not supported by its declared format", ErrSaveCorrupt)
	}
	if !storyFormatSupportsProfiles(envelope.StoryFormatVersion) && storyHasPresentationProfiles(payload.Story) {
		return GameSummary{}, fmt.Errorf("%w: embedded story uses presentation profiles not supported by its declared format", ErrSaveCorrupt)
	}
	if !storyFormatSupportsScenePerspectives(envelope.StoryFormatVersion) && storyHasScenePerspectives(payload.Story) {
		return GameSummary{}, fmt.Errorf("%w: embedded story uses spatial relations or perspectives not supported by its declared format", ErrSaveCorrupt)
	}
	if !storyFormatSupportsAcquisition(envelope.StoryFormatVersion) && storyHasAcquisitionFeatures(payload.Story) {
		return GameSummary{}, fmt.Errorf("%w: embedded story uses item acquisition features not supported by its declared format", ErrSaveCorrupt)
	}
	if !storyFormatSupportsFeature(envelope.StoryFormatVersion, "1.2.0") && storyHasPuzzles(payload.Story) {
		return GameSummary{}, fmt.Errorf("%w: embedded story uses puzzles not supported by its declared format", ErrSaveCorrupt)
	}
	if !saveFormatSupportsProfiles(envelope.FormatVersion) && saveHasPresentationProfileHistory(payload) {
		return GameSummary{}, fmt.Errorf("%w: save contains profile history not supported by its declared format", ErrSaveCorrupt)
	}
	if envelope.FormatVersion != SaveFormatVersion && len(payload.PresentationArtifacts) != 0 {
		return GameSummary{}, fmt.Errorf("%w: save contains media artifacts not supported by its declared format", ErrSaveCorrupt)
	}
	if _, ok := payload.Story.Locations[payload.LocationID]; !ok {
		return GameSummary{}, fmt.Errorf("%w: current location does not exist", ErrSaveCorrupt)
	}
	if payload.StateRevision == 0 || (payload.Options.Verbosity != VerbosityLow && payload.Options.Verbosity != VerbosityNormal && payload.Options.Verbosity != VerbosityHigh) {
		return GameSummary{}, fmt.Errorf("%w: game state is invalid", ErrSaveCorrupt)
	}
	for index, action := range payload.Actions {
		if action.ActionNumber != uint64(index+1) || action.GameID != "" || !gameVersionSupportedBy(action.GameVersion, e.gameVersion) || action.StateRevision > payload.StateRevision {
			return GameSummary{}, fmt.Errorf("%w: action history is invalid", ErrSaveCorrupt)
		}
	}
	if err := validateRandomEvents(payload.RandomEvents, payload.Actions); err != nil {
		return GameSummary{}, fmt.Errorf("%w: random audit is invalid: %v", ErrSaveCorrupt, err)
	}
	if err := validatePresentationProfileHistory(payload.InitialPresentationProfileID, payload.PresentationProfileID, payload.Story, payload.Actions); err != nil {
		return GameSummary{}, fmt.Errorf("%w: presentation profile history is invalid: %v", ErrSaveCorrupt, err)
	}
	if err := validatePresentationArtifacts(payload.PresentationArtifacts, payload.StateRevision, payload.Actions); err != nil {
		return GameSummary{}, fmt.Errorf("%w: presentation media is invalid: %v", ErrSaveCorrupt, err)
	}
	collectedPickups, firedStoryEvents, err := validateSavedAcquisitionState(payload.Story, payload.CollectedPickups, payload.FiredStoryEvents)
	if err != nil {
		return GameSummary{}, fmt.Errorf("%w: item acquisition state is invalid: %v", ErrSaveCorrupt, err)
	}
	puzzles, err := validateSavedPuzzles(payload.Story, payload.PuzzleProgress)
	if err != nil {
		return GameSummary{}, fmt.Errorf("%w: puzzle state is invalid: %v", ErrSaveCorrupt, err)
	}
	createdAt, createdErr := parseGameTime(payload.CreatedAt)
	updatedAt, updatedErr := parseGameTime(payload.UpdatedAt)
	if createdErr != nil || updatedErr != nil {
		return GameSummary{}, fmt.Errorf("%w: session timestamps are invalid", ErrSaveCorrupt)
	}
	if persist {
		// A save imported as a new local game starts its own session now.
		createdAt = time.Now().UTC().Truncate(time.Second)
		updatedAt = createdAt
	}
	random, err := newRandomStream()
	if err != nil {
		return GameSummary{}, err
	}
	if localGameID == "" {
		localGameID, err = newGameID()
		if err != nil {
			return GameSummary{}, fmt.Errorf("create game ID: %w", err)
		}
	}
	for index := range payload.Actions {
		payload.Actions[index].GameID = localGameID
	}
	visited := visitedLocations(payload.Story, payload.Actions)
	visited[payload.LocationID] = true
	instance := &gameInstance{
		id:                           localGameID,
		gameVersion:                  e.gameVersion,
		story:                        cloneStory(payload.Story),
		locationID:                   payload.LocationID,
		inventory:                    append([]string(nil), payload.Inventory...),
		collectedPickups:             collectedPickups,
		firedStoryEvents:             firedStoryEvents,
		puzzleProgress:               puzzles,
		visited:                      visited,
		character:                    cloneCharacter(payload.Character),
		journal:                      append([]string(nil), payload.Journal...),
		questFlags:                   cloneBoolMap(payload.QuestFlags),
		options:                      payload.Options,
		stateRevision:                payload.StateRevision,
		actions:                      cloneActions(payload.Actions),
		random:                       random,
		randomEvents:                 cloneRandomEvents(payload.RandomEvents),
		initialPresentationProfileID: payload.InitialPresentationProfileID,
		presentationProfileID:        payload.PresentationProfileID,
		presentationArtifacts:        clonePresentationArtifacts(payload.PresentationArtifacts),
		createdAt:                    createdAt,
		updatedAt:                    updatedAt,
	}
	e.mu.Lock()
	if _, exists := e.games[localGameID]; exists {
		e.mu.Unlock()
		return GameSummary{}, fmt.Errorf("game %q is already loaded", localGameID)
	}
	e.games[localGameID] = instance
	e.mu.Unlock()
	if persist {
		if err := e.persistGame(localGameID); err != nil {
			e.mu.Lock()
			delete(e.games, localGameID)
			e.mu.Unlock()
			return GameSummary{}, err
		}
	}
	return instance.summary(), nil
}

func sortedCollectedPickups(pickups map[pickupKey]bool) []savedPickup {
	result := make([]savedPickup, 0, len(pickups))
	for key, collected := range pickups {
		if collected {
			result = append(result, savedPickup{LocationID: key.LocationID, EntityID: key.EntityID})
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].LocationID != result[j].LocationID {
			return result[i].LocationID < result[j].LocationID
		}
		return result[i].EntityID < result[j].EntityID
	})
	return result
}

func sortedTrueMapKeys(values map[string]bool) []string {
	result := make([]string, 0, len(values))
	for value, enabled := range values {
		if enabled {
			result = append(result, value)
		}
	}
	sort.Strings(result)
	return result
}

func validateSavedAcquisitionState(story Storyline, pickups []savedPickup, eventIDs []string) (map[pickupKey]bool, map[string]bool, error) {
	collected := make(map[pickupKey]bool, len(pickups))
	for _, pickup := range pickups {
		key := pickupKey{LocationID: pickup.LocationID, EntityID: pickup.EntityID}
		location, exists := story.Locations[key.LocationID]
		if !exists {
			return nil, nil, fmt.Errorf("pickup refers to missing location %q", key.LocationID)
		}
		found := false
		for _, entity := range location.Entities {
			if entity.ID == key.EntityID && entity.PickupItem != "" {
				found = true
				break
			}
		}
		if !found {
			return nil, nil, fmt.Errorf("pickup refers to missing or non-pickup entity %q", key.EntityID)
		}
		if collected[key] {
			return nil, nil, fmt.Errorf("pickup for entity %q is duplicated", key.EntityID)
		}
		collected[key] = true
	}
	fired := make(map[string]bool, len(eventIDs))
	for _, eventID := range eventIDs {
		if _, exists := story.Events[eventID]; !exists {
			return nil, nil, fmt.Errorf("fired event %q has no item-grant effect", eventID)
		}
		if fired[eventID] {
			return nil, nil, fmt.Errorf("fired event %q is duplicated", eventID)
		}
		fired[eventID] = true
	}
	return collected, fired, nil
}

func marshalSave(envelope saveEnvelope) ([]byte, error) {
	payloadData, err := json.Marshal(envelope.Payload)
	if err != nil {
		return nil, fmt.Errorf("encode save payload: %w", err)
	}
	envelope.PayloadSHA256 = digestSave(payloadData)
	data, err := json.MarshalIndent(envelope, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode save: %w", err)
	}
	if len(data) > MaxSaveBytes {
		return nil, fmt.Errorf("save exceeds %d byte limit", MaxSaveBytes)
	}
	return data, nil
}

func gameVersionSupportedBy(savedVersion, currentVersion string) bool {
	saved, savedErr := semver.StrictNewVersion(savedVersion)
	current, currentErr := semver.StrictNewVersion(currentVersion)
	if savedErr != nil || currentErr != nil {
		return false
	}
	return !saved.GreaterThan(current)
}

func parseReleaseVersion(value string) ([3]uint64, bool) {
	var parsed [3]uint64
	parts := strings.Split(value, ".")
	if len(parts) != len(parsed) {
		return parsed, false
	}
	for index, part := range parts {
		if part == "" || (len(part) > 1 && part[0] == '0') {
			return parsed, false
		}
		component, err := strconv.ParseUint(part, 10, 64)
		if err != nil {
			return parsed, false
		}
		parsed[index] = component
	}
	return parsed, true
}

func validatePresentationProfileHistory(initialProfileID, activeProfileID string, story Storyline, actions []GameAction) error {
	if len(story.PresentationProfiles) == 0 {
		if initialProfileID != "" || activeProfileID != "" {
			return errors.New("save refers to a profile that the embedded story does not define")
		}
		for _, action := range actions {
			if action.PresentationProfileID != "" || len(action.PresentationProfileChanges) != 0 {
				return errors.New("action history contains profile data without story profiles")
			}
		}
		return nil
	}
	if _, ok := presentationProfileByID(story.PresentationProfiles, initialProfileID); !ok {
		return errors.New("initial profile is not defined by the embedded story")
	}
	currentProfileID := initialProfileID
	for _, action := range actions {
		for _, change := range action.PresentationProfileChanges {
			if change.FromProfileID != currentProfileID {
				return fmt.Errorf("action %d profile transition has the wrong source profile", action.ActionNumber)
			}
			found := false
			for _, transition := range story.PresentationProfileTransitions {
				if transition.EventID == change.EventID && transition.ProfileID == change.ToProfileID {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("action %d profile transition is not defined by the embedded story", action.ActionNumber)
			}
			currentProfileID = change.ToProfileID
		}
		if action.PresentationProfileID != currentProfileID {
			return fmt.Errorf("action %d active profile does not match its transition history", action.ActionNumber)
		}
	}
	if activeProfileID != currentProfileID {
		return errors.New("active profile does not match action history")
	}
	return nil
}

func storyFormatSupportsChecks(formatVersion string) bool {
	return storyFormatSupportsFeature(formatVersion, "1.0.0")
}

func storyFormatSupportsProfiles(formatVersion string) bool {
	return storyFormatSupportsFeature(formatVersion, "1.0.0")
}

func storyFormatSupportsScenePerspectives(formatVersion string) bool {
	return storyFormatSupportsFeature(formatVersion, "1.0.0")
}

func storyFormatSupportsAcquisition(formatVersion string) bool {
	return storyFormatSupportsFeature(formatVersion, "1.1.0")
}

func storyFormatSupportsFeature(formatVersion, minimumVersion string) bool {
	return storyFormatVersionSupportedBy(formatVersion) && gameVersionSupportedBy(minimumVersion, formatVersion)
}

func storyFormatVersionSupportedBy(formatVersion string) bool {
	format, formatOK := parseReleaseVersion(formatVersion)
	current, currentOK := parseReleaseVersion(StorylineFormatVersion)
	return formatOK && currentOK && format[0] == current[0] && gameVersionSupportedBy(formatVersion, StorylineFormatVersion)
}

func saveFormatSupportsProfiles(formatVersion string) bool {
	return formatVersion == SaveFormatVersion
}

func storyHasChecks(story Storyline) bool {
	for _, location := range story.Locations {
		for _, entity := range location.Entities {
			for _, itemUse := range entity.ItemUses {
				if itemUse.Check != nil || itemUse.FailureOutcome != "" {
					return true
				}
			}
		}
	}
	return false
}

func storyHasPresentationProfiles(story Storyline) bool {
	if len(story.PresentationProfiles) > 0 || story.DefaultPresentationProfileID != "" ||
		story.AllowPresentationProfileSelection || len(story.PresentationProfileTransitions) > 0 {
		return true
	}
	for _, location := range story.Locations {
		if location.EventID != "" {
			return true
		}
		for _, entity := range location.Entities {
			if entity.PickupEventID != "" {
				return true
			}
			for _, itemUse := range entity.ItemUses {
				if itemUse.EventID != "" {
					return true
				}
			}
		}
	}
	return false
}

func storyHasAcquisitionFeatures(story Storyline) bool {
	if len(story.Events) > 0 {
		return true
	}
	for _, location := range story.Locations {
		for _, entity := range location.Entities {
			if entity.PickupItem != "" || entity.PickupEventID != "" {
				return true
			}
		}
	}
	return false
}

func storyHasScenePerspectives(story Storyline) bool {
	for _, location := range story.Locations {
		if len(location.SpatialRelations) > 0 || len(location.AvailablePerspectives) > 0 {
			return true
		}
	}
	return false
}

func saveHasPresentationProfileHistory(payload savePayload) bool {
	if payload.InitialPresentationProfileID != "" || payload.PresentationProfileID != "" {
		return true
	}
	for _, action := range payload.Actions {
		if action.PresentationProfileID != "" || len(action.PresentationProfileChanges) > 0 {
			return true
		}
	}
	return false
}

func digestSave(data []byte) string {
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func cloneActionsForSave(actions []GameAction) []GameAction {
	cloned := cloneActions(actions)
	for index := range cloned {
		cloned[index].GameID = ""
	}
	return cloned
}

func rejectDuplicateJSON(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := scanJSONValue(decoder); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return errors.New("save contains trailing data")
	}
	return nil
}

func scanJSONValue(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	switch delimiter := token.(type) {
	case json.Delim:
		switch delimiter {
		case '{':
			keys := make(map[string]struct{})
			for decoder.More() {
				key, err := decoder.Token()
				if err != nil {
					return err
				}
				keyString, ok := key.(string)
				if !ok {
					return errors.New("object key is not a string")
				}
				if _, exists := keys[keyString]; exists {
					return fmt.Errorf("duplicate object key %q", keyString)
				}
				keys[keyString] = struct{}{}
				if err := scanJSONValue(decoder); err != nil {
					return err
				}
			}
		case '[':
			for decoder.More() {
				if err := scanJSONValue(decoder); err != nil {
					return err
				}
			}
		default:
			return errors.New("unexpected JSON delimiter")
		}
		if _, err := decoder.Token(); err != nil {
			return err
		}
	}
	return nil
}
