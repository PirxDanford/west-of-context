package librarylock

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestAcquireExcludesOtherOwnersAndReleases(t *testing.T) {
	root := t.TempDir()
	stories := filepath.Join(root, "storylines")
	games := filepath.Join(root, "games")
	first, err := Acquire(stories, games)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Acquire(games, stories); !errors.Is(err, ErrInUse) {
		t.Fatalf("second owner: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := Acquire(stories, games)
	if err != nil {
		t.Fatalf("acquire after release: %v", err)
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAcquireReleasesPartialLockOnFailure(t *testing.T) {
	root := t.TempDir()
	firstPath := filepath.Join(root, "a")
	secondPath := filepath.Join(root, "b")
	blocker, err := Acquire(secondPath)
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Close()
	if _, err := Acquire(firstPath, secondPath); err == nil {
		t.Fatal("acquired blocked directory")
	}
	other, err := Acquire(firstPath)
	if err != nil {
		t.Fatalf("partial lock was not released: %v", err)
	}
	defer other.Close()
}
