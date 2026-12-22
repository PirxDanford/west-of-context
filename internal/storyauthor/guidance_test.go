package storyauthor

import (
	"strings"
	"testing"

	"github.com/PirxDanford/west-of-context/internal/game"
)

func TestAuthoringGuideCoversCurrentMechanicsAndLimits(t *testing.T) {
	guide := AuthoringGuide()
	for _, expected := range []string{
		"Guide version: " + AuthoringGuideVersion,
		"Story format version: " + game.StorylineFormatVersion,
		"ordinary player",
		"take_item",
		"pickup_event_id",
		"at most once per game",
		"no free-text puzzle-answer evaluator",
		"Do not reveal undiscovered locations",
		"Validate the package",
	} {
		if !strings.Contains(guide, expected) {
			t.Errorf("AuthoringGuide() does not contain %q", expected)
		}
	}
}
