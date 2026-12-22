package storylib

import (
	"embed"
	"errors"
	"os"
	"path/filepath"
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
		path := filepath.Join(l.root, entry.storyID+PackageExtension)
		if _, err := os.Lstat(path); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		source, err := defaultStories.ReadFile(entry.name)
		if err != nil {
			return err
		}
		if _, err := l.Install(string(source), nil, false); err != nil {
			return err
		}
	}
	return nil
}
