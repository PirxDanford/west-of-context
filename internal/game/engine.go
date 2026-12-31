package game

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

var (
	ErrGameNotFound               = errors.New("game not found")
	ErrInvalidStory               = errors.New("invalid storyline")
	ErrActionNotFound             = errors.New("game action not found")
	ErrHistoryRangeRequired       = errors.New("history range is required unless all is true")
	ErrInvalidHistoryRange        = errors.New("invalid history range")
	ErrGameBusy                   = errors.New("game is processing another state-changing command")
	ErrInvalidGameOptions         = errors.New("invalid game options")
	ErrInvalidCommand             = errors.New("invalid game command")
	ErrInvalidPresentationProfile = errors.New("invalid presentation profile")
)

const MaxAuthorGuidanceBytes = 2 << 10
const MaxSpatialRelationBytes = 128
const MaxScenePerspectiveDescriptionBytes = 2 << 10

//go:embed VERSION
var productVersion string

var CurrentGameVersion = strings.TrimSpace(productVersion)

type ActionStatus string

const (
	ActionApplied  ActionStatus = "applied"
	ActionRejected ActionStatus = "rejected"
)

type Verbosity string

const (
	VerbosityLow    Verbosity = "low"
	VerbosityNormal Verbosity = "normal"
	VerbosityHigh   Verbosity = "high"
)

type GameOptions struct {
	ShowTextAnswer          bool      `json:"show_text_answer"`
	Verbosity               Verbosity `json:"verbosity"`
	WaitForMedia            bool      `json:"wait_for_media"`
	MediaWaitTimeoutSeconds uint32    `json:"media_wait_timeout_seconds"`
}

func DefaultGameOptions() GameOptions {
	return GameOptions{
		ShowTextAnswer: true,
		Verbosity:      VerbosityNormal,
	}
}

type Storyline struct {
	ID                                string                          `json:"id"`
	Version                           string                          `json:"version"`
	Title                             string                          `json:"title"`
	StartLocation                     string                          `json:"start_location"`
	Locations                         map[string]Location             `json:"locations"`
	Inventory                         []string                        `json:"inventory,omitempty"`
	Character                         CharacterSheet                  `json:"character,omitempty"`
	Journal                           []string                        `json:"journal,omitempty"`
	QuestFlags                        map[string]bool                 `json:"quest_flags,omitempty"`
	Events                            map[string]StoryEvent           `json:"events,omitempty"`
	PresentationProfiles              []PresentationProfile           `json:"presentation_profiles,omitempty"`
	DefaultPresentationProfileID      string                          `json:"default_presentation_profile_id,omitempty"`
	AllowPresentationProfileSelection bool                            `json:"allow_presentation_profile_selection,omitempty"`
	PresentationProfileTransitions    []PresentationProfileTransition `json:"presentation_profile_transitions,omitempty"`
	PackageData                       []byte                          `json:"-"`
}

type PresentationProfile struct {
	ID                 string `json:"id"`
	Label              string `json:"label"`
	NarrationIntensity string `json:"narration_intensity,omitempty"`
	VoiceStyle         string `json:"voice_style,omitempty"`
	VisualStyle        string `json:"visual_style,omitempty"`
	AuthorGuidance     string `json:"author_guidance,omitempty"`
}

type PresentationProfileTransition struct {
	EventID   string `json:"event_id"`
	ProfileID string `json:"profile_id"`
}

type StoryEvent struct {
	GrantItems []string `json:"grant_items,omitempty"`
}

type PresentationProfileChange struct {
	EventID       string `json:"event_id"`
	FromProfileID string `json:"from_profile_id,omitempty"`
	ToProfileID   string `json:"to_profile_id"`
}

type Location struct {
	ID                    string              `json:"id"`
	Name                  string              `json:"name"`
	Description           string              `json:"description,omitempty"`
	Exits                 map[string]string   `json:"exits,omitempty"`
	ExitRequirements      map[string][]string `json:"exit_requirements,omitempty"`
	AssetPaths            []string            `json:"asset_paths,omitempty"`
	EventID               string              `json:"event_id,omitempty"`
	Entities              []Entity            `json:"entities,omitempty"`
	SpatialRelations      []SpatialRelation   `json:"spatial_relations,omitempty"`
	AvailablePerspectives []ScenePerspective  `json:"available_perspectives,omitempty"`
	Puzzles               []Puzzle            `json:"puzzles,omitempty"`
}

type SpatialRelation struct {
	SubjectID string `json:"subject_id"`
	Relation  string `json:"relation"`
	ObjectID  string `json:"object_id"`
}

type ScenePerspective struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
}

type Entity struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Visible       bool           `json:"visible"`
	Description   string         `json:"description,omitempty"`
	PickupItem    string         `json:"pickup_item,omitempty"`
	PickupEventID string         `json:"pickup_event_id,omitempty"`
	Dialogue      []DialogueLine `json:"dialogue,omitempty"`
	ItemUses      []ItemUse      `json:"item_uses,omitempty"`
}

type DialogueLine struct {
	Topic    string `json:"topic"`
	Response string `json:"response"`
}

type ItemUse struct {
	Item               string     `json:"item"`
	Outcome            string     `json:"outcome"`
	Check              *CheckSpec `json:"check,omitempty"`
	FailureOutcome     string     `json:"failure_outcome,omitempty"`
	EventID            string     `json:"event_id,omitempty"`
	Consume            bool       `json:"consume,omitempty"`
	JournalFact        string     `json:"journal_fact,omitempty"`
	QuestFlag          string     `json:"quest_flag,omitempty"`
	RequiredQuestFlags []string   `json:"required_quest_flags,omitempty"`
}

type CharacterSheet struct {
	Name       string         `json:"name,omitempty"`
	Attributes map[string]int `json:"attributes,omitempty"`
	Status     []string       `json:"status,omitempty"`
}

type GameSummary struct {
	ID                    string `json:"game_id"`
	GameVersion           string `json:"game_version"`
	StoryID               string `json:"story_id"`
	StoryVersion          string `json:"story_version"`
	StoryTitle            string `json:"story_title"`
	StateRevision         uint64 `json:"state_revision"`
	PresentationProfileID string `json:"presentation_profile_id,omitempty"`
	CreatedAt             string `json:"created_at,omitempty"`
	UpdatedAt             string `json:"updated_at,omitempty"`
}

type GameContext struct {
	GameID                        string                `json:"game_id"`
	GameVersion                   string                `json:"game_version"`
	StoryID                       string                `json:"story_id"`
	StoryVersion                  string                `json:"story_version"`
	StateRevision                 uint64                `json:"state_revision"`
	PresentationProfileID         string                `json:"presentation_profile_id,omitempty"`
	PresentationProfile           *PresentationProfile  `json:"presentation_profile,omitempty"`
	AvailablePresentationProfiles []PresentationProfile `json:"available_presentation_profiles,omitempty"`
	CanSelectPresentationProfile  bool                  `json:"can_select_presentation_profile,omitempty"`
	Location                      LocationContext       `json:"location"`
	DiscoveredMap                 []DiscoveredLocation  `json:"discovered_map"`
	Inventory                     []string              `json:"inventory"`
	Character                     CharacterSheet        `json:"character"`
	Journal                       []string              `json:"journal"`
}

type LocationContext struct {
	ID                    string             `json:"id"`
	Name                  string             `json:"name"`
	Description           string             `json:"description,omitempty"`
	Exits                 []Exit             `json:"exits"`
	Entities              []EntityContext    `json:"entities"`
	SpatialRelations      []SpatialRelation  `json:"spatial_relations,omitempty"`
	AvailablePerspectives []ScenePerspective `json:"available_perspectives,omitempty"`
	Puzzles               []PuzzleView       `json:"puzzles,omitempty"`
}

type EntityContext struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	CanPickUp   bool   `json:"can_pick_up,omitempty"`
}

type Exit struct {
	Direction string `json:"direction"`
	Location  string `json:"location,omitempty"`
	Name      string `json:"name,omitempty"`
}

type DiscoveredLocation struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Exits []Exit `json:"exits"`
}

type ActionResult struct {
	GameID                     string                      `json:"game_id"`
	GameVersion                string                      `json:"game_version"`
	ActionNumber               uint64                      `json:"action_number"`
	StateRevision              uint64                      `json:"state_revision"`
	Status                     ActionStatus                `json:"status"`
	Command                    string                      `json:"command"`
	Outcome                    string                      `json:"outcome"`
	ReasonCode                 string                      `json:"reason_code,omitempty"`
	Reason                     string                      `json:"reason,omitempty"`
	SuggestedCorrection        string                      `json:"suggested_correction,omitempty"`
	Changes                    []string                    `json:"changes,omitempty"`
	Checks                     []CheckResult               `json:"checks,omitempty"`
	PresentationProfileID      string                      `json:"presentation_profile_id,omitempty"`
	PresentationProfileChanges []PresentationProfileChange `json:"presentation_profile_changes,omitempty"`
	Verbosity                  Verbosity                   `json:"verbosity"`
}

type GameAction struct {
	GameID                     string                      `json:"game_id"`
	GameVersion                string                      `json:"game_version"`
	ActionNumber               uint64                      `json:"action_number"`
	StateRevision              uint64                      `json:"state_revision"`
	Status                     ActionStatus                `json:"status"`
	Command                    string                      `json:"command"`
	Outcome                    string                      `json:"outcome"`
	ReasonCode                 string                      `json:"reason_code,omitempty"`
	Reason                     string                      `json:"reason,omitempty"`
	SuggestedCorrection        string                      `json:"suggested_correction,omitempty"`
	Changes                    []string                    `json:"changes,omitempty"`
	Checks                     []CheckResult               `json:"checks,omitempty"`
	PresentationProfileID      string                      `json:"presentation_profile_id,omitempty"`
	PresentationProfileChanges []PresentationProfileChange `json:"presentation_profile_changes,omitempty"`
}

type HistoryQuery struct {
	From *uint64 `json:"from,omitempty"`
	To   *uint64 `json:"to,omitempty"`
	All  bool    `json:"all,omitempty"`
}

type StoryValidationError struct {
	Issues []StoryValidationIssue
}

type StoryValidationIssue struct {
	Path         string `json:"path"`
	Message      string `json:"message"`
	SuggestedFix string `json:"suggested_fix"`
}

func (e *StoryValidationError) Error() string {
	issues := make([]string, 0, len(e.Issues))
	for _, issue := range e.Issues {
		issues = append(issues, fmt.Sprintf("%s: %s Suggested fix: %s", issue.Path, issue.Message, issue.SuggestedFix))
	}
	return fmt.Sprintf("%s: %s", ErrInvalidStory, strings.Join(issues, "; "))
}

func (e *StoryValidationError) Is(target error) bool {
	return target == ErrInvalidStory
}

type Engine struct {
	mu             sync.RWMutex
	gameVersion    string
	games          map[string]*gameInstance
	persistenceDir string
}

type gameInstance struct {
	mu                           sync.RWMutex
	actionMu                     sync.Mutex
	persistMu                    sync.Mutex
	id                           string
	gameVersion                  string
	story                        Storyline
	locationID                   string
	inventory                    []string
	collectedPickups             map[pickupKey]bool
	firedStoryEvents             map[string]bool
	puzzleProgress               map[puzzleKey]PuzzleProgress
	visited                      map[string]bool
	character                    CharacterSheet
	journal                      []string
	questFlags                   map[string]bool
	options                      GameOptions
	stateRevision                uint64
	actions                      []GameAction
	random                       randomStream
	randomEvents                 []RandomEvent
	initialPresentationProfileID string
	presentationProfileID        string
	presentationArtifacts        []PresentationArtifact
	createdAt                    time.Time
	updatedAt                    time.Time
}

type pickupKey struct {
	LocationID string
	EntityID   string
}

func NewEngine(gameVersion string) *Engine {
	return &Engine{
		gameVersion: gameVersion,
		games:       make(map[string]*gameInstance),
	}
}

func (e *Engine) StartGame(source Storyline) (GameSummary, error) {
	return e.StartGameWithPresentationProfile(source, "")
}

func (e *Engine) StartGameWithPresentationProfile(source Storyline, selectedProfileID string) (GameSummary, error) {
	if err := ValidateStory(source); err != nil {
		return GameSummary{}, err
	}
	if err := validateStoryPackage(source); err != nil {
		return GameSummary{}, fmt.Errorf("%w: %v", ErrInvalidStory, err)
	}
	profileID, err := choosePresentationProfile(source, selectedProfileID)
	if err != nil {
		return GameSummary{}, err
	}
	story := cloneStory(source)
	id, err := newGameID()
	if err != nil {
		return GameSummary{}, fmt.Errorf("create game ID: %w", err)
	}
	random, err := newRandomStream()
	if err != nil {
		return GameSummary{}, err
	}
	instance := &gameInstance{
		id:                           id,
		gameVersion:                  e.gameVersion,
		story:                        story,
		locationID:                   story.StartLocation,
		inventory:                    append([]string(nil), story.Inventory...),
		character:                    cloneCharacter(story.Character),
		journal:                      append([]string(nil), story.Journal...),
		questFlags:                   cloneBoolMap(story.QuestFlags),
		options:                      DefaultGameOptions(),
		stateRevision:                1,
		random:                       random,
		collectedPickups:             make(map[pickupKey]bool),
		firedStoryEvents:             make(map[string]bool),
		puzzleProgress:               make(map[puzzleKey]PuzzleProgress),
		visited:                      map[string]bool{story.StartLocation: true},
		initialPresentationProfileID: profileID,
		presentationProfileID:        profileID,
		createdAt:                    time.Now().UTC().Truncate(time.Second),
	}
	instance.updatedAt = instance.createdAt
	if eventID := story.Locations[story.StartLocation].EventID; eventID != "" {
		applyStoryEventEffects(instance, []string{eventID})
	}

	e.mu.Lock()
	e.games[id] = instance
	e.mu.Unlock()
	if err := e.writeGameSave(id); err != nil {
		e.mu.Lock()
		delete(e.games, id)
		e.mu.Unlock()
		return GameSummary{}, err
	}

	return instance.summary(), nil
}

func (e *Engine) ListGames() []GameSummary {
	e.mu.RLock()
	instances := make([]*gameInstance, 0, len(e.games))
	for _, instance := range e.games {
		instances = append(instances, instance)
	}
	e.mu.RUnlock()

	games := make([]GameSummary, 0, len(instances))
	for _, instance := range instances {
		games = append(games, instance.summary())
	}
	// Most recently played first; RFC3339 UTC strings sort chronologically.
	sort.Slice(games, func(i, j int) bool {
		if games[i].UpdatedAt != games[j].UpdatedAt {
			return games[i].UpdatedAt > games[j].UpdatedAt
		}
		return games[i].ID < games[j].ID
	})
	return games
}

func (e *Engine) GetGameContext(gameID string) (GameContext, error) {
	instance, err := e.game(gameID)
	if err != nil {
		return GameContext{}, err
	}

	instance.mu.RLock()
	defer instance.mu.RUnlock()

	location := instance.story.Locations[instance.locationID]
	context := GameContext{
		GameID:                        instance.id,
		GameVersion:                   instance.gameVersion,
		StoryID:                       instance.story.ID,
		StoryVersion:                  instance.story.Version,
		StateRevision:                 instance.stateRevision,
		PresentationProfileID:         instance.presentationProfileID,
		AvailablePresentationProfiles: clonePresentationProfiles(instance.story.PresentationProfiles),
		CanSelectPresentationProfile:  instance.story.AllowPresentationProfileSelection,
		Location: LocationContext{
			ID:                    location.ID,
			Name:                  location.Name,
			Description:           location.Description,
			SpatialRelations:      append([]SpatialRelation(nil), location.SpatialRelations...),
			AvailablePerspectives: append([]ScenePerspective(nil), location.AvailablePerspectives...),
		},
		Inventory: append([]string(nil), instance.inventory...),
		Character: cloneCharacter(instance.character),
		Journal:   append([]string(nil), instance.journal...),
	}
	if activeProfile, ok := presentationProfileByID(instance.story.PresentationProfiles, instance.presentationProfileID); ok {
		profile := activeProfile
		context.PresentationProfile = &profile
	}

	visible := playerVisibleLocation(instance.story, location, instance.collectedPickups, instance.visited)
	context.Location.Exits = visible.Exits
	context.Location.Entities = visible.Entities
	context.DiscoveredMap = discoveredMap(instance.story, instance.visited)
	context.Location.Puzzles = visiblePuzzles(location, instance.puzzleProgress)
	return context, nil
}

func (e *Engine) GetGameActionCount(gameID string) (uint64, error) {
	instance, err := e.game(gameID)
	if err != nil {
		return 0, err
	}
	instance.mu.RLock()
	defer instance.mu.RUnlock()
	return uint64(len(instance.actions)), nil
}

func (e *Engine) GetGameOptions(gameID string) (GameOptions, error) {
	instance, err := e.game(gameID)
	if err != nil {
		return GameOptions{}, err
	}
	instance.mu.RLock()
	defer instance.mu.RUnlock()
	return instance.options, nil
}

func (e *Engine) SetGameOptions(gameID string, options GameOptions) (GameOptions, error) {
	if options.Verbosity != VerbosityLow && options.Verbosity != VerbosityNormal && options.Verbosity != VerbosityHigh {
		return GameOptions{}, fmt.Errorf("%w: verbosity must be low, normal, or high", ErrInvalidGameOptions)
	}
	instance, err := e.game(gameID)
	if err != nil {
		return GameOptions{}, err
	}
	instance.mu.Lock()
	instance.options = options
	updated := instance.options
	instance.mu.Unlock()
	if err := e.persistGame(gameID); err != nil {
		return GameOptions{}, err
	}
	return updated, nil
}

func (e *Engine) Look(gameID string, verbosity Verbosity) (ActionResult, error) {
	return e.runAction(gameID, "look", verbosity, false, func(instance *gameInstance) actionOutcome {
		location := instance.story.Locations[instance.locationID]
		outcome := location.Name
		if location.Description != "" {
			outcome += ": " + location.Description
		}
		if verbosity == VerbosityHigh {
			if len(location.Entities) > 0 {
				visible := make([]string, 0, len(location.Entities))
				for _, entity := range location.Entities {
					if entity.Visible {
						visible = append(visible, entity.Name)
					}
				}
				if len(visible) > 0 {
					outcome += " Visible: " + strings.Join(visible, ", ") + "."
				}
			}
		}
		return actionOutcome{status: ActionApplied, outcome: outcome}
	})
}

func (e *Engine) Move(gameID, direction string, verbosity Verbosity) (ActionResult, error) {
	direction = strings.ToLower(strings.TrimSpace(direction))
	if direction == "" {
		return ActionResult{}, fmt.Errorf("%w: direction is required", ErrInvalidCommand)
	}
	return e.runAction(gameID, "move "+direction, verbosity, true, func(instance *gameInstance) actionOutcome {
		location := instance.story.Locations[instance.locationID]
		targetID, ok := location.Exits[direction]
		if !ok {
			return actionOutcome{
				status:              ActionRejected,
				reasonCode:          "no_exit",
				reason:              fmt.Sprintf("There is no exit to the %s.", direction),
				suggestedCorrection: "Choose a direction listed among the exits in the current scene.",
				outcome:             "You remain in " + location.Name + ".",
			}
		}
		if exitClosed(instance, instance.locationID, direction) {
			return actionOutcome{
				status: ActionRejected, reasonCode: "exit_closed", reason: "The exit is permanently closed.",
				suggestedCorrection: "Choose another available route.", outcome: "The way is closed.",
			}
		}
		if !hasRequiredQuestFlags(instance.questFlags, location.ExitRequirements[direction]) {
			return actionOutcome{
				status:              ActionRejected,
				reasonCode:          "exit_locked",
				reason:              "The exit is locked.",
				suggestedCorrection: "Look for a way to unlock the exit before trying again.",
				outcome:             "The door does not open.",
			}
		}
		instance.locationID = targetID
		instance.visited[targetID] = true
		instance.stateRevision++
		target := instance.story.Locations[targetID]
		var eventIDs []string
		if target.EventID != "" {
			eventIDs = []string{target.EventID}
		}
		return actionOutcome{
			status:   ActionApplied,
			outcome:  "You move to " + target.Name + ".",
			changes:  []string{"location:" + targetID},
			eventIDs: eventIDs,
		}
	})
}

func (e *Engine) Inventory(gameID string, verbosity Verbosity) (ActionResult, error) {
	return e.runAction(gameID, "inventory", verbosity, false, func(instance *gameInstance) actionOutcome {
		if len(instance.inventory) == 0 {
			return actionOutcome{status: ActionApplied, outcome: "Your inventory is empty."}
		}
		return actionOutcome{
			status:  ActionApplied,
			outcome: "You carry: " + strings.Join(instance.inventory, ", ") + ".",
		}
	})
}

func (e *Engine) Interact(gameID, targetID string, verbosity Verbosity) (ActionResult, error) {
	targetID = strings.TrimSpace(targetID)
	if targetID == "" {
		return ActionResult{}, fmt.Errorf("%w: target_id is required", ErrInvalidCommand)
	}
	return e.runAction(gameID, "interact "+targetID, verbosity, false, func(instance *gameInstance) actionOutcome {
		entity, ok := visibleEntity(instance.story.Locations[instance.locationID], targetID)
		if !ok {
			return actionOutcome{status: ActionRejected, reasonCode: "target_not_visible", reason: "That target is not visible here.", suggestedCorrection: "Choose a target visible in the current scene.", outcome: "You cannot interact with that here."}
		}
		outcome := entity.Name
		if entity.Description != "" && verbosity != VerbosityLow {
			outcome += ": " + entity.Description
		}
		return actionOutcome{status: ActionApplied, outcome: outcome}
	})
}

func (e *Engine) TakeItem(gameID, targetID string, verbosity Verbosity) (ActionResult, error) {
	targetID = strings.TrimSpace(targetID)
	if targetID == "" {
		return ActionResult{}, fmt.Errorf("%w: target_id is required", ErrInvalidCommand)
	}
	return e.runAction(gameID, "take_item "+targetID, verbosity, true, func(instance *gameInstance) actionOutcome {
		location := instance.story.Locations[instance.locationID]
		entity, ok := visibleEntity(location, targetID)
		if !ok {
			return actionOutcome{status: ActionRejected, reasonCode: "target_not_visible", reason: "That target is not visible here.", suggestedCorrection: "Choose a visible object in the current scene.", outcome: "You cannot pick that up here."}
		}
		if entity.PickupItem == "" {
			return actionOutcome{status: ActionRejected, reasonCode: "item_not_pickupable", reason: "That object is not available to pick up.", suggestedCorrection: "Choose an object marked as available to pick up in the current scene.", outcome: "You leave it where it is."}
		}
		key := pickupKey{LocationID: location.ID, EntityID: entity.ID}
		if instance.collectedPickups[key] {
			return actionOutcome{status: ActionRejected, reasonCode: "item_already_taken", reason: "That object has already been picked up.", suggestedCorrection: "Check your inventory or choose another available object.", outcome: "You have already taken it."}
		}
		instance.collectedPickups[key] = true
		instance.inventory = append(instance.inventory, entity.PickupItem)
		instance.stateRevision++
		eventIDs := []string(nil)
		if entity.PickupEventID != "" {
			eventIDs = append(eventIDs, entity.PickupEventID)
		}
		return actionOutcome{
			status:   ActionApplied,
			outcome:  "You obtain " + entity.PickupItem + " from " + entity.Name + ".",
			changes:  []string{"inventory:+" + entity.PickupItem},
			eventIDs: eventIDs,
		}
	})
}

func (e *Engine) Talk(gameID, targetID, topic string, verbosity Verbosity) (ActionResult, error) {
	targetID = strings.TrimSpace(targetID)
	topic = strings.TrimSpace(topic)
	if targetID == "" || topic == "" {
		return ActionResult{}, fmt.Errorf("%w: target_id and topic are required", ErrInvalidCommand)
	}
	return e.runAction(gameID, "talk "+targetID+" "+topic, verbosity, false, func(instance *gameInstance) actionOutcome {
		entity, ok := visibleEntity(instance.story.Locations[instance.locationID], targetID)
		if !ok {
			return actionOutcome{status: ActionRejected, reasonCode: "target_not_visible", reason: "That target is not visible here.", suggestedCorrection: "Choose a visible character in the current scene.", outcome: "You cannot talk to that here."}
		}
		for _, line := range entity.Dialogue {
			if strings.EqualFold(strings.TrimSpace(line.Topic), topic) {
				return actionOutcome{status: ActionApplied, outcome: line.Response}
			}
		}
		return actionOutcome{status: ActionRejected, reasonCode: "unknown_topic", reason: "That topic is not available for this character.", suggestedCorrection: "Ask about a topic the player already knows or that the character has mentioned.", outcome: "No answer is available."}
	})
}

func (e *Engine) UseItem(gameID, item, targetID string, verbosity Verbosity) (ActionResult, error) {
	item = strings.TrimSpace(item)
	targetID = strings.TrimSpace(targetID)
	if item == "" || targetID == "" {
		return ActionResult{}, fmt.Errorf("%w: item and target_id are required", ErrInvalidCommand)
	}
	return e.runAction(gameID, "use_item "+item+" on "+targetID, verbosity, true, func(instance *gameInstance) actionOutcome {
		if !contains(instance.inventory, item) {
			return actionOutcome{status: ActionRejected, reasonCode: "item_not_in_inventory", reason: "You do not have that item.", suggestedCorrection: "Check the inventory and choose an item you carry.", outcome: "The item was not used."}
		}
		entity, ok := visibleEntity(instance.story.Locations[instance.locationID], targetID)
		if !ok {
			return actionOutcome{status: ActionRejected, reasonCode: "target_not_visible", reason: "That target is not visible here.", suggestedCorrection: "Choose a target visible in the current scene.", outcome: "The item was not used."}
		}
		var selected *ItemUse
		for index := range entity.ItemUses {
			if entity.ItemUses[index].Item == item {
				selected = &entity.ItemUses[index]
				break
			}
		}
		if selected == nil {
			return actionOutcome{status: ActionRejected, reasonCode: "item_not_usable", reason: "That item cannot be used on this target.", suggestedCorrection: "Try a different carried item or visible target; hidden use rules are not revealed.", outcome: "The item was not used."}
		}
		if !hasRequiredQuestFlags(instance.questFlags, selected.RequiredQuestFlags) {
			return actionOutcome{status: ActionRejected, reasonCode: "puzzle_locked", reason: "This mechanism has not been unlocked.", suggestedCorrection: "Look for another way to unlock the mechanism before using the item again.", outcome: "The mechanism does not respond."}
		}
		var randomEvents []RandomEvent
		if selected.Check != nil {
			_, audit, err := instance.resolveCheck(*selected.Check)
			if err != nil {
				return actionOutcome{status: ActionRejected, reasonCode: "invalid_rule", reason: "This item's check rule is invalid.", suggestedCorrection: "Report this storyline rule error to its author.", outcome: "The item was not used."}
			}
			randomEvents = append(randomEvents, audit)
			if !audit.Result.Passed {
				return actionOutcome{status: ActionApplied, outcome: selected.FailureOutcome, randomEvents: randomEvents}
			}
		}

		changes := make([]string, 0, 2)
		if selected.Consume {
			instance.inventory = removeFirst(instance.inventory, item)
			changes = append(changes, "inventory:-"+item)
		}
		if selected.JournalFact != "" && !contains(instance.journal, selected.JournalFact) {
			instance.journal = append(instance.journal, selected.JournalFact)
			changes = append(changes, "journal:+"+selected.JournalFact)
		}
		if selected.QuestFlag != "" && !instance.questFlags[selected.QuestFlag] {
			instance.questFlags[selected.QuestFlag] = true
			changes = append(changes, "quest_flag_updated")
		}
		if len(changes) > 0 {
			instance.stateRevision++
		}
		var eventIDs []string
		if selected.EventID != "" {
			eventIDs = []string{selected.EventID}
		}
		return actionOutcome{status: ActionApplied, outcome: selected.Outcome, changes: changes, randomEvents: randomEvents, eventIDs: eventIDs}
	})
}

func (e *Engine) ListGameActions(gameID string, query HistoryQuery) ([]GameAction, error) {
	instance, err := e.game(gameID)
	if err != nil {
		return nil, err
	}
	if query.All {
		if query.From != nil || query.To != nil {
			return nil, fmt.Errorf("%w: all cannot be combined with from/to", ErrInvalidHistoryRange)
		}
	} else {
		if query.From == nil || query.To == nil {
			return nil, ErrHistoryRangeRequired
		}
		if *query.From == 0 || *query.To == 0 || *query.From > *query.To {
			return nil, ErrInvalidHistoryRange
		}
	}

	instance.actionMu.Lock()
	defer instance.actionMu.Unlock()

	if query.All {
		return cloneActions(instance.actions), nil
	}
	selected := make([]GameAction, 0)
	for _, action := range instance.actions {
		if action.ActionNumber >= *query.From && action.ActionNumber <= *query.To {
			selected = append(selected, cloneAction(action))
		}
	}
	return selected, nil
}

// ActionScene is the location a game was in after an action was applied.
type ActionScene struct {
	ActionNumber uint64
	Name         string
	Description  string
	Exits        []Exit
	Entities     []EntityContext
}

func playerVisibleLocation(story Storyline, location Location, collected map[pickupKey]bool, visited map[string]bool) ActionScene {
	scene := ActionScene{Name: location.Name, Description: location.Description}
	for direction, targetID := range location.Exits {
		exit := Exit{Direction: direction}
		if visited[targetID] {
			exit.Location, exit.Name = targetID, story.Locations[targetID].Name
		}
		scene.Exits = append(scene.Exits, exit)
	}
	sort.Slice(scene.Exits, func(i, j int) bool { return scene.Exits[i].Direction < scene.Exits[j].Direction })
	for _, entity := range location.Entities {
		if entity.Visible {
			scene.Entities = append(scene.Entities, EntityContext{
				ID: entity.ID, Name: entity.Name, Description: entity.Description,
				CanPickUp: collected != nil && entity.PickupItem != "" && !collected[pickupKey{LocationID: location.ID, EntityID: entity.ID}],
			})
		}
	}
	return scene
}

// InitialScene returns the player-visible starting location for presentation replay.
func (e *Engine) InitialScene(gameID string) (ActionScene, error) {
	instance, err := e.game(gameID)
	if err != nil {
		return ActionScene{}, err
	}
	location := instance.story.Locations[instance.story.StartLocation]
	return playerVisibleLocation(instance.story, location, nil, map[string]bool{location.ID: true}), nil
}

// ListActionScenes reconstructs the player-visible location after every recorded action.
func (e *Engine) ListActionScenes(gameID string) ([]ActionScene, error) {
	instance, err := e.game(gameID)
	if err != nil {
		return nil, err
	}
	instance.actionMu.Lock()
	actions := cloneActions(instance.actions)
	instance.actionMu.Unlock()

	locationID := instance.story.StartLocation
	visited := map[string]bool{locationID: true}
	scenes := make([]ActionScene, 0, len(actions))
	for _, action := range actions {
		locationID = locationAfterAction(instance.story, locationID, action)
		visited[locationID] = true
		location := instance.story.Locations[locationID]
		scene := playerVisibleLocation(instance.story, location, nil, visited)
		scene.ActionNumber = action.ActionNumber
		scenes = append(scenes, scene)
	}
	return scenes, nil
}

func (e *Engine) GetGameAction(gameID string, actionNumber uint64) (GameAction, error) {
	instance, err := e.game(gameID)
	if err != nil {
		return GameAction{}, err
	}

	instance.actionMu.Lock()
	defer instance.actionMu.Unlock()
	if actionNumber == 0 || actionNumber > uint64(len(instance.actions)) {
		return GameAction{}, ErrActionNotFound
	}
	return cloneAction(instance.actions[actionNumber-1]), nil
}

func (e *Engine) runAction(gameID, command string, verbosity Verbosity, changesState bool, resolve func(*gameInstance) actionOutcome) (ActionResult, error) {
	if verbosity != VerbosityLow && verbosity != VerbosityNormal && verbosity != VerbosityHigh {
		return ActionResult{}, fmt.Errorf("%w: verbosity must be low, normal, or high", ErrInvalidGameOptions)
	}
	instance, err := e.game(gameID)
	if err != nil {
		return ActionResult{}, err
	}
	if changesState {
		if !instance.actionMu.TryLock() {
			instance.mu.RLock()
			revision := instance.stateRevision
			instance.mu.RUnlock()
			return ActionResult{
				GameID:              instance.id,
				GameVersion:         instance.gameVersion,
				StateRevision:       revision,
				Status:              ActionRejected,
				Command:             command,
				Outcome:             "This action was not run.",
				ReasonCode:          "game_busy",
				Reason:              "Another game action is still being processed. This action was not run; try again when it finishes.",
				SuggestedCorrection: "Wait for the current action to finish, then retry only if it is still needed.",
				Verbosity:           verbosity,
			}, nil
		}
	} else {
		instance.actionMu.Lock()
	}
	instance.mu.Lock()
	previousRevision := instance.stateRevision
	previousRandom := instance.random
	resolved := resolve(instance)
	if resolved.status == ActionRejected {
		instance.random = previousRandom
		resolved.randomEvents = nil
		resolved.eventIDs = nil
	}
	var profileChanges []PresentationProfileChange
	var storyEventChanges []string
	if resolved.status == ActionApplied {
		storyEventChanges = applyStoryEventEffects(instance, resolved.eventIDs)
		resolved.changes = append(resolved.changes, storyEventChanges...)
		profileChanges = applyPresentationProfileEvents(instance, resolved.eventIDs)
	}
	actionNumber := uint64(len(instance.actions) + 1)
	checks := make([]CheckResult, 0, len(resolved.randomEvents))
	for index := range resolved.randomEvents {
		resolved.randomEvents[index].ActionNumber = actionNumber
		if resolved.randomEvents[index].Disclosure == RollDisclosurePublic {
			checks = append(checks, cloneCheckResult(resolved.randomEvents[index].Result))
		}
	}
	if (len(resolved.randomEvents) > 0 || len(profileChanges) > 0 || len(storyEventChanges) > 0) && instance.stateRevision == previousRevision {
		instance.stateRevision++
	}
	if len(resolved.randomEvents) > 0 {
		instance.randomEvents = append(instance.randomEvents, cloneRandomEvents(resolved.randomEvents)...)
	}
	result := ActionResult{
		GameID:                     instance.id,
		GameVersion:                instance.gameVersion,
		ActionNumber:               actionNumber,
		StateRevision:              instance.stateRevision,
		Status:                     resolved.status,
		Command:                    command,
		Outcome:                    resolved.outcome,
		ReasonCode:                 resolved.reasonCode,
		Reason:                     resolved.reason,
		SuggestedCorrection:        resolved.suggestedCorrection,
		Changes:                    append([]string(nil), resolved.changes...),
		Checks:                     checks,
		PresentationProfileID:      instance.presentationProfileID,
		PresentationProfileChanges: append([]PresentationProfileChange(nil), profileChanges...),
		Verbosity:                  verbosity,
	}
	instance.actions = append(instance.actions, actionFromResult(result))
	if verbosity == VerbosityLow {
		result.Changes = nil
	}
	instance.mu.Unlock()
	instance.actionMu.Unlock()
	if err := e.persistGame(gameID); err != nil {
		return result, &CommittedActionError{ActionNumber: result.ActionNumber, Cause: err}
	}
	return result, nil
}

type actionOutcome struct {
	status              ActionStatus
	outcome             string
	reasonCode          string
	reason              string
	suggestedCorrection string
	changes             []string
	randomEvents        []RandomEvent
	eventIDs            []string
}

func (e *Engine) game(gameID string) (*gameInstance, error) {
	e.mu.RLock()
	instance := e.games[gameID]
	e.mu.RUnlock()
	if instance == nil {
		return nil, ErrGameNotFound
	}
	return instance, nil
}

func (instance *gameInstance) summary() GameSummary {
	instance.mu.RLock()
	defer instance.mu.RUnlock()
	return GameSummary{
		ID:                    instance.id,
		GameVersion:           instance.gameVersion,
		StoryID:               instance.story.ID,
		StoryVersion:          instance.story.Version,
		StoryTitle:            instance.story.Title,
		StateRevision:         instance.stateRevision,
		PresentationProfileID: instance.presentationProfileID,
		CreatedAt:             formatGameTime(instance.createdAt),
		UpdatedAt:             formatGameTime(instance.updatedAt),
	}
}

func formatGameTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

func parseGameTime(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}
	return time.Parse(time.RFC3339, value)
}

func actionFromResult(result ActionResult) GameAction {
	return GameAction{
		GameID:                     result.GameID,
		GameVersion:                result.GameVersion,
		ActionNumber:               result.ActionNumber,
		StateRevision:              result.StateRevision,
		Status:                     result.Status,
		Command:                    result.Command,
		Outcome:                    result.Outcome,
		ReasonCode:                 result.ReasonCode,
		Reason:                     result.Reason,
		SuggestedCorrection:        result.SuggestedCorrection,
		Changes:                    append([]string(nil), result.Changes...),
		Checks:                     cloneCheckResults(result.Checks),
		PresentationProfileID:      result.PresentationProfileID,
		PresentationProfileChanges: append([]PresentationProfileChange(nil), result.PresentationProfileChanges...),
	}
}

func applyPresentationProfileEvents(instance *gameInstance, eventIDs []string) []PresentationProfileChange {
	changes := make([]PresentationProfileChange, 0, len(eventIDs))
	for _, eventID := range eventIDs {
		for _, transition := range instance.story.PresentationProfileTransitions {
			if transition.EventID != eventID || transition.ProfileID == instance.presentationProfileID {
				continue
			}
			changes = append(changes, PresentationProfileChange{
				EventID:       eventID,
				FromProfileID: instance.presentationProfileID,
				ToProfileID:   transition.ProfileID,
			})
			instance.presentationProfileID = transition.ProfileID
			break
		}
	}
	return changes
}

func applyStoryEventEffects(instance *gameInstance, eventIDs []string) []string {
	var changes []string
	for _, eventID := range eventIDs {
		event, exists := instance.story.Events[eventID]
		if !exists || instance.firedStoryEvents[eventID] {
			continue
		}
		instance.firedStoryEvents[eventID] = true
		for _, item := range event.GrantItems {
			instance.inventory = append(instance.inventory, item)
			changes = append(changes, "inventory:+"+item)
		}
	}
	return changes
}

func ValidateStory(story Storyline) error {
	issues := make([]StoryValidationIssue, 0)
	addIssue := func(path, message, suggestedFix string) {
		issues = append(issues, StoryValidationIssue{Path: path, Message: message, SuggestedFix: suggestedFix})
	}
	if strings.TrimSpace(story.ID) == "" {
		addIssue("story.id", "story ID is required", "provide a stable non-empty story ID")
	}
	if strings.TrimSpace(story.Version) == "" {
		addIssue("story.version", "story version is required", "provide the storyline version")
	}
	if strings.TrimSpace(story.Title) == "" {
		addIssue("story.title", "story title is required", "provide a player-facing title")
	}
	if len(story.Locations) == 0 {
		addIssue("story.locations", "story must contain at least one location", "add at least one location")
	}
	if _, ok := story.Locations[story.StartLocation]; !ok {
		addIssue("story.start_location", fmt.Sprintf("location %q does not exist", story.StartLocation), "set this to the ID of an existing location")
	}
	for index, item := range story.Inventory {
		if strings.TrimSpace(item) == "" || strings.TrimSpace(item) != item {
			addIssue(fmt.Sprintf("story.inventory[%d]", index), "inventory item ID is empty or has surrounding whitespace", "provide a non-empty item ID without surrounding whitespace")
		}
	}
	for index, fact := range story.Journal {
		if strings.TrimSpace(fact) == "" {
			addIssue(fmt.Sprintf("story.journal[%d]", index), "journal fact is empty", "remove the empty fact or provide player-known information")
		}
	}
	questFlagNames := make([]string, 0, len(story.QuestFlags))
	for flagName := range story.QuestFlags {
		questFlagNames = append(questFlagNames, flagName)
	}
	sort.Strings(questFlagNames)
	for _, flagName := range questFlagNames {
		if strings.TrimSpace(flagName) == "" || strings.TrimSpace(flagName) != flagName {
			addIssue(fmt.Sprintf("story.quest_flags[%q]", flagName), "quest flag ID is empty or has surrounding whitespace", "provide a stable flag ID without surrounding whitespace")
		}
	}
	locationIDs := make([]string, 0, len(story.Locations))
	for locationID := range story.Locations {
		locationIDs = append(locationIDs, locationID)
	}
	sort.Strings(locationIDs)
	for _, key := range locationIDs {
		location := story.Locations[key]
		path := fmt.Sprintf("story.locations[%q]", key)
		if strings.TrimSpace(location.ID) == "" {
			addIssue(path+".id", "location ID is required", "provide a stable non-empty location ID")
		} else if location.ID != key {
			addIssue(path+".id", fmt.Sprintf("location ID %q does not match its map key %q", location.ID, key), "make the location ID and map key identical")
		}
		if strings.TrimSpace(location.Name) == "" {
			addIssue(path+".name", "location name is required", "provide a player-facing location name")
		}
		directions := make([]string, 0, len(location.Exits))
		for direction := range location.Exits {
			directions = append(directions, direction)
		}
		sort.Strings(directions)
		for _, direction := range directions {
			targetID := location.Exits[direction]
			exitPath := fmt.Sprintf("%s.exits[%q]", path, direction)
			if direction == "" || strings.TrimSpace(direction) != direction || strings.ToLower(direction) != direction {
				addIssue(exitPath, "exit direction must be non-empty, trimmed, and lower-case", "use a canonical lower-case direction such as north or east")
			}
			if _, ok := story.Locations[targetID]; !ok {
				addIssue(exitPath, fmt.Sprintf("exit points to missing location %q", targetID), "set the exit target to an existing location ID")
			}
		}
		requirementDirections := make([]string, 0, len(location.ExitRequirements))
		for direction := range location.ExitRequirements {
			requirementDirections = append(requirementDirections, direction)
		}
		sort.Strings(requirementDirections)
		for _, direction := range requirementDirections {
			requirements := location.ExitRequirements[direction]
			requirementPath := fmt.Sprintf("%s.exit_requirements[%q]", path, direction)
			if _, exists := location.Exits[direction]; !exists {
				addIssue(requirementPath, "exit requirements refer to a missing exit", "add the matching exit or remove these requirements")
			}
			validateRequiredQuestFlags(requirementPath, requirements, story.QuestFlags, addIssue)
		}
		assetPaths := make(map[string]struct{}, len(location.AssetPaths))
		for index, assetPath := range location.AssetPaths {
			assetPathField := fmt.Sprintf("%s.asset_paths[%d]", path, index)
			if strings.TrimSpace(assetPath) == "" || strings.TrimSpace(assetPath) != assetPath || strings.Contains(assetPath, "\\") || strings.HasPrefix(assetPath, "/") || strings.Contains(assetPath, "..") {
				addIssue(assetPathField, "asset path is not a safe relative path", "use an assets/ path without backslashes, traversal, or surrounding whitespace")
			}
			if _, exists := assetPaths[assetPath]; exists {
				addIssue(assetPathField, fmt.Sprintf("asset path %q is duplicated", assetPath), "list each scene asset path once")
			}
			assetPaths[assetPath] = struct{}{}
		}
		entityIDs := make(map[string]struct{}, len(location.Entities))
		visibleEntityIDs := make(map[string]struct{}, len(location.Entities))
		for entityIndex, entity := range location.Entities {
			entityPath := fmt.Sprintf("%s.entities[%d]", path, entityIndex)
			if strings.TrimSpace(entity.ID) == "" || strings.TrimSpace(entity.ID) != entity.ID {
				addIssue(entityPath+".id", "entity ID is empty or has surrounding whitespace", "provide a stable non-empty entity ID without surrounding whitespace")
			} else if _, exists := entityIDs[entity.ID]; exists {
				addIssue(entityPath+".id", fmt.Sprintf("entity ID %q is duplicated in this location", entity.ID), "give each entity in this location a unique ID")
			} else {
				entityIDs[entity.ID] = struct{}{}
				if entity.Visible {
					visibleEntityIDs[entity.ID] = struct{}{}
				}
			}
			if strings.TrimSpace(entity.Name) == "" {
				addIssue(entityPath+".name", "entity name is required", "provide a player-facing entity name")
			}
			if entity.PickupItem != "" {
				if strings.TrimSpace(entity.PickupItem) != entity.PickupItem {
					addIssue(entityPath+".pickup_item", "pickup item ID has surrounding whitespace", "use a stable item ID without surrounding whitespace")
				}
				if !entity.Visible {
					addIssue(entityPath+".pickup_item", "pickup item must belong to a visible entity", "make the entity visible or remove its pickup item")
				}
			}
			if entity.PickupEventID != "" && entity.PickupItem == "" {
				addIssue(entityPath+".pickup_event_id", "pickup event requires a pickup item", "add a pickup item or remove this event ID")
			}
			dialogueTopics := make(map[string]struct{}, len(entity.Dialogue))
			for dialogueIndex, line := range entity.Dialogue {
				dialoguePath := fmt.Sprintf("%s.dialogue[%d]", entityPath, dialogueIndex)
				topic := strings.ToLower(strings.TrimSpace(line.Topic))
				if topic == "" {
					addIssue(dialoguePath+".topic", "dialogue topic is required", "provide a non-empty topic the player can ask about")
				} else if _, exists := dialogueTopics[topic]; exists {
					addIssue(dialoguePath+".topic", fmt.Sprintf("dialogue topic %q is duplicated", line.Topic), "use a unique topic for each dialogue response")
				} else {
					dialogueTopics[topic] = struct{}{}
				}
				if strings.TrimSpace(line.Response) == "" {
					addIssue(dialoguePath+".response", "dialogue response is required", "provide the response for this topic")
				}
			}
			itemUses := make(map[string]struct{}, len(entity.ItemUses))
			for useIndex, itemUse := range entity.ItemUses {
				usePath := fmt.Sprintf("%s.item_uses[%d]", entityPath, useIndex)
				if strings.TrimSpace(itemUse.Item) == "" || strings.TrimSpace(itemUse.Item) != itemUse.Item {
					addIssue(usePath+".item", "item ID is empty or has surrounding whitespace", "use a non-empty inventory item ID without surrounding whitespace")
				} else if _, exists := itemUses[itemUse.Item]; exists {
					addIssue(usePath+".item", fmt.Sprintf("item use for %q is duplicated", itemUse.Item), "keep only one item-use rule per item and target")
				} else {
					itemUses[itemUse.Item] = struct{}{}
				}
				if strings.TrimSpace(itemUse.Outcome) == "" {
					addIssue(usePath+".outcome", "item-use outcome is required", "describe the authoritative result of using this item")
				}
				if itemUse.Check == nil {
					if itemUse.FailureOutcome != "" {
						addIssue(usePath+".failure_outcome", "failure outcome requires a check", "add a valid check or remove failure_outcome")
					}
				} else {
					if strings.TrimSpace(itemUse.FailureOutcome) == "" {
						addIssue(usePath+".failure_outcome", "checked item use requires a failure outcome", "describe the retryable result when the check fails")
					}
					if _, err := validateCheckSpec(*itemUse.Check); err != nil {
						addIssue(usePath+".check", err.Error(), "provide a valid check rule with supported dice, selection, modifiers, target, operator, and disclosure")
					}
				}
				if itemUse.JournalFact != "" && strings.TrimSpace(itemUse.JournalFact) == "" {
					addIssue(usePath+".journal_fact", "journal fact is empty", "omit the fact or provide player-known information")
				}
				if itemUse.QuestFlag != "" && strings.TrimSpace(itemUse.QuestFlag) != itemUse.QuestFlag {
					addIssue(usePath+".quest_flag", "quest flag ID has surrounding whitespace", "use a stable flag ID without surrounding whitespace")
				}
				validateRequiredQuestFlags(usePath+".required_quest_flags", itemUse.RequiredQuestFlags, story.QuestFlags, addIssue)
			}
		}
		spatialRelations := make(map[SpatialRelation]struct{}, len(location.SpatialRelations))
		for relationIndex, relation := range location.SpatialRelations {
			relationPath := fmt.Sprintf("%s.spatial_relations[%d]", path, relationIndex)
			if _, exists := visibleEntityIDs[relation.SubjectID]; !exists {
				addIssue(relationPath+".subject_id", fmt.Sprintf("spatial relation refers to non-visible entity %q", relation.SubjectID), "use an entity visible in this location")
			}
			if strings.TrimSpace(relation.Relation) == "" || strings.TrimSpace(relation.Relation) != relation.Relation || !utf8.ValidString(relation.Relation) || len(relation.Relation) > MaxSpatialRelationBytes {
				addIssue(relationPath+".relation", "spatial relation label must be trimmed UTF-8 text of at most 128 bytes", "provide a short authored relation label")
			}
			if _, exists := visibleEntityIDs[relation.ObjectID]; !exists {
				addIssue(relationPath+".object_id", fmt.Sprintf("spatial relation refers to non-visible entity %q", relation.ObjectID), "use an entity visible in this location")
			}
			if relation.SubjectID == relation.ObjectID {
				addIssue(relationPath, "spatial relation cannot refer to the same entity twice", "choose two different visible entities")
			}
			if _, exists := spatialRelations[relation]; exists {
				addIssue(relationPath, "spatial relation is duplicated", "list each relation once")
			}
			spatialRelations[relation] = struct{}{}
		}
		perspectiveIDs := make(map[string]struct{}, len(location.AvailablePerspectives))
		for perspectiveIndex, perspective := range location.AvailablePerspectives {
			perspectivePath := fmt.Sprintf("%s.available_perspectives[%d]", path, perspectiveIndex)
			if strings.TrimSpace(perspective.ID) == "" || strings.TrimSpace(perspective.ID) != perspective.ID || len(perspective.ID) > 64 {
				addIssue(perspectivePath+".id", "perspective ID must be non-empty, trimmed, and at most 64 bytes", "provide a stable perspective ID")
			} else if _, exists := perspectiveIDs[perspective.ID]; exists {
				addIssue(perspectivePath+".id", fmt.Sprintf("perspective ID %q is duplicated in this location", perspective.ID), "give each available perspective a unique ID")
			} else {
				perspectiveIDs[perspective.ID] = struct{}{}
			}
			if strings.TrimSpace(perspective.Label) == "" || strings.TrimSpace(perspective.Label) != perspective.Label || !utf8.ValidString(perspective.Label) {
				addIssue(perspectivePath+".label", "perspective label is required, trimmed, and valid UTF-8", "provide a player-facing label")
			}
			if !utf8.ValidString(perspective.Description) || len(perspective.Description) > MaxScenePerspectiveDescriptionBytes {
				addIssue(perspectivePath+".description", "perspective description must be valid UTF-8 of at most 2 KiB", "shorten the description to 2 KiB or less")
			}
		}
	}
	validatePuzzles(story, addIssue)
	validatePresentationProfiles(story, addIssue)
	if len(issues) > 0 {
		return &StoryValidationError{Issues: issues}
	}
	return nil
}

func validatePresentationProfiles(story Storyline, addIssue func(string, string, string)) {
	profileIDs := make(map[string]struct{}, len(story.PresentationProfiles))
	for index, profile := range story.PresentationProfiles {
		path := fmt.Sprintf("story.presentation_profiles[%d]", index)
		if strings.TrimSpace(profile.ID) == "" || strings.TrimSpace(profile.ID) != profile.ID || len(profile.ID) > 64 {
			addIssue(path+".id", "profile ID must be non-empty, trimmed, and at most 64 bytes", "provide a stable profile ID")
		} else if _, exists := profileIDs[profile.ID]; exists {
			addIssue(path+".id", fmt.Sprintf("profile ID %q is duplicated", profile.ID), "give each presentation profile a unique ID")
		} else {
			profileIDs[profile.ID] = struct{}{}
		}
		if strings.TrimSpace(profile.Label) == "" || strings.TrimSpace(profile.Label) != profile.Label {
			addIssue(path+".label", "profile label is required and must be trimmed", "provide a player-facing label")
		}
		for field, value := range map[string]string{
			"narration_intensity": profile.NarrationIntensity,
			"voice_style":         profile.VoiceStyle,
			"visual_style":        profile.VisualStyle,
		} {
			if value != "" && (strings.TrimSpace(value) != value || !utf8.ValidString(value) || len(value) > 128) {
				addIssue(path+"."+field, "profile value must be trimmed UTF-8 text of at most 128 bytes", "use a short story-defined value")
			}
		}
		if len(profile.AuthorGuidance) > MaxAuthorGuidanceBytes || !utf8.ValidString(profile.AuthorGuidance) {
			addIssue(path+".author_guidance", "author guidance must be valid UTF-8 of at most 2 KiB", "shorten the guidance to 2 KiB or less")
		}
		if profile.NarrationIntensity == "" && profile.VoiceStyle == "" && profile.VisualStyle == "" && profile.AuthorGuidance == "" {
			addIssue(path, "presentation profile has no settings", "set at least one standard style field or author_guidance")
		}
	}

	if len(story.PresentationProfiles) == 0 {
		if story.DefaultPresentationProfileID != "" || story.AllowPresentationProfileSelection || len(story.PresentationProfileTransitions) > 0 {
			addIssue("story.presentation_profiles", "profile settings require at least one presentation profile", "add profiles or remove the selection and transition settings")
		}
	} else if _, exists := profileIDs[story.DefaultPresentationProfileID]; !exists {
		addIssue("story.default_presentation_profile_id", "default profile is not defined", "set this to an ID in presentation_profiles")
	}

	eventIDs := make(map[string]string)
	addEventID := func(path, eventID string) {
		if eventID == "" {
			return
		}
		if strings.TrimSpace(eventID) != eventID || len(eventID) > 128 {
			addIssue(path, "story event ID must be trimmed and at most 128 bytes", "provide a stable story event ID")
			return
		}
		if previous, exists := eventIDs[eventID]; exists {
			addIssue(path, fmt.Sprintf("story event ID %q is also used at %s", eventID, previous), "give each profile-triggering story event a unique ID")
			return
		}
		eventIDs[eventID] = path
	}
	locationIDs := make([]string, 0, len(story.Locations))
	for locationID := range story.Locations {
		locationIDs = append(locationIDs, locationID)
	}
	sort.Strings(locationIDs)
	for _, locationID := range locationIDs {
		location := story.Locations[locationID]
		addEventID(fmt.Sprintf("story.locations[%q].event_id", locationID), location.EventID)
		for entityIndex, entity := range location.Entities {
			addEventID(fmt.Sprintf("story.locations[%q].entities[%d].pickup_event_id", locationID, entityIndex), entity.PickupEventID)
			for useIndex, itemUse := range entity.ItemUses {
				addEventID(fmt.Sprintf("story.locations[%q].entities[%d].item_uses[%d].event_id", locationID, entityIndex, useIndex), itemUse.EventID)
			}
		}
		for puzzleIndex, puzzle := range location.Puzzles {
			addEventID(fmt.Sprintf("story.locations[%q].puzzles[%d].event_id", locationID, puzzleIndex), puzzle.EventID)
		}
	}
	storyEventIDs := make([]string, 0, len(story.Events))
	for eventID := range story.Events {
		storyEventIDs = append(storyEventIDs, eventID)
	}
	sort.Strings(storyEventIDs)
	for _, eventID := range storyEventIDs {
		event := story.Events[eventID]
		path := fmt.Sprintf("story.events[%q]", eventID)
		if strings.TrimSpace(eventID) == "" || strings.TrimSpace(eventID) != eventID || len(eventID) > 128 {
			addIssue(path, "event ID must be non-empty, trimmed, and at most 128 bytes", "use the stable event ID from a location, pickup, or item-use trigger")
		}
		if _, exists := eventIDs[eventID]; !exists {
			addIssue(path, "event effect has no matching event trigger", "add this event ID to a location, pickup, or item-use rule")
		}
		if len(event.GrantItems) == 0 {
			addIssue(path+".grant_items", "event must grant at least one item", "add one or more item IDs to grant")
		}
		for itemIndex, item := range event.GrantItems {
			if strings.TrimSpace(item) == "" || strings.TrimSpace(item) != item {
				addIssue(fmt.Sprintf("%s.grant_items[%d]", path, itemIndex), "item ID is empty or has surrounding whitespace", "provide a non-empty item ID without surrounding whitespace")
			}
		}
	}
	transitionEvents := make(map[string]struct{}, len(story.PresentationProfileTransitions))
	for index, transition := range story.PresentationProfileTransitions {
		path := fmt.Sprintf("story.presentation_profile_transitions[%d]", index)
		if _, exists := eventIDs[transition.EventID]; !exists {
			addIssue(path+".event_id", fmt.Sprintf("profile transition refers to unknown event %q", transition.EventID), "use an event_id declared on a location, pickup, or item-use rule")
		}
		if _, exists := transitionEvents[transition.EventID]; exists {
			addIssue(path+".event_id", fmt.Sprintf("profile transition for event %q is duplicated", transition.EventID), "define at most one profile transition per event")
		}
		transitionEvents[transition.EventID] = struct{}{}
		if _, exists := profileIDs[transition.ProfileID]; !exists {
			addIssue(path+".profile_id", fmt.Sprintf("transition target profile %q is not defined", transition.ProfileID), "use an ID in presentation_profiles")
		}
	}
}

func choosePresentationProfile(story Storyline, selectedProfileID string) (string, error) {
	if len(story.PresentationProfiles) == 0 {
		if selectedProfileID != "" {
			return "", fmt.Errorf("%w: this story has no presentation profiles", ErrInvalidPresentationProfile)
		}
		return "", nil
	}
	profileID := story.DefaultPresentationProfileID
	if selectedProfileID != "" {
		if !story.AllowPresentationProfileSelection && selectedProfileID != story.DefaultPresentationProfileID {
			return "", fmt.Errorf("%w: the story fixes its presentation profile", ErrInvalidPresentationProfile)
		}
		profileID = selectedProfileID
	}
	if _, exists := presentationProfileByID(story.PresentationProfiles, profileID); !exists {
		return "", fmt.Errorf("%w: profile %q is not available in this story", ErrInvalidPresentationProfile, profileID)
	}
	return profileID, nil
}

func presentationProfileByID(profiles []PresentationProfile, id string) (PresentationProfile, bool) {
	for _, profile := range profiles {
		if profile.ID == id {
			return profile, true
		}
	}
	return PresentationProfile{}, false
}

func clonePresentationProfiles(profiles []PresentationProfile) []PresentationProfile {
	return append([]PresentationProfile(nil), profiles...)
}

func cloneStory(source Storyline) Storyline {
	copy := source
	copy.PackageData = append([]byte(nil), source.PackageData...)
	copy.Inventory = append([]string(nil), source.Inventory...)
	copy.Journal = append([]string(nil), source.Journal...)
	copy.QuestFlags = cloneBoolMap(source.QuestFlags)
	copy.Events = make(map[string]StoryEvent, len(source.Events))
	for eventID, event := range source.Events {
		event.GrantItems = append([]string(nil), event.GrantItems...)
		copy.Events[eventID] = event
	}
	copy.Character = cloneCharacter(source.Character)
	copy.Locations = make(map[string]Location, len(source.Locations))
	for key, sourceLocation := range source.Locations {
		location := sourceLocation
		location.Exits = make(map[string]string, len(sourceLocation.Exits))
		for direction, targetID := range sourceLocation.Exits {
			location.Exits[direction] = targetID
		}
		location.ExitRequirements = make(map[string][]string, len(sourceLocation.ExitRequirements))
		for direction, requirements := range sourceLocation.ExitRequirements {
			location.ExitRequirements[direction] = append([]string(nil), requirements...)
		}
		location.AssetPaths = append([]string(nil), sourceLocation.AssetPaths...)
		location.SpatialRelations = append([]SpatialRelation(nil), sourceLocation.SpatialRelations...)
		location.AvailablePerspectives = append([]ScenePerspective(nil), sourceLocation.AvailablePerspectives...)
		location.Puzzles = clonePuzzles(sourceLocation.Puzzles)
		location.Entities = append([]Entity(nil), sourceLocation.Entities...)
		for index := range location.Entities {
			location.Entities[index].Dialogue = append([]DialogueLine(nil), sourceLocation.Entities[index].Dialogue...)
			location.Entities[index].ItemUses = append([]ItemUse(nil), sourceLocation.Entities[index].ItemUses...)
			for useIndex := range location.Entities[index].ItemUses {
				use := &location.Entities[index].ItemUses[useIndex]
				use.RequiredQuestFlags = append([]string(nil), sourceLocation.Entities[index].ItemUses[useIndex].RequiredQuestFlags...)
				if sourceCheck := sourceLocation.Entities[index].ItemUses[useIndex].Check; sourceCheck != nil {
					check := *sourceCheck
					check.DiceSides = append([]uint32(nil), sourceCheck.DiceSides...)
					check.Modifiers = append([]RuleModifier(nil), sourceCheck.Modifiers...)
					use.Check = &check
				}
			}
		}
		copy.Locations[key] = location
	}
	return copy
}

func validateRequiredQuestFlags(path string, requirements []string, declared map[string]bool, addIssue func(string, string, string)) {
	seen := make(map[string]struct{}, len(requirements))
	for index, flag := range requirements {
		flagPath := fmt.Sprintf("%s[%d]", path, index)
		if strings.TrimSpace(flag) == "" || strings.TrimSpace(flag) != flag {
			addIssue(flagPath, "quest flag ID is empty or has surrounding whitespace", "use a declared quest flag ID without surrounding whitespace")
			continue
		}
		if _, exists := seen[flag]; exists {
			addIssue(flagPath, fmt.Sprintf("quest flag %q is required more than once", flag), "list each required quest flag once")
			continue
		}
		seen[flag] = struct{}{}
		if _, exists := declared[flag]; !exists {
			addIssue(flagPath, fmt.Sprintf("quest flag %q is not declared", flag), "declare the flag in story.quest_flags")
		}
	}
}

func hasRequiredQuestFlags(flags map[string]bool, requirements []string) bool {
	for _, flag := range requirements {
		if !flags[flag] {
			return false
		}
	}
	return true
}

func visibleEntity(location Location, targetID string) (*Entity, bool) {
	for index := range location.Entities {
		if location.Entities[index].ID == targetID && location.Entities[index].Visible {
			return &location.Entities[index], true
		}
	}
	return nil, false
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func removeFirst(values []string, target string) []string {
	for index, value := range values {
		if value == target {
			return append(values[:index], values[index+1:]...)
		}
	}
	return values
}

func cloneAction(action GameAction) GameAction {
	action.Changes = append([]string(nil), action.Changes...)
	action.Checks = cloneCheckResults(action.Checks)
	return action
}

func cloneCheckResults(results []CheckResult) []CheckResult {
	cloned := make([]CheckResult, len(results))
	for index, result := range results {
		cloned[index] = cloneCheckResult(result)
	}
	return cloned
}

func cloneActions(actions []GameAction) []GameAction {
	copy := make([]GameAction, len(actions))
	for i, action := range actions {
		copy[i] = cloneAction(action)
	}
	return copy
}

func newGameID() (string, error) {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	bytes[6] = (bytes[6] & 0x0f) | 0x40
	bytes[8] = (bytes[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(bytes)
	return encoded[:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:], nil
}

func cloneCharacter(source CharacterSheet) CharacterSheet {
	copy := source
	copy.Status = append([]string(nil), source.Status...)
	if source.Attributes != nil {
		copy.Attributes = make(map[string]int, len(source.Attributes))
		for name, value := range source.Attributes {
			copy.Attributes[name] = value
		}
	}
	return copy
}

func cloneBoolMap(source map[string]bool) map[string]bool {
	copy := make(map[string]bool, len(source))
	for key, value := range source {
		copy[key] = value
	}
	return copy
}
