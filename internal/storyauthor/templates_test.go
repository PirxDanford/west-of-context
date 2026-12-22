package storyauthor

import (
	"testing"

	"github.com/PirxDanford/west-of-context/internal/game"
	"github.com/PirxDanford/west-of-context/internal/storylib"
)

func TestTemplatesCreateValidPackages(t *testing.T) {
	library, err := storylib.New(t.TempDir(), game.CurrentGameVersion)
	if err != nil {
		t.Fatalf("storylib.New() error = %v", err)
	}
	for _, info := range Templates() {
		t.Run(string(info.ID), func(t *testing.T) {
			document, err := NewPackageDocument(info.ID, game.CurrentGameVersion)
			if err != nil {
				t.Fatalf("NewPackageDocument() error = %v", err)
			}
			if document.Manifest.StoryID != document.Story.ID {
				t.Fatalf("manifest and story IDs differ: %q, %q", document.Manifest.StoryID, document.Story.ID)
			}
			if document.Manifest.StoryFormatVersion != game.StorylineFormatVersion || document.Manifest.MinimumGameVersion != game.CurrentGameVersion {
				t.Fatalf("manifest versions = schema %q, minimum game %q", document.Manifest.StoryFormatVersion, document.Manifest.MinimumGameVersion)
			}
			if _, err := library.BuildPackage(document); err != nil {
				t.Fatalf("BuildPackage() error = %v", err)
			}
		})
	}
}

func TestNewPackageDocumentRejectsUnknownTemplate(t *testing.T) {
	if _, err := NewPackageDocument(Template("unknown"), "1.0.0"); err == nil {
		t.Fatal("NewPackageDocument() accepted an unknown template")
	}
}
