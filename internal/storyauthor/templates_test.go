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

func TestItemsAndChecksStarterGatesTheDoor(t *testing.T) {
	for _, tc := range []struct {
		name       string
		target     int64
		wantStatus game.ActionStatus
	}{
		{name: "success opens the door", target: 1, wantStatus: game.ActionApplied},
		{name: "failure keeps the door locked", target: 100, wantStatus: game.ActionRejected},
	} {
		t.Run(tc.name, func(t *testing.T) {
			document, err := NewPackageDocument(TemplateItemsChecks, game.CurrentGameVersion)
			if err != nil {
				t.Fatal(err)
			}
			location := document.Story.Locations["start"]
			location.Entities[0].ItemUses[0].Check.Target = tc.target
			document.Story.Locations["start"] = location
			engine := game.NewEngine(game.CurrentGameVersion)
			started, err := engine.StartGame(document.Story)
			if err != nil {
				t.Fatal(err)
			}
			result, err := engine.Move(started.ID, "north", game.VerbosityNormal)
			if err != nil || result.Status != game.ActionRejected {
				t.Fatalf("move before check = (%#v, %v), want rejected", result, err)
			}
			result, err = engine.UseItem(started.ID, "brass_token", "sealed_door", game.VerbosityNormal)
			if err != nil || result.Status != game.ActionApplied {
				t.Fatalf("use item = (%#v, %v), want applied", result, err)
			}
			result, err = engine.Move(started.ID, "north", game.VerbosityNormal)
			if err != nil || result.Status != tc.wantStatus {
				t.Fatalf("move after check = (%#v, %v), want %s", result, err, tc.wantStatus)
			}
		})
	}
}
