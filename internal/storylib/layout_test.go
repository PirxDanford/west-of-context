package storylib

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func testDocument(t *testing.T, id, author, version string) PackageDocument {
	t.Helper()
	var document PackageDocument
	if err := json.Unmarshal([]byte(testSourceJSON(t)), &document); err != nil {
		t.Fatal(err)
	}
	document.Manifest.StoryID = id
	document.Story.ID = id
	document.Manifest.Author = author
	document.Manifest.StoryVersion = version
	document.Story.Version = version
	return document
}

func TestVersionsCoexistAndAreSelectedSafely(t *testing.T) {
	library, err := New(t.TempDir(), "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{"1.0.0", "2.0.0-beta.1", "1.10.0", "2.0.0"} {
		document := testDocument(t, testStoryID, "Jane Doe", version)
		if _, err := library.InstallDocument(document, false); err != nil {
			t.Fatalf("install %s: %v", version, err)
		}
		path := filepath.Join(library.Root(), "jane-doe", "test-story-v"+version+PackageExtension)
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("installed filename for %s: %v", version, err)
		}
	}
	if got := len(library.List().Stories); got != 4 {
		t.Fatalf("listed %d versions, want 4", got)
	}
	latest, err := library.Get(testStoryID)
	if err != nil || latest.Version != "2.0.0" {
		t.Fatalf("latest story = %q, %v", latest.Version, err)
	}
	chosen, err := library.GetVersion(testStoryID, "1.0.0")
	if err != nil || chosen.Version != "1.0.0" {
		t.Fatalf("chosen story = %q, %v", chosen.Version, err)
	}
	if err := library.Remove(testStoryID); err == nil {
		t.Fatal("removal without a version accepted multiple installed versions")
	}
	if err := library.RemoveVersion(testStoryID, "1.10.0"); err != nil {
		t.Fatal(err)
	}
	if _, err := library.GetVersion(testStoryID, "1.0.0"); err != nil {
		t.Fatalf("removing another version changed the older version: %v", err)
	}
}

func TestInstallRejectsFilenameCollisions(t *testing.T) {
	library, err := New(t.TempDir(), "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	first := testDocument(t, testStoryID, "Jane Doe", "1.0.0")
	if _, err := library.InstallDocument(first, false); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(library.Root(), "jane-doe", "test-story-v1.0.0.wocstory")
	original, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	other := testDocument(t, "123e4567-e89b-42d3-a456-426614174001", "Jane Doe", "1.0.0")
	if _, err := library.InstallDocument(other, true); err == nil {
		t.Fatal("another story overwrote a colliding filename")
	}
	after, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(original, after) {
		t.Fatalf("colliding install changed the original package: %v", err)
	}
	other.Manifest.Author = "Another Author"
	if _, err := library.InstallDocument(other, false); err != nil {
		t.Fatalf("same title and version by a different author: %v", err)
	}
}

func TestInstallRejectsSymlinkAuthorFolder(t *testing.T) {
	library, err := New(t.TempDir(), "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	external := t.TempDir()
	if err := os.Symlink(external, filepath.Join(library.Root(), "jane-doe")); err != nil {
		t.Skipf("symbolic links are unavailable: %v", err)
	}
	document := testDocument(t, testStoryID, "Jane Doe", "1.0.0")
	if _, err := library.InstallDocument(document, false); err == nil {
		t.Fatal("installation followed a symlinked author folder")
	}
	entries, err := os.ReadDir(external)
	if err != nil || len(entries) != 0 {
		t.Fatalf("installation wrote outside the library: %v", err)
	}
}

func TestDuplicateStoryVersionsAreUnavailable(t *testing.T) {
	library, err := New(t.TempDir(), "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	document := testDocument(t, testStoryID, "Jane Doe", "1.0.0")
	if _, err := library.InstallDocument(document, false); err != nil {
		t.Fatal(err)
	}
	data, err := library.BuildPackage(document)
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(library.Root(), "other")
	if err := os.Mkdir(other, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "duplicate.wocstory"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	list := library.List()
	if len(list.Stories) != 0 || len(list.Unavailable) != 2 {
		t.Fatalf("duplicate listing = %#v", list)
	}
	if _, err := library.Get(testStoryID); err == nil {
		t.Fatal("duplicate story versions were silently accepted")
	}
}

func TestReplaceRejectsRenamingSameVersion(t *testing.T) {
	library, err := New(t.TempDir(), "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	document := testDocument(t, testStoryID, "Old Author", "1.0.0")
	if _, err := library.InstallDocument(document, false); err != nil {
		t.Fatal(err)
	}
	document.Manifest.Author = "New Author"
	if _, err := library.InstallDocument(document, false); err == nil {
		t.Fatal("replaced a story version without permission")
	}
	if _, err := library.InstallDocument(document, true); err == nil {
		t.Fatal("renamed an existing version rather than requiring a new version")
	}
	old := filepath.Join(library.Root(), "old-author", "test-story-v1.0.0.wocstory")
	if _, err := os.Stat(old); err != nil {
		t.Fatalf("original path was not preserved: %v", err)
	}
	if got := len(library.List().Stories); got != 1 {
		t.Fatalf("listed %d stories after replacement", got)
	}
}

func TestAuthorFolderHandlesExamplesAndUnsafeNames(t *testing.T) {
	tests := []struct{ id, author, want string }{
		{DefaultStoryID, "West of Context", "example"},
		{testStoryID, "", "unknown-author"},
		{testStoryID, "../CON", "author-con"},
		{testStoryID, "../../Jane Doe", "jane-doe"},
	}
	for _, tc := range tests {
		if got := authorFolder(Manifest{StoryID: tc.id, Author: tc.author}); got != tc.want {
			t.Errorf("authorFolder(%q) = %q, want %q", tc.author, got, tc.want)
		}
	}
}
