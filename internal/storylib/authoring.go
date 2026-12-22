package storylib

import (
	"archive/zip"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/PirxDanford/west-of-context/internal/game"
)

type PackageAsset struct {
	Path      string `json:"path"`
	MediaType string `json:"mediaType"`
	Data      []byte `json:"data"`
}

type PackageDocument struct {
	Manifest Manifest       `json:"manifest"`
	Story    game.Storyline `json:"story"`
	Assets   []PackageAsset `json:"assets"`
}

func (l *Library) OpenPackageFile(filename string) (PackageDocument, error) {
	manifest, story, issues := l.readPackage(filename, filepath.Base(filename))
	if len(issues) != 0 {
		return PackageDocument{}, fmt.Errorf("open story package: %s", issues[0].Message)
	}

	reader, err := zip.OpenReader(filename)
	if err != nil {
		return PackageDocument{}, fmt.Errorf("open validated story package: %w", err)
	}
	defer reader.Close()

	entries := make(map[string]*zip.File, len(reader.File))
	for _, entry := range reader.File {
		entries[entry.Name] = entry
	}
	assets := make([]PackageAsset, 0, len(manifest.Files)-1)
	var totalAssetBytes uint64
	for _, record := range manifest.Files {
		if record.Path == "story.json" {
			continue
		}
		entry, ok := entries[record.Path]
		if !ok {
			return PackageDocument{}, fmt.Errorf("open story package: asset %q is missing", record.Path)
		}
		if entry.UncompressedSize64 > MaxAssetBytes || totalAssetBytes+entry.UncompressedSize64 > MaxAssetsTotal {
			return PackageDocument{}, fmt.Errorf("open story package: asset %q exceeds the asset size limit", record.Path)
		}
		opened, err := entry.Open()
		if err != nil {
			return PackageDocument{}, fmt.Errorf("open story package asset %q: %w", record.Path, err)
		}
		data, readErr := io.ReadAll(io.LimitReader(opened, int64(entry.UncompressedSize64)+1))
		closeErr := opened.Close()
		if readErr != nil {
			return PackageDocument{}, fmt.Errorf("read story package asset %q: %w", record.Path, readErr)
		}
		if closeErr != nil {
			return PackageDocument{}, fmt.Errorf("close story package asset %q: %w", record.Path, closeErr)
		}
		if uint64(len(data)) != entry.UncompressedSize64 {
			return PackageDocument{}, fmt.Errorf("story package asset %q changed while opening", record.Path)
		}
		if digest(data) != record.SHA256 {
			return PackageDocument{}, fmt.Errorf("story package asset %q failed its digest check", record.Path)
		}
		totalAssetBytes += uint64(len(data))
		assets = append(assets, PackageAsset{Path: record.Path, MediaType: record.MediaType, Data: data})
	}

	return PackageDocument{Manifest: manifest, Story: story, Assets: assets}, nil
}

func (l *Library) ValidateDocument(document PackageDocument) (Summary, []ValidationIssue) {
	sourceJSON, uploads, err := documentSource(document)
	if err != nil {
		return Summary{}, []ValidationIssue{{Path: "package", Message: err.Error(), SuggestedFix: "open or create a valid .wocstory package"}}
	}
	return l.Preview(sourceJSON, uploads)
}

func (l *Library) BuildPackage(document PackageDocument) ([]byte, error) {
	sourceJSON, uploads, err := documentSource(document)
	if err != nil {
		return nil, err
	}
	manifest, story, assets, issues := l.prepare(sourceJSON, uploads)
	if len(issues) != 0 {
		return nil, &ImportError{Issues: issues}
	}
	data, issues := makePackage(manifest, story, assets)
	if len(issues) != 0 {
		return nil, &ImportError{Issues: issues}
	}
	return data, nil
}

func (l *Library) ExportPackageFile(filename string, document PackageDocument) (Summary, error) {
	data, err := l.BuildPackage(document)
	if err != nil {
		return Summary{}, err
	}
	if !strings.EqualFold(filepath.Ext(filename), PackageExtension) {
		return Summary{}, errors.New("export filename must use the .wocstory extension")
	}
	if len(data) == 0 || len(data) > MaxPackageBytes {
		return Summary{}, errors.New("generated story package exceeds the package size limit")
	}
	directory := filepath.Dir(filename)
	temp, err := os.CreateTemp(directory, ".story-export-*.tmp")
	if err != nil {
		return Summary{}, fmt.Errorf("create temporary story package: %w", err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if err := temp.Chmod(0o600); err != nil {
		temp.Close()
		return Summary{}, fmt.Errorf("secure temporary story package: %w", err)
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return Summary{}, fmt.Errorf("write temporary story package: %w", err)
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return Summary{}, fmt.Errorf("flush temporary story package: %w", err)
	}
	if err := temp.Close(); err != nil {
		return Summary{}, fmt.Errorf("close temporary story package: %w", err)
	}
	if err := os.Rename(tempName, filename); err != nil {
		return Summary{}, fmt.Errorf("export story package: %w", err)
	}
	return summaryFor(document.Manifest), nil
}

// AuthoringDir returns the folder for story drafts. It is a sibling of the
// installed-library root, like the saved-games folder, and is created on demand.
func (l *Library) AuthoringDir() (string, error) {
	dir := filepath.Join(filepath.Dir(l.root), "authoring")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create story drafts folder: %w", err)
	}
	return dir, nil
}

func DefaultPackageFilename(title, version string) string {
	var slug strings.Builder
	lastWasSeparator := true
	for _, char := range strings.ToLower(title) {
		if char >= 'a' && char <= 'z' || char >= '0' && char <= '9' {
			slug.WriteRune(char)
			lastWasSeparator = false
		} else if !lastWasSeparator {
			slug.WriteByte('-')
			lastWasSeparator = true
		}
	}
	name := strings.Trim(slug.String(), "-")
	if name == "" {
		name = "story"
	}
	return name + "-v" + version + PackageExtension
}

func (l *Library) InstallPackageFile(filename string, replace bool) (Summary, error) {
	document, err := l.OpenPackageFile(filename)
	if err != nil {
		return Summary{}, err
	}
	return l.InstallDocument(document, replace)
}

func (l *Library) InstallDocument(document PackageDocument, replace bool) (Summary, error) {
	sourceJSON, uploads, err := documentSource(document)
	if err != nil {
		return Summary{}, err
	}
	return l.Install(sourceJSON, uploads, replace)
}

func documentSource(document PackageDocument) (string, []AssetInput, error) {
	sourceJSON, err := json.Marshal(struct {
		Manifest Manifest       `json:"manifest"`
		Story    game.Storyline `json:"story"`
	}{Manifest: document.Manifest, Story: document.Story})
	if err != nil {
		return "", nil, fmt.Errorf("serialize story package source: %w", err)
	}
	uploads := make([]AssetInput, 0, len(document.Assets))
	for _, asset := range document.Assets {
		uploads = append(uploads, AssetInput{
			Path:       asset.Path,
			MediaType:  asset.MediaType,
			DataBase64: base64.StdEncoding.EncodeToString(asset.Data),
		})
	}
	return string(sourceJSON), uploads, nil
}

func summaryFor(manifest Manifest) Summary {
	return Summary{
		ID:        manifest.StoryID,
		Version:   manifest.StoryVersion,
		Title:     manifest.Title,
		Author:    manifest.Author,
		Language:  manifest.Language,
		Available: true,
	}
}
