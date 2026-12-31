package storyauthor

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/PirxDanford/west-of-context/internal/game"
	"github.com/PirxDanford/west-of-context/internal/storylib"
)

func TestExportDoesNotWriteToInstalledLibrary(t *testing.T) {
	base := t.TempDir()
	library, err := storylib.New(filepath.Join(base, "storylines"), game.CurrentGameVersion)
	if err != nil {
		t.Fatal(err)
	}
	document, err := NewPackageDocument(TemplateEmpty, game.CurrentGameVersion)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := library.InstallDocument(document, false); err != nil {
		t.Fatal(err)
	}
	installed := filepath.Join(library.Root(), "unknown-author", storylib.DefaultPackageFilename(document.Story.Title, document.Story.Version))
	before, err := os.ReadFile(installed)
	if err != nil {
		t.Fatal(err)
	}
	window := NewWindow(library)
	SetTitle(&document, "Changed")
	if _, err := window.exportPackage(installed, document); err == nil {
		t.Fatal("export overwrote an installed story")
	}
	after, err := os.ReadFile(installed)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("export changed the installed story")
	}
	drafts, err := library.AuthoringDir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(drafts, "changed.wocstory")
	if _, err := window.exportPackage(path, document); err != nil {
		t.Fatalf("export to drafts: %v", err)
	}
	opened, err := library.OpenPackageFile(path)
	if err != nil || opened.Story.Title != "Changed" {
		t.Fatalf("open exported draft = (%q, %v)", opened.Story.Title, err)
	}
}

func TestExportRejectsLibrarySubdirectory(t *testing.T) {
	library, err := storylib.New(filepath.Join(t.TempDir(), "storylines"), game.CurrentGameVersion)
	if err != nil {
		t.Fatal(err)
	}
	subdir := filepath.Join(library.Root(), "subdir")
	if err := os.Mkdir(subdir, 0o700); err != nil {
		t.Fatal(err)
	}
	inLibrary, err := NewWindow(library).isLibraryPath(filepath.Join(subdir, "draft.wocstory"))
	if err != nil || !inLibrary {
		t.Fatalf("isLibraryPath(subdirectory) = (%v, %v)", inLibrary, err)
	}
}

func TestContinueLastStory(t *testing.T) {
	root := filepath.Join(t.TempDir(), "storylines")
	library, err := storylib.New(root, game.CurrentGameVersion)
	if err != nil {
		t.Fatal(err)
	}

	document, err := NewPackageDocument(TemplateEmpty, game.CurrentGameVersion)
	if err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(t.TempDir(), storylib.DefaultPackageFilename(document.Story.Title, document.Story.Version))
	if _, err := library.ExportPackageFile(filename, document); err != nil {
		t.Fatal(err)
	}
	window := NewWindow(library)
	window.rememberLastStory(filename)
	want := filepath.Base(filename)
	if got := window.LastStoryName(); got != want {
		t.Fatalf("LastStoryName() = %q, want %q", got, want)
	}
	opened, err := window.ContinueLastStory()
	if err != nil || opened.Story.ID != document.Story.ID {
		t.Fatalf("ContinueLastStory() = (%q, %v)", opened.Story.ID, err)
	}
	recent, err := window.lastStoryFile()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(recent)
	if err != nil || filepath.Base(string(data)) != want {
		t.Fatalf("recent story was not updated: %q, %v", data, err)
	}
}

func TestReadmeIsBundledUnchanged(t *testing.T) {
	want, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if got := NewWindow(nil).GetReadme(); got != string(want) {
		t.Fatal("bundled readme differs from README.md")
	}
}
