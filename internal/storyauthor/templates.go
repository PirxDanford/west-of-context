package storyauthor

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/PirxDanford/west-of-context/internal/game"
	"github.com/PirxDanford/west-of-context/internal/storylib"
)

type Template string

const (
	TemplateEmpty       Template = "empty"
	TemplateBranching   Template = "branching"
	TemplateExploration Template = "exploration"
	TemplateQuest       Template = "quest"
	TemplateItemsChecks Template = "items_checks"
)

type TemplateInfo struct {
	ID          Template `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
}

func Templates() []TemplateInfo {
	return []TemplateInfo{
		{ID: TemplateEmpty, Name: "Empty story", Description: "Start with one blank scene and build your story."},
		{ID: TemplateBranching, Name: "Branching story", Description: "Start with a scene that offers two different paths."},
		{ID: TemplateExploration, Name: "Exploration story", Description: "Start with several connected places to explore."},
		{ID: TemplateQuest, Name: "Quest story", Description: "Start with a locked path and a simple quest objective."},
		{ID: TemplateItemsChecks, Name: "Items and checks", Description: "Start with an item and a skill check."},
	}
}

func NewPackageDocument(template Template, gameVersion string) (storylib.PackageDocument, error) {
	storyID, err := newStoryID()
	if err != nil {
		return storylib.PackageDocument{}, fmt.Errorf("create story ID: %w", err)
	}
	title := "Untitled Story"
	story := game.Storyline{
		ID:            storyID,
		Version:       "1.0.0",
		Title:         title,
		StartLocation: "start",
		Locations: map[string]game.Location{
			"start": {ID: "start", Name: "First Scene"},
		},
	}
	switch template {
	case TemplateEmpty:
	case TemplateBranching:
		story.Title = "Branching Story"
		story.Locations = map[string]game.Location{
			"start": {
				ID: "start", Name: "The Crossroads", Description: "Two paths lead away from this quiet crossroads.",
				Exits: map[string]string{"east": "east_path", "west": "west_path"},
			},
			"east_path": {ID: "east_path", Name: "The Eastern Path", Description: "A narrow path winds toward the rising sun."},
			"west_path": {ID: "west_path", Name: "The Western Path", Description: "A broad path leads into the evening light."},
		}
	case TemplateExploration:
		story.Title = "Exploration Story"
		story.Locations = map[string]game.Location{
			"start": {
				ID: "start", Name: "The Landing", Description: "A small landing connects three places worth exploring.",
				Exits: map[string]string{"east": "garden", "north": "tower", "west": "shore"},
			},
			"garden": {ID: "garden", Name: "The Garden", Description: "An overgrown garden surrounds a dry fountain.", Exits: map[string]string{"west": "start"}},
			"tower":  {ID: "tower", Name: "The Tower", Description: "The tower's upper window looks over the whole island.", Exits: map[string]string{"south": "start"}},
			"shore":  {ID: "shore", Name: "The Shore", Description: "A line of smooth stones marks the water's edge.", Exits: map[string]string{"east": "start"}},
		}
	case TemplateQuest:
		story.Title = "Quest Story"
		story.StartLocation = "courtyard"
		story.Inventory = []string{"iron_key"}
		story.QuestFlags = map[string]bool{"gate_unlocked": false}
		story.Locations = map[string]game.Location{
			"courtyard": {
				ID: "courtyard", Name: "The Courtyard", Description: "An iron gate blocks the way north. A workshop stands to the west.",
				Exits:            map[string]string{"north": "garden", "west": "workshop"},
				ExitRequirements: map[string][]string{"north": {"gate_unlocked"}},
				Entities: []game.Entity{{
					ID: "iron_gate", Name: "The Iron Gate", Visible: true,
					Description: "The gate has a lock that looks like it might take an iron key.",
					ItemUses:    []game.ItemUse{{Item: "iron_key", Outcome: "The key turns. The gate swings open.", QuestFlag: "gate_unlocked"}},
				}},
			},
			"workshop": {ID: "workshop", Name: "The Workshop", Description: "A workbench sits beneath a dusty window.", Exits: map[string]string{"east": "courtyard"}},
			"garden":   {ID: "garden", Name: "The Garden", Description: "Beyond the gate, flowers grow between the old stones.", Exits: map[string]string{"south": "courtyard"}},
		}
	case TemplateItemsChecks:
		story.Title = "Items and Checks Story"
		story.Inventory = []string{"brass_token"}
		story.Character = game.CharacterSheet{Name: "Traveler", Attributes: map[string]int{"craft": 2}}
		story.QuestFlags = map[string]bool{"door_open": false}
		story.Locations = map[string]game.Location{
			"start": {
				ID: "start", Name: "The Sealed Door", Description: "A sealed door has a narrow slot shaped like a brass token.",
				Exits:            map[string]string{"north": "beyond"},
				ExitRequirements: map[string][]string{"north": {"door_open"}},
				Entities: []game.Entity{{
					ID: "sealed_door", Name: "The Sealed Door", Visible: true,
					Description: "The lock is stiff. A careful hand may be able to turn it.",
					ItemUses: []game.ItemUse{{
						Item: "brass_token", Outcome: "The token turns in the lock, and the door opens.", QuestFlag: "door_open",
						FailureOutcome: "The token slips before the lock turns. You can try again.",
						Check: &game.CheckSpec{
							RuleID: "turn_sealed_door", DiceSides: []uint32{20},
							Selection: game.RollSelectionHighest,
							Modifiers: []game.RuleModifier{{Source: "craft", Value: 2}},
							Target:    12, Operator: game.CheckGreaterThanOrEqual,
							Disclosure: game.RollDisclosurePublic,
						},
					}},
				}},
			},
			"beyond": {ID: "beyond", Name: "Beyond the Door", Description: "A sunlit path continues beyond the doorway.", Exits: map[string]string{"south": "start"}},
		}
	default:
		return storylib.PackageDocument{}, fmt.Errorf("unknown story starter %q", template)
	}
	story.Title = map[Template]string{
		TemplateEmpty:       title,
		TemplateBranching:   "Branching Story",
		TemplateExploration: "Exploration Story",
		TemplateQuest:       "Quest Story",
		TemplateItemsChecks: "Items and Checks Story",
	}[template]
	manifest := storylib.Manifest{
		FormatVersion:      storylib.PackageFormatVersion,
		StoryFormatVersion: game.StorylineFormatVersion,
		StoryID:            storyID,
		StoryVersion:       story.Version,
		Title:              story.Title,
		Language:           "en",
		MinimumGameVersion: gameVersion,
	}
	return storylib.PackageDocument{Manifest: manifest, Story: story}, nil
}

func SetTitle(document *storylib.PackageDocument, title string) {
	document.Manifest.Title = title
	document.Story.Title = title
}

func SetVersion(document *storylib.PackageDocument, version string) {
	document.Manifest.StoryVersion = version
	document.Story.Version = version
}

func newStoryID() (string, error) {
	value := make([]byte, 16)
	if _, err := rand.Read(value); err != nil {
		return "", errors.New("secure random source unavailable")
	}
	value[6] = (value[6] & 0x0f) | 0x40
	value[8] = (value[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(value)
	return encoded[:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:], nil
}
