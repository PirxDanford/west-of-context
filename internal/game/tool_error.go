package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

type ToolError struct {
	Reason              string `json:"reason"`
	SuggestedCorrection string `json:"suggested_correction,omitempty"`
	cause               error
}

type CommittedActionError struct {
	ActionNumber uint64
	Cause        error
}

func (e *CommittedActionError) Error() string {
	return fmt.Sprintf("action %d committed in memory but its snapshot could not be persisted: %v", e.ActionNumber, e.Cause)
}

func (e *CommittedActionError) Unwrap() error {
	return e.Cause
}

func (e *ToolError) Error() string {
	data, err := json.Marshal(struct {
		Reason              string `json:"reason"`
		SuggestedCorrection string `json:"suggested_correction,omitempty"`
	}{
		Reason:              e.Reason,
		SuggestedCorrection: e.SuggestedCorrection,
	})
	if err != nil {
		return `{"reason":"The request could not be completed."}`
	}
	return string(data)
}

func (e *ToolError) Unwrap() error {
	return e.cause
}

func AsToolError(err error) error {
	if err == nil {
		return nil
	}
	var existing *ToolError
	if errors.As(err, &existing) {
		return err
	}

	toolError := &ToolError{Reason: "The request could not be completed.", cause: err}
	switch {
	case committedActionError(err, toolError):
		return toolError
	case presentationArtifactPersistError(err, toolError):
		return toolError
	case errors.Is(err, ErrPresentationArtifactLimit):
		toolError.Reason = "The presentation recording has reached its storage limit."
		toolError.SuggestedCorrection = "Remove old presentation artifacts or reduce the number or size of media uploads."
	case errors.Is(err, ErrPresentationArtifactNotFound):
		toolError.Reason = "No saved presentation artifact exists with that sequence number."
		toolError.SuggestedCorrection = "List the game's saved media and use an existing sequence number."
	case errors.Is(err, ErrGameNotFound):
		toolError.Reason = "No game exists with that game_id."
		toolError.SuggestedCorrection = "Use list_games to find a game_id, or start a new game."
	case errors.Is(err, ErrActionNotFound):
		toolError.Reason = "No game action exists with that action_number."
		toolError.SuggestedCorrection = "List the game's actions and use an existing action_number."
	case errors.Is(err, ErrHistoryRangeRequired):
		toolError.Reason = "An action-history range is required unless all is true."
		toolError.SuggestedCorrection = "Provide both from and to, or set all=true."
	case errors.Is(err, ErrInvalidHistoryRange):
		toolError.Reason = "The action-history range is invalid."
		toolError.SuggestedCorrection = "Use positive action numbers with from <= to; do not combine all=true with from/to."
	case errors.Is(err, ErrInvalidGameOptions):
		toolError.Reason = "The game options are invalid."
		toolError.SuggestedCorrection = "Set verbosity to low, normal, or high."
	case errors.Is(err, ErrInvalidPresentationProfile):
		toolError.Reason = "The presentation profile is not available for this story."
		toolError.SuggestedCorrection = "Choose a presentation_profile_id listed in get_game_context for this story."
	case errors.Is(err, ErrInvalidCommand):
		toolError.Reason = err.Error()
		message := strings.ToLower(err.Error())
		switch {
		case strings.Contains(message, "direction is required"):
			toolError.SuggestedCorrection = "Provide a direction such as north, south, east, or west."
		case strings.Contains(message, "target_id and topic are required"):
			toolError.SuggestedCorrection = "Provide both a visible target_id and a topic."
		case strings.Contains(message, "target_id is required"):
			toolError.SuggestedCorrection = "Provide a target_id for an entity visible in the current scene."
		case strings.Contains(message, "item and target_id are required"):
			toolError.SuggestedCorrection = "Provide an inventory item and a visible target_id."
		default:
			toolError.SuggestedCorrection = "Provide all required structured command arguments."
		}
	case errors.Is(err, ErrSaveCorrupt):
		toolError.Reason = "The save is invalid or damaged."
		toolError.SuggestedCorrection = "Use a valid save or an unmodified backup."
	case errors.Is(err, ErrSaveIncompatible):
		toolError.Reason = "The save format or game version is not supported here."
		toolError.SuggestedCorrection = "Use a compatible game version or an explicit save converter."
	case errors.Is(err, os.ErrNotExist):
		toolError.Reason = "The requested local item was not found."
		toolError.SuggestedCorrection = "Refresh the relevant game or storyline list and select an available item."
	default:
		var validationError *StoryValidationError
		if errors.As(err, &validationError) {
			toolError.Reason = "The storyline data is invalid."
			corrections := make([]string, 0, len(validationError.Issues))
			for _, issue := range validationError.Issues {
				if issue.SuggestedFix != "" {
					corrections = append(corrections, issue.SuggestedFix)
				}
			}
			toolError.SuggestedCorrection = strings.Join(corrections, "; ")
		} else {
			var pathError *os.PathError
			if errors.As(err, &pathError) {
				toolError.Reason = "The game could not access required local data."
				toolError.SuggestedCorrection = "Check that local storage is available and accessible."
			} else {
				toolError.Reason = err.Error()
				message := strings.ToLower(err.Error())
				switch {
				case strings.Contains(message, "invalid resource uri"):
					toolError.Reason = "The resource URI is invalid."
					toolError.SuggestedCorrection = "Use a game resource URI such as woc://game/{game_id}/scene."
				case strings.Contains(message, "resource not found"):
					toolError.Reason = "The requested game resource was not found."
					toolError.SuggestedCorrection = "Check the game_id and resource name; supported resources include scene, inventory, character, and journal."
				case strings.Contains(message, "storyline") && strings.Contains(message, "not installed"):
					toolError.SuggestedCorrection = "Use list_storylines to choose an installed story."
				case strings.Contains(message, "story id must be a lowercase uuid v4"):
					toolError.SuggestedCorrection = "Use a lowercase UUID version 4 story_id."
				case strings.Contains(message, "decode save"):
					toolError.SuggestedCorrection = "Pass the save_base64 value returned by save_game without editing it."
				case strings.Contains(message, "state revision"):
					toolError.SuggestedCorrection = "Refresh get_game_context and retry with its current state_revision."
				case strings.Contains(message, "volume must be between"):
					toolError.SuggestedCorrection = "Set volume to a value between 0 and 1."
				case strings.Contains(message, "unsupported mime type") && strings.Contains(message, "audio/"):
					toolError.SuggestedCorrection = "Use audio/wav, audio/ogg, or audio/mpeg."
				case strings.Contains(message, "unsupported mime type") && strings.Contains(message, "image/"):
					toolError.SuggestedCorrection = "Use image/png or image/jpeg."
				case strings.Contains(message, "decode base64 audio"):
					toolError.SuggestedCorrection = "Provide valid standard base64-encoded audio data."
				case strings.Contains(message, "decode base64 image"):
					toolError.SuggestedCorrection = "Provide valid standard base64-encoded PNG or JPEG data."
				case strings.Contains(message, "audio size"):
					toolError.SuggestedCorrection = "Use a supported audio file within the maximum upload size."
				case strings.Contains(message, "image size") || strings.Contains(message, "image dimensions"):
					toolError.SuggestedCorrection = "Use a PNG or JPEG within the supported byte and dimension limits."
				case strings.Contains(message, "image data does not match mime type"):
					toolError.SuggestedCorrection = "Set mime_type to match the image's actual encoding."
				case strings.Contains(message, "svg"):
					toolError.SuggestedCorrection = "Provide non-empty, valid SVG with finite positive dimensions within the supported size limit."
				case strings.Contains(message, "base64"):
					toolError.SuggestedCorrection = "Provide valid standard base64 data."
				}
			}
		}
	}
	return toolError
}

func committedActionError(err error, toolError *ToolError) bool {
	var committed *CommittedActionError
	if !errors.As(err, &committed) {
		return false
	}
	toolError.Reason = fmt.Sprintf("Action %d committed in memory, but saving it failed.", committed.ActionNumber)
	toolError.SuggestedCorrection = "Refresh game context and action history before retrying; do not repeat the action blindly."
	return true
}

func presentationArtifactPersistError(err error, toolError *ToolError) bool {
	var persistError *PresentationArtifactPersistError
	if !errors.As(err, &persistError) {
		return false
	}
	toolError.Reason = fmt.Sprintf("Presentation artifact %d was accepted in memory but its save could not be persisted.", persistError.Sequence)
	toolError.SuggestedCorrection = "List saved media before retrying; if the artifact is present, export the game save again."
	return true
}
