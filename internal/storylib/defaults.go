package storylib

import (
	"embed"
	"encoding/json"
	"fmt"
)

const DefaultStoryID = "8c6db9f2-3c29-4f45-9b66-5c62559c94e1"
const DefaultDemoStoryID = "ca86c3ae-5f4d-4cb4-9ee6-14577ac85163"
const DecayOrbitStoryID = "5b0e7a3c-1d44-4c1e-9a53-7f2c8e6d4b10"
const DawnbellStoryID = "d2f8a6c1-93b7-4e5a-8c0d-3a71b94e2f58"

//go:embed defaults/*.json
var defaultStories embed.FS

func (l *Library) SeedDefault() error {
	defaults := []struct {
		storyID string
		name    string
	}{
		{storyID: DefaultDemoStoryID, name: "defaults/demo-story.json"},
		{storyID: DefaultStoryID, name: "defaults/brassbound-escape.json"},
		{storyID: DecayOrbitStoryID, name: "defaults/decay-orbit.json"},
		{storyID: DawnbellStoryID, name: "defaults/dawnbell-of-ysmere.json"},
	}
	for _, entry := range defaults {
		source, err := defaultStories.ReadFile(entry.name)
		if err != nil {
			return err
		}
		var document struct {
			Manifest Manifest `json:"manifest"`
		}
		if err := json.Unmarshal(source, &document); err != nil {
			return fmt.Errorf("read built-in story %s: %w", entry.name, err)
		}
		if document.Manifest.StoryID != entry.storyID || document.Manifest.StoryVersion == "" {
			return fmt.Errorf("built-in story %s has an invalid identity or missing version", entry.name)
		}
		matches, err := l.matchingPackages(entry.storyID, document.Manifest.StoryVersion)
		if err != nil {
			return err
		}
		if len(matches) != 0 {
			continue
		}
		if _, err := l.Install(string(source), nil, false); err != nil {
			return err
		}
	}
	return nil
}
