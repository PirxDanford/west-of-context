package game

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"path"
	"strings"
)

const (
	maxStoryPackageBytes = 34 << 20
	maxStorySourceBytes  = 2 << 20
	maxStoryAssetBytes   = 8 << 20
	maxStoryAssetsBytes  = 32 << 20
)

func validateStoryPackage(story Storyline) error {
	if len(story.PackageData) == 0 {
		for _, location := range story.Locations {
			if len(location.AssetPaths) != 0 {
				return errors.New("story image assets are missing; start a new game from the original story package")
			}
		}
		return nil
	}
	if len(story.PackageData) > maxStoryPackageBytes {
		return errors.New("story package exceeds the size limit")
	}
	reader, err := zip.NewReader(bytes.NewReader(story.PackageData), int64(len(story.PackageData)))
	if err != nil || len(reader.File) > 256 {
		return errors.New("story package is not a valid archive")
	}
	entries := make(map[string][]byte, len(reader.File))
	total := 0
	assetCount := 0
	for _, entry := range reader.File {
		name := entry.Name
		if name == "" || path.Clean(name) != name || strings.HasPrefix(name, "/") || strings.Contains(name, "\\") || strings.Contains(name, "..") || strings.ContainsRune(name, 0) || entry.Flags&1 != 0 || !entry.Mode().IsRegular() {
			return errors.New("story package contains an unsafe entry")
		}
		if name != "manifest.json" && name != "story.json" && !strings.HasPrefix(name, "assets/") {
			return errors.New("story package contains an unsupported entry")
		}
		if _, exists := entries[name]; exists {
			return errors.New("story package contains duplicate entries")
		}
		limit := maxStorySourceBytes
		if strings.HasPrefix(name, "assets/") {
			limit = maxStoryAssetBytes
			assetCount++
			if assetCount > 64 {
				return errors.New("story package has too many assets")
			}
		}
		if entry.UncompressedSize64 > uint64(limit) {
			return errors.New("story package entry exceeds the size limit")
		}
		opened, err := entry.Open()
		if err != nil {
			return fmt.Errorf("open story package entry: %w", err)
		}
		data, readErr := io.ReadAll(io.LimitReader(opened, int64(limit)+1))
		closeErr := opened.Close()
		if readErr != nil || closeErr != nil || uint64(len(data)) != entry.UncompressedSize64 {
			return errors.New("story package entry is corrupt")
		}
		if strings.HasPrefix(name, "assets/") {
			total += len(data)
			if total > maxStoryAssetsBytes {
				return errors.New("story package assets exceed the size limit")
			}
		}
		entries[name] = data
	}
	storyData, storyFound := entries["story.json"]
	manifestData, manifestFound := entries["manifest.json"]
	if !storyFound || !manifestFound || rejectDuplicateJSON(storyData) != nil || rejectDuplicateJSON(manifestData) != nil {
		return errors.New("story package is missing valid story or manifest data")
	}
	var packageStory Storyline
	decoder := json.NewDecoder(bytes.NewReader(storyData))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&packageStory); err != nil {
		return errors.New("story package contains invalid story data")
	}
	wantStory, err := json.Marshal(story)
	if err != nil {
		return fmt.Errorf("encode embedded story: %w", err)
	}
	gotStory, err := json.Marshal(packageStory)
	if err != nil || !bytes.Equal(wantStory, gotStory) {
		return errors.New("story package does not match the saved story")
	}
	var manifest struct {
		StoryID      string `json:"story_id"`
		StoryVersion string `json:"story_version"`
		Title        string `json:"title"`
		Files        []struct {
			Path      string `json:"path"`
			MediaType string `json:"media_type"`
			SHA256    string `json:"sha256"`
		} `json:"files"`
	}
	if err := json.Unmarshal(manifestData, &manifest); err != nil || manifest.StoryID != story.ID || manifest.StoryVersion != story.Version || manifest.Title != story.Title {
		return errors.New("story package manifest does not match the saved story")
	}
	if len(manifest.Files) != len(entries)-1 {
		return errors.New("story package manifest does not list every entry")
	}
	listed := make(map[string]bool, len(manifest.Files))
	for _, record := range manifest.Files {
		data, exists := entries[record.Path]
		if !exists || record.Path == "manifest.json" || listed[record.Path] {
			return errors.New("story package manifest contains an invalid entry")
		}
		listed[record.Path] = true
		digest := sha256.Sum256(data)
		if record.SHA256 != hex.EncodeToString(digest[:]) {
			return errors.New("story package entry does not match its manifest")
		}
		if record.Path == "story.json" {
			if record.MediaType != "application/json" {
				return errors.New("story package story has an invalid media type")
			}
			continue
		}
		config, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || "image/"+format != record.MediaType || (format != "png" && format != "jpeg") || config.Width < 1 || config.Height < 1 || config.Width > 8192 || config.Height > 8192 || int64(config.Width)*int64(config.Height) > 40_000_000 {
			return errors.New("story package contains an invalid image")
		}
	}
	for _, location := range story.Locations {
		for _, assetPath := range location.AssetPaths {
			if !listed[assetPath] {
				return errors.New("story package is missing a referenced image")
			}
		}
	}
	return nil
}
