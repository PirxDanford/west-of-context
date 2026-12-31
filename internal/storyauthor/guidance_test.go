package storyauthor

import (
	"strings"
	"testing"

	"github.com/PirxDanford/west-of-context/internal/game"
	"github.com/PirxDanford/west-of-context/internal/storylib"
)

func TestAuthoringGuideCoversCurrentMechanicsAndLimits(t *testing.T) {
	guide := AuthoringGuide()
	for _, expected := range []string{
		"Guide version: " + AuthoringGuideVersion,
		"Package format version: " + storylib.PackageFormatVersion,
		"Story format version: " + game.StorylineFormatVersion,
		"Game version: " + game.CurrentGameVersion,
		"ordinary player",
		"take_item",
		"pickup_event_id",
		"at most once per game",
		"engine-checked puzzles",
		"Do not reveal undiscovered content",
		"Validate the package",
		"manifest.json",
		"story.json",
		"Different versions can coexist",
		"age_assessments",
		"not official ratings",
	} {
		if !strings.Contains(guide, expected) {
			t.Errorf("AuthoringGuide() does not contain %q", expected)
		}
	}
}
