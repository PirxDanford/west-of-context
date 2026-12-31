package storylib

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Masterminds/semver/v3"
	"github.com/PirxDanford/west-of-context/internal/game"
)

const (
	PackageExtension     = ".wocstory"
	PackageFormatVersion = "1.0.0"
	MaxSourceBytes       = 2 << 20
	MaxAssetCount        = 64
	MaxAssetBytes        = 8 << 20
	MaxAssetsTotal       = 32 << 20
	MaxPackageBytes      = 34 << 20
	MaxPackageEntries    = 256
	MaxImageSide         = 8192
	MaxImagePixels       = 40_000_000
)

var (
	storyIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
)

type Manifest struct {
	FormatVersion      string          `json:"format_version"`
	StoryFormatVersion string          `json:"story_format_version"`
	StoryID            string          `json:"story_id"`
	StoryVersion       string          `json:"story_version"`
	Title              string          `json:"title"`
	Language           string          `json:"language"`
	MinimumGameVersion string          `json:"minimum_game_version"`
	Author             string          `json:"author,omitempty"`
	Source             string          `json:"source,omitempty"`
	Attribution        string          `json:"attribution,omitempty"`
	License            string          `json:"license,omitempty"`
	AgeAssessments     []AgeAssessment `json:"age_assessments,omitempty"`
	Files              []FileRecord    `json:"files"`
}

type FileRecord struct {
	Path      string `json:"path"`
	MediaType string `json:"media_type"`
	SHA256    string `json:"sha256"`
}

type AssetInput struct {
	Path       string `json:"path"`
	MediaType  string `json:"media_type"`
	DataBase64 string `json:"data_base64"`
}

type ValidationIssue struct {
	Path         string `json:"path"`
	Message      string `json:"message"`
	SuggestedFix string `json:"suggested_fix"`
}

type Summary struct {
	ID              string          `json:"story_id"`
	Version         string          `json:"story_version"`
	Title           string          `json:"title"`
	Author          string          `json:"author,omitempty"`
	Language        string          `json:"language"`
	Available       bool            `json:"available"`
	ContentAdvisory ContentAdvisory `json:"content_advisory"`
}

type Diagnostic struct {
	File   string            `json:"file"`
	Issues []ValidationIssue `json:"issues"`
}

type ListResult struct {
	Stories     []Summary    `json:"stories"`
	Unavailable []Diagnostic `json:"unavailable"`
}

type Library struct {
	mu          sync.Mutex
	root        string
	gameVersion string
}

type sourceDocument struct {
	Manifest json.RawMessage `json:"manifest"`
	Story    json.RawMessage `json:"story"`
}

type preparedAsset struct {
	path      string
	mediaType string
	data      []byte
}

func New(root, gameVersion string) (*Library, error) {
	if strings.TrimSpace(root) == "" {
		return nil, errors.New("storyline content root is empty")
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, fmt.Errorf("create storyline content root: %w", err)
	}
	return &Library{root: root, gameVersion: gameVersion}, nil
}

func DefaultRoot() (string, error) {
	if root := os.Getenv("WEST_OF_CONTEXT_CONTENT_DIR"); root != "" {
		return root, nil
	}
	if runtime.GOOS == "windows" {
		if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
			return filepath.Join(localAppData, "West of Context", "storylines"), nil
		}
		return "", errors.New("LOCALAPPDATA is not set")
	}
	if dataHome := os.Getenv("XDG_DATA_HOME"); dataHome != "" {
		return filepath.Join(dataHome, "west-of-context", "storylines"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find user home directory: %w", err)
	}
	return filepath.Join(home, ".local", "share", "west-of-context", "storylines"), nil
}

func (l *Library) Root() string { return l.root }

func (l *Library) List() ListResult {
	packages, diagnostics := l.scanPackages()
	result := ListResult{Stories: make([]Summary, 0), Unavailable: append([]Diagnostic{}, diagnostics...)}
	counts := make(map[string]int)
	for _, item := range packages {
		counts[item.manifest.StoryID+"\x00"+item.manifest.StoryVersion]++
	}
	for _, item := range packages {
		manifest := item.manifest
		if counts[manifest.StoryID+"\x00"+manifest.StoryVersion] > 1 {
			result.Unavailable = append(result.Unavailable, Diagnostic{File: item.display, Issues: []ValidationIssue{{Path: "package", Message: "duplicate story ID and version", SuggestedFix: "remove or move the duplicate package"}}})
			continue
		}
		result.Stories = append(result.Stories, summaryFor(manifest))
	}
	sort.Slice(result.Stories, func(i, j int) bool {
		if result.Stories[i].ID == result.Stories[j].ID {
			return versionLess(result.Stories[i].Version, result.Stories[j].Version)
		}
		return result.Stories[i].ID < result.Stories[j].ID
	})
	sort.Slice(result.Unavailable, func(i, j int) bool { return result.Unavailable[i].File < result.Unavailable[j].File })
	return result
}

func (l *Library) Get(storyID string) (game.Storyline, error) {
	return l.GetVersion(storyID, "")
}

func (l *Library) GetVersion(storyID, version string) (game.Storyline, error) {
	story, _, err := l.GetVersionWithSummary(storyID, version)
	return story, err
}

func (l *Library) GetVersionWithSummary(storyID, version string) (game.Storyline, Summary, error) {
	matches, err := l.matchingPackages(storyID, version)
	if err != nil {
		return game.Storyline{}, Summary{}, err
	}
	if len(matches) == 0 {
		return game.Storyline{}, Summary{}, fmt.Errorf("storyline %q version %q is unavailable", storyID, version)
	}
	selected := matches[len(matches)-1]
	manifest, story, issues := l.readPackage(selected.path, filepath.Base(selected.path))
	if len(issues) != 0 {
		return game.Storyline{}, Summary{}, fmt.Errorf("storyline %q is unavailable: %s", storyID, issues[0].Message)
	}
	if manifest.StoryID != storyID || manifest.StoryVersion != selected.manifest.StoryVersion {
		return game.Storyline{}, Summary{}, errors.New("story package changed while loading")
	}
	return story, summaryFor(manifest), nil
}

func (l *Library) Preview(sourceJSON string, uploads []AssetInput) (Summary, []ValidationIssue) {
	manifest, story, assets, issues := l.prepare(sourceJSON, uploads)
	if len(issues) != 0 {
		return Summary{}, issues
	}
	_, issues = makePackage(manifest, story, assets)
	if len(issues) != 0 {
		return Summary{}, issues
	}
	return summaryFor(manifest), nil
}

func (l *Library) Install(sourceJSON string, uploads []AssetInput, replace bool) (Summary, error) {
	manifest, story, assets, issues := l.prepare(sourceJSON, uploads)
	if len(issues) != 0 {
		return Summary{}, &ImportError{Issues: issues}
	}
	packageBytes, issues := makePackage(manifest, story, assets)
	if len(issues) != 0 {
		return Summary{}, &ImportError{Issues: issues}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	matches, err := l.matchingPackages(manifest.StoryID, manifest.StoryVersion)
	if err != nil {
		return Summary{}, err
	}
	if len(matches) > 0 && !replace {
		return Summary{}, errors.New("this story version is already installed; request explicit replacement")
	}
	target := filepath.Join(l.root, authorFolder(manifest), DefaultPackageFilename(manifest.Title, manifest.StoryVersion))
	existingTarget := false
	samePath := false
	if len(matches) != 0 {
		samePath = sameFilesystemPath(matches[0].path, target)
		if !samePath {
			return Summary{}, errors.New("this story version already exists under another filename; use a new story version")
		}
	}
	directory, err := l.authorDirectory(manifest)
	if err != nil {
		return Summary{}, err
	}
	if _, err := os.Lstat(target); err == nil {
		if !samePath {
			return Summary{}, errors.New("another file already uses this author, title, and version; rename the story or author")
		}
		existingTarget = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return Summary{}, fmt.Errorf("inspect existing package: %w", err)
	}
	temp, err := os.CreateTemp(directory, ".install-*.tmp")
	if err != nil {
		return Summary{}, fmt.Errorf("create temporary package: %w", err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if err := temp.Chmod(0o600); err != nil {
		temp.Close()
		return Summary{}, fmt.Errorf("secure temporary package: %w", err)
	}
	if _, err := temp.Write(packageBytes); err != nil {
		temp.Close()
		return Summary{}, fmt.Errorf("write temporary package: %w", err)
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return Summary{}, fmt.Errorf("flush temporary package: %w", err)
	}
	if err := temp.Close(); err != nil {
		return Summary{}, fmt.Errorf("close temporary package: %w", err)
	}
	if existingTarget {
		if err := os.Rename(tempName, target); err != nil {
			return Summary{}, fmt.Errorf("replace package atomically: %w", err)
		}
	} else {
		if err := os.Link(tempName, target); err != nil {
			return Summary{}, fmt.Errorf("install package without overwriting: %w", err)
		}
	}
	return summaryFor(manifest), nil
}

func (l *Library) InstallDirectory(sourceDir string, replace bool) (Summary, error) {
	sourcePath := filepath.Join(sourceDir, "source.json")
	if info, err := os.Lstat(sourcePath); err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > MaxSourceBytes {
		return Summary{}, errors.New("source.json is missing, not a regular file, or exceeds 2 MiB")
	}
	sourceData, err := os.ReadFile(sourcePath)
	if err != nil || !utf8.Valid(sourceData) || checkJSON(string(sourceData)) != nil {
		return Summary{}, errors.New("source.json must be valid UTF-8 JSON without duplicate keys")
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(sourceData, &envelope); err != nil {
		return Summary{}, errors.New("source.json must contain manifest and story members")
	}
	storyData := envelope["story"]
	if len(storyData) == 0 {
		return Summary{}, errors.New("source.json is missing its story member")
	}
	var story game.Storyline
	decoder := json.NewDecoder(bytes.NewReader(storyData))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&story); err != nil {
		return Summary{}, errors.New("source.json story does not match the supported schema")
	}
	assetPaths := make(map[string]struct{})
	for _, location := range story.Locations {
		for _, assetPath := range location.AssetPaths {
			if err := validateAssetPath(assetPath); err != nil {
				return Summary{}, errors.New("story contains an unsafe asset path")
			}
			assetPaths[assetPath] = struct{}{}
		}
	}
	if len(assetPaths) > MaxAssetCount {
		return Summary{}, errors.New("story references more than 64 assets")
	}
	paths := make([]string, 0, len(assetPaths))
	for assetPath := range assetPaths {
		paths = append(paths, assetPath)
	}
	sort.Strings(paths)
	assets := make([]AssetInput, 0, len(paths))
	total := 0
	for _, assetPath := range paths {
		components := strings.Split(assetPath, "/")
		current := sourceDir
		for index, component := range components {
			current = filepath.Join(current, component)
			info, err := os.Lstat(current)
			if err != nil || info.Mode()&os.ModeSymlink != 0 {
				return Summary{}, errors.New("source asset path is missing or contains a symbolic link")
			}
			if index < len(components)-1 && !info.IsDir() {
				return Summary{}, errors.New("source asset parent is not a directory")
			}
			if index == len(components)-1 && (!info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > MaxAssetBytes) {
				return Summary{}, errors.New("source image is not a regular file within the size limit")
			}
		}
		data, err := os.ReadFile(current)
		if err != nil {
			return Summary{}, errors.New("source image could not be read")
		}
		total += len(data)
		if total > MaxAssetsTotal {
			return Summary{}, errors.New("source assets exceed 32 MiB total")
		}
		mediaType := "image/png"
		if strings.EqualFold(filepath.Ext(current), ".jpg") || strings.EqualFold(filepath.Ext(current), ".jpeg") {
			mediaType = "image/jpeg"
		}
		assets = append(assets, AssetInput{Path: assetPath, MediaType: mediaType, DataBase64: base64.StdEncoding.EncodeToString(data)})
	}
	return l.Install(string(sourceData), assets, replace)
}

func (l *Library) Remove(storyID string) error {
	return l.RemoveVersion(storyID, "")
}

func (l *Library) RemoveVersion(storyID, version string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	matches, err := l.matchingPackages(storyID, version)
	if err != nil {
		return err
	}
	if len(matches) == 0 {
		return errors.New("story version is not installed")
	}
	if len(matches) > 1 {
		return errors.New("multiple versions are installed; specify which story version to remove")
	}
	return os.Remove(matches[0].path)
}

type ImportError struct {
	Issues []ValidationIssue
}

func (e *ImportError) Error() string {
	if len(e.Issues) == 0 {
		return "story import failed"
	}
	return fmt.Sprintf("story import failed: %s", e.Issues[0].Message)
}

func (l *Library) prepare(sourceJSON string, uploads []AssetInput) (Manifest, game.Storyline, []preparedAsset, []ValidationIssue) {
	issues := make([]ValidationIssue, 0)
	add := func(path, message, fix string) {
		issues = append(issues, ValidationIssue{Path: path, Message: message, SuggestedFix: fix})
	}
	if len(sourceJSON) == 0 || len(sourceJSON) > MaxSourceBytes {
		add("source", "JSON source must be between 1 byte and 2 MiB", "reduce the source document size")
		return Manifest{}, game.Storyline{}, nil, issues
	}
	if !utf8.ValidString(sourceJSON) {
		add("source", "JSON source is not valid UTF-8", "save the source document as UTF-8")
		return Manifest{}, game.Storyline{}, nil, issues
	}
	if err := checkJSON(sourceJSON); err != nil {
		add("source", err.Error(), "provide one valid JSON object without duplicate keys")
		return Manifest{}, game.Storyline{}, nil, issues
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal([]byte(sourceJSON), &envelope); err != nil {
		add("source", "source document must be a JSON object", "provide manifest and story members")
		return Manifest{}, game.Storyline{}, nil, issues
	}
	for key := range envelope {
		if key != "manifest" && key != "story" {
			add(key, "unknown source document member", "use only manifest and story members")
		}
	}
	var manifest Manifest
	if raw := envelope["manifest"]; len(raw) == 0 || json.Unmarshal(raw, &manifest) != nil {
		add("manifest", "manifest is missing or malformed", "provide a valid package manifest")
	}
	issues = append(issues, validateAgeAssessments(manifest.AgeAssessments)...)
	var story game.Storyline
	if raw := envelope["story"]; len(raw) == 0 {
		add("story", "story data is required", "provide the typed storyline document")
	} else {
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&story); err != nil {
			add("story", "story data contains an unknown field or invalid value", "use the supported storyline schema")
		}
	}
	if len(uploads) > MaxAssetCount {
		add("assets", "asset count exceeds 64", "remove unused assets")
		return Manifest{}, game.Storyline{}, nil, issues
	}
	assets := make([]preparedAsset, 0, len(uploads))
	assetPaths := make(map[string]struct{}, len(uploads))
	totalBytes := 0
	for index, upload := range uploads {
		assetPath := fmt.Sprintf("assets[%d]", index)
		if err := validateAssetPath(upload.Path); err != nil {
			add(assetPath+".path", err.Error(), "use a normalized relative path below assets/")
			continue
		}
		if _, exists := assetPaths[upload.Path]; exists {
			add(assetPath+".path", "asset path is duplicated", "provide each asset path once")
			continue
		}
		assetPaths[upload.Path] = struct{}{}
		if upload.MediaType != "image/png" && upload.MediaType != "image/jpeg" {
			add(assetPath+".media_type", "only PNG and JPEG images are supported", "use image/png or image/jpeg")
			continue
		}
		if len(upload.DataBase64) > (MaxAssetBytes+2)/3*4 {
			add(assetPath+".data_base64", "asset data exceeds 8 MiB", "provide image data within the size limit")
			continue
		}
		data, err := base64.StdEncoding.DecodeString(upload.DataBase64)
		if err != nil || len(data) == 0 || len(data) > MaxAssetBytes {
			add(assetPath+".data_base64", "asset data is invalid or exceeds 8 MiB", "provide valid standard base64 image data within the size limit")
			continue
		}
		totalBytes += len(data)
		if totalBytes > MaxAssetsTotal {
			add("assets", "decoded assets exceed 32 MiB total", "reduce the total asset data")
			break
		}
		config, format, err := image.DecodeConfig(bytes.NewReader(data))
		wantFormat := "png"
		if upload.MediaType == "image/jpeg" {
			wantFormat = "jpeg"
		}
		if err != nil || format != wantFormat || config.Width <= 0 || config.Height <= 0 || config.Width > MaxImageSide || config.Height > MaxImageSide || int64(config.Width)*int64(config.Height) > MaxImagePixels {
			add(assetPath, "image data does not match its declared type or dimensions", "provide a valid PNG or JPEG within the image limits")
			continue
		}
		assets = append(assets, preparedAsset{path: upload.Path, mediaType: upload.MediaType, data: data})
	}
	if !storyIDPattern.MatchString(manifest.StoryID) {
		add("manifest.story_id", "story ID must be a lowercase UUID v4", "generate a stable lowercase UUID v4")
	}
	if _, err := semver.StrictNewVersion(manifest.StoryVersion); err != nil {
		add("manifest.story_version", "story version must use SemVer", "provide a version such as 1.0.0")
	}
	if manifest.StoryFormatVersion == "" {
		manifest.StoryFormatVersion = manifest.FormatVersion
		if manifest.StoryFormatVersion == "" {
			manifest.StoryFormatVersion = game.StorylineFormatVersion
		}
	}
	if !supportsStoryFormatVersion(manifest.StoryFormatVersion) {
		add("manifest.story_format_version", "embedded storyline schema version is unsupported", "use a supported schema version such as 1.1.0")
	}
	if _, err := semver.StrictNewVersion(manifest.MinimumGameVersion); err != nil {
		add("manifest.minimum_game_version", "minimum game version must use SemVer", "provide a version such as 1.0.0")
	} else if compatible, ok := versionAtLeast(l.gameVersion, manifest.MinimumGameVersion); !ok || !compatible {
		add("manifest.minimum_game_version", "this story requires a newer game version", "lower the requirement only if the story uses supported engine features")
	}
	if manifest.FormatVersion != "" {
		packageFormatVersion, err := semver.StrictNewVersion(manifest.FormatVersion)
		if err != nil {
			add("manifest.format_version", "package format version must use SemVer", "use 1.0.0")
		} else if packageFormatVersion.Major() != 1 {
			add("manifest.format_version", "package format major version is unsupported", "use format version 1.x")
		}
	}
	if !supportsCheckFields(manifest.StoryFormatVersion) && hasItemUseChecks(story) {
		add("story", "check-bearing item-use rules require storyline schema 1.0.0 or newer", "upgrade manifest.story_format_version to 1.0.0 or remove the check fields")
	}
	if !supportsPresentationProfileFields(manifest.StoryFormatVersion) && hasPresentationProfileFields(story) {
		add("story", "presentation profiles and profile events require storyline schema 1.0.0 or newer", "upgrade manifest.story_format_version to 1.0.0 or remove the profile fields")
	}
	if !supportsScenePerspectiveFields(manifest.StoryFormatVersion) && hasScenePerspectiveFields(story) {
		add("story", "spatial relations and scene perspectives require storyline schema 1.0.0 or newer", "upgrade manifest.story_format_version to 1.0.0 or remove the scene perspective fields")
	}
	if !supportsAcquisitionFields(manifest.StoryFormatVersion) && hasAcquisitionFields(story) {
		add("story", "item pickup and event rewards require storyline schema 1.1.0 or newer", "upgrade manifest.story_format_version to 1.1.0 or remove the item acquisition fields")
	}
	if !supportsPuzzleFields(manifest.StoryFormatVersion) && hasPuzzleFields(story) {
		add("story", "puzzles require storyline schema 1.2.0 or newer", "upgrade manifest.story_format_version to 1.2.0 or remove the puzzles")
	}
	if hasAcquisitionFields(story) && !minimumGameVersionSupportsAcquisition(manifest.MinimumGameVersion) {
		add("manifest.minimum_game_version", "item pickup and event rewards require game version 1.0.0-rc.1 or newer", "set minimum_game_version to 1.0.0-rc.1 or remove the item acquisition fields")
	}
	manifest.FormatVersion = PackageFormatVersion
	if strings.TrimSpace(manifest.Title) == "" || strings.TrimSpace(manifest.Title) != manifest.Title {
		add("manifest.title", "title is required and must not have surrounding whitespace", "provide a trimmed player-facing title")
	}
	if strings.TrimSpace(manifest.Language) == "" || strings.TrimSpace(manifest.Language) != manifest.Language {
		add("manifest.language", "language is required and must not have surrounding whitespace", "provide a language tag such as en")
	}
	if manifest.StoryID != story.ID {
		add("story.id", "story ID does not match manifest story_id", "use the same UUID in both places")
	}
	if manifest.StoryVersion != story.Version {
		add("story.version", "story version does not match manifest story_version", "use the same SemVer value in both places")
	}
	if manifest.Title != story.Title {
		add("story.title", "story title does not match manifest title", "use the same title in both places")
	}
	if err := game.ValidateStory(story); err != nil {
		var storyError *game.StoryValidationError
		if errors.As(err, &storyError) {
			for _, issue := range storyError.Issues {
				add(issue.Path, issue.Message, issue.SuggestedFix)
			}
		} else {
			add("story", "story validation failed", "correct the storyline data")
		}
	}
	issues = append(issues, validateStoryFlagTargets(story)...)
	referenced := make(map[string]struct{})
	for locationID, location := range story.Locations {
		for _, assetPath := range location.AssetPaths {
			referenced[assetPath] = struct{}{}
			if _, exists := assetPaths[assetPath]; !exists {
				add(fmt.Sprintf("story.locations[%q].asset_paths", locationID), fmt.Sprintf("asset %q was not supplied", assetPath), "supply the image asset or remove the reference")
			}
		}
	}
	for assetPath := range assetPaths {
		if _, exists := referenced[assetPath]; !exists {
			add("assets", fmt.Sprintf("asset %q is not referenced by a location", assetPath), "remove the unused asset or reference it from a scene")
		}
	}
	sort.Slice(issues, func(i, j int) bool {
		if issues[i].Path == issues[j].Path {
			return issues[i].Message < issues[j].Message
		}
		return issues[i].Path < issues[j].Path
	})
	return manifest, story, assets, issues
}

func (l *Library) readPackage(filename, displayName string) (Manifest, game.Storyline, []ValidationIssue) {
	issues := make([]ValidationIssue, 0)
	add := func(message string) {
		issues = append(issues, ValidationIssue{Path: "package", Message: message, SuggestedFix: "re-export the storyline with a supported package format"})
	}
	linkInfo, err := os.Lstat(filename)
	if err != nil || !linkInfo.Mode().IsRegular() || linkInfo.Mode()&os.ModeSymlink != 0 {
		add("package file is not a regular file")
		return Manifest{}, game.Storyline{}, issues
	}
	file, err := os.Open(filename)
	if err != nil {
		add("package file could not be opened")
		return Manifest{}, game.Storyline{}, issues
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(linkInfo, info) || info.Size() <= 0 || info.Size() > MaxPackageBytes {
		add("package is not a regular file within the package size limit")
		return Manifest{}, game.Storyline{}, issues
	}
	packageData, err := io.ReadAll(io.LimitReader(file, MaxPackageBytes+1))
	if err != nil || int64(len(packageData)) != info.Size() {
		add("package file could not be read completely")
		return Manifest{}, game.Storyline{}, issues
	}
	reader, err := zip.NewReader(bytes.NewReader(packageData), int64(len(packageData)))
	if err != nil || len(reader.File) > MaxPackageEntries {
		add("package is not a valid ZIP archive or has too many entries")
		return Manifest{}, game.Storyline{}, issues
	}
	entries := make(map[string][]byte, len(reader.File))
	total := int64(0)
	for _, entry := range reader.File {
		name := entry.Name
		if entry.Flags&1 != 0 || entry.Mode()&os.ModeSymlink != 0 || !safeArchivePath(name) {
			add("package contains an unsafe or encrypted archive entry")
			return Manifest{}, game.Storyline{}, issues
		}
		if _, exists := entries[name]; exists {
			add("package contains duplicate archive paths")
			return Manifest{}, game.Storyline{}, issues
		}
		if name != "manifest.json" && name != "story.json" && !strings.HasPrefix(name, "assets/") {
			add("package contains an unsupported archive entry")
			return Manifest{}, game.Storyline{}, issues
		}
		if entry.UncompressedSize64 > uint64(MaxAssetsTotal+MaxSourceBytes+1<<20) {
			add("package entry exceeds the decompressed size limit")
			return Manifest{}, game.Storyline{}, issues
		}
		total += int64(entry.UncompressedSize64)
		if total > MaxAssetsTotal+MaxSourceBytes+1<<20 {
			add("package exceeds the total decompressed size limit")
			return Manifest{}, game.Storyline{}, issues
		}
		opened, err := entry.Open()
		if err != nil {
			add("package entry could not be read")
			return Manifest{}, game.Storyline{}, issues
		}
		data, readErr := io.ReadAll(io.LimitReader(opened, int64(entry.UncompressedSize64)+1))
		closeErr := opened.Close()
		if readErr != nil || closeErr != nil || uint64(len(data)) != entry.UncompressedSize64 {
			add("package entry is malformed or truncated")
			return Manifest{}, game.Storyline{}, issues
		}
		entries[name] = data
	}
	manifestData, hasManifest := entries["manifest.json"]
	storyData, hasStory := entries["story.json"]
	if !hasManifest || !hasStory || !utf8.Valid(manifestData) || !utf8.Valid(storyData) || checkJSON(string(manifestData)) != nil || checkJSON(string(storyData)) != nil {
		add("package must contain valid UTF-8 manifest.json and story.json")
		return Manifest{}, game.Storyline{}, issues
	}
	var manifest Manifest
	var story game.Storyline
	storyDecoder := json.NewDecoder(bytes.NewReader(storyData))
	storyDecoder.DisallowUnknownFields()
	if json.Unmarshal(manifestData, &manifest) != nil || storyDecoder.Decode(&story) != nil {
		add("manifest or story data does not match the supported schema")
		return Manifest{}, game.Storyline{}, issues
	}
	issues = append(issues, validateAgeAssessments(manifest.AgeAssessments)...)
	packageFormatVersion, packageFormatErr := semver.StrictNewVersion(manifest.FormatVersion)
	if packageFormatErr != nil || packageFormatVersion.Major() != 1 {
		add("package format major version is unsupported")
	}
	if manifest.StoryFormatVersion == "" {
		manifest.StoryFormatVersion = manifest.FormatVersion
	}
	if !supportsStoryFormatVersion(manifest.StoryFormatVersion) {
		add("embedded storyline schema version is unsupported")
	}
	if !supportsCheckFields(manifest.StoryFormatVersion) && hasItemUseChecks(story) {
		add("storyline schema does not support check-bearing item-use rules")
	}
	if !supportsPresentationProfileFields(manifest.StoryFormatVersion) && hasPresentationProfileFields(story) {
		add("storyline schema does not support story presentation profiles or profile events")
	}
	if !supportsScenePerspectiveFields(manifest.StoryFormatVersion) && hasScenePerspectiveFields(story) {
		add("storyline schema does not support spatial relations or scene perspectives")
	}
	if !supportsAcquisitionFields(manifest.StoryFormatVersion) && hasAcquisitionFields(story) {
		add("storyline schema does not support item pickup or event rewards")
	}
	if !supportsPuzzleFields(manifest.StoryFormatVersion) && hasPuzzleFields(story) {
		add("storyline schema does not support puzzles")
	}
	if hasAcquisitionFields(story) && !minimumGameVersionSupportsAcquisition(manifest.MinimumGameVersion) {
		add("item pickup or event rewards require minimum game version 1.0.0-rc.1")
	}
	if _, err := semver.StrictNewVersion(manifest.StoryVersion); err != nil {
		add("story version is not valid SemVer")
	}
	if _, err := semver.StrictNewVersion(manifest.MinimumGameVersion); err != nil {
		add("minimum game version is not valid SemVer")
	} else if compatible, ok := versionAtLeast(l.gameVersion, manifest.MinimumGameVersion); !ok || !compatible {
		add("story requires a newer game version")
	}
	if strings.TrimSpace(manifest.Title) == "" || strings.TrimSpace(manifest.Language) == "" {
		add("manifest title and language are required")
	}
	if !storyIDPattern.MatchString(manifest.StoryID) || !strings.EqualFold(filepath.Ext(displayName), PackageExtension) {
		add("package must have a .wocstory filename and a lowercase UUID v4 story ID")
	}
	if manifest.StoryVersion != story.Version || manifest.StoryID != story.ID || manifest.Title != story.Title {
		add("manifest identity does not match story.json")
	}
	if len(manifest.Files) == 0 || len(manifest.Files) > MaxPackageEntries {
		add("manifest file list is empty or too large")
	}
	listed := make(map[string]FileRecord, len(manifest.Files))
	lastPath := ""
	for _, record := range manifest.Files {
		if validateAssetPath(record.Path) != nil && record.Path != "story.json" {
			add("manifest contains an unsafe file path")
			continue
		}
		if record.Path < lastPath {
			add("manifest file records are not sorted")
		}
		lastPath = record.Path
		if _, exists := listed[record.Path]; exists {
			add("manifest contains duplicate file records")
			continue
		}
		listed[record.Path] = record
	}
	if len(listed) != len(entries)-1 {
		add("manifest file list does not match package entries")
	}
	for name, data := range entries {
		if name == "manifest.json" {
			continue
		}
		record, exists := listed[name]
		if !exists || record.SHA256 != digest(data) {
			add("package content digest does not match manifest")
		}
		if name == "story.json" {
			if record.MediaType != "application/json" || len(data) > MaxSourceBytes {
				add("story.json has an invalid media type or size")
			}
			continue
		}
		if record.MediaType != "image/png" && record.MediaType != "image/jpeg" || len(data) > MaxAssetBytes {
			add("package contains an unsupported asset type or size")
			continue
		}
		if err := validateImage(data, record.MediaType); err != nil {
			add("package contains an invalid image asset")
		}
	}
	for _, location := range story.Locations {
		for _, assetPath := range location.AssetPaths {
			if record, exists := listed[assetPath]; !exists || record.Path == "story.json" {
				add("story references an asset that is not listed in the manifest")
			}
		}
	}
	if err := game.ValidateStory(story); err != nil {
		var storyError *game.StoryValidationError
		if errors.As(err, &storyError) {
			for _, issue := range storyError.Issues {
				issues = append(issues, ValidationIssue{Path: issue.Path, Message: issue.Message, SuggestedFix: issue.SuggestedFix})
			}
		} else {
			add("story validation failed")
		}
	}
	issues = append(issues, validateStoryFlagTargets(story)...)
	sort.Slice(issues, func(i, j int) bool { return issues[i].Path < issues[j].Path })
	if len(issues) == 0 {
		story.PackageData = packageData
	}
	return manifest, story, issues
}

func makePackage(manifest Manifest, story game.Storyline, assets []preparedAsset) ([]byte, []ValidationIssue) {
	storyData, err := json.MarshalIndent(story, "", "  ")
	if err != nil {
		return nil, []ValidationIssue{{Path: "story", Message: "story could not be serialized", SuggestedFix: "correct the story data"}}
	}
	files := []FileRecord{{Path: "story.json", MediaType: "application/json", SHA256: digest(storyData)}}
	assetByPath := make(map[string]preparedAsset, len(assets))
	for _, asset := range assets {
		assetByPath[asset.path] = asset
		files = append(files, FileRecord{Path: asset.path, MediaType: asset.mediaType, SHA256: digest(asset.data)})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	manifest.Files = files
	manifestData, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, []ValidationIssue{{Path: "manifest", Message: "manifest could not be serialized", SuggestedFix: "correct the package metadata"}}
	}
	content := map[string][]byte{"manifest.json": manifestData, "story.json": storyData}
	for name, asset := range assetByPath {
		content[name] = asset.data
	}
	paths := make([]string, 0, len(content))
	for name := range content {
		paths = append(paths, name)
	}
	sort.Strings(paths)
	var output bytes.Buffer
	writer := zip.NewWriter(&output)
	for _, name := range paths {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		header.SetMode(0o600)
		header.SetModTime(packageTimestamp())
		entry, err := writer.CreateHeader(header)
		if err != nil {
			writer.Close()
			return nil, []ValidationIssue{{Path: "package", Message: "archive entry could not be created", SuggestedFix: "retry the import"}}
		}
		if _, err := entry.Write(content[name]); err != nil {
			writer.Close()
			return nil, []ValidationIssue{{Path: "package", Message: "archive entry could not be written", SuggestedFix: "retry the import"}}
		}
	}
	if err := writer.Close(); err != nil || output.Len() > MaxPackageBytes {
		return nil, []ValidationIssue{{Path: "package", Message: "canonical archive is invalid or exceeds 34 MiB", SuggestedFix: "reduce story or asset size"}}
	}
	return output.Bytes(), nil
}

func packageTimestamp() time.Time { return time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC) }

func validateImage(data []byte, mediaType string) error {
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	want := "png"
	if mediaType == "image/jpeg" {
		want = "jpeg"
	}
	if err != nil || format != want || config.Width <= 0 || config.Height <= 0 || config.Width > MaxImageSide || config.Height > MaxImageSide || int64(config.Width)*int64(config.Height) > MaxImagePixels {
		return errors.New("invalid image")
	}
	return nil
}

func validateStoryFlagTargets(story game.Storyline) []ValidationIssue {
	issues := make([]ValidationIssue, 0)
	for locationID, location := range story.Locations {
		for entityIndex, entity := range location.Entities {
			for useIndex, itemUse := range entity.ItemUses {
				if itemUse.QuestFlag == "" {
					continue
				}
				if _, exists := story.QuestFlags[itemUse.QuestFlag]; !exists {
					issues = append(issues, ValidationIssue{
						Path:         fmt.Sprintf("story.locations[%q].entities[%d].item_uses[%d].quest_flag", locationID, entityIndex, useIndex),
						Message:      fmt.Sprintf("quest flag %q is not declared", itemUse.QuestFlag),
						SuggestedFix: "declare the flag in story.quest_flags",
					})
				}
			}
		}
	}
	return issues
}

func hasItemUseChecks(story game.Storyline) bool {
	for _, location := range story.Locations {
		for _, entity := range location.Entities {
			for _, itemUse := range entity.ItemUses {
				if itemUse.Check != nil || itemUse.FailureOutcome != "" {
					return true
				}
			}
		}
	}
	return false
}

func supportsCheckFields(formatVersion string) bool {
	supported, valid := versionAtLeast(formatVersion, "1.0.0")
	return valid && supported
}

func supportsPresentationProfileFields(formatVersion string) bool {
	supported, valid := versionAtLeast(formatVersion, "1.0.0")
	return valid && supported
}

func supportsScenePerspectiveFields(formatVersion string) bool {
	supported, valid := versionAtLeast(formatVersion, "1.0.0")
	return valid && supported
}

func supportsAcquisitionFields(formatVersion string) bool {
	supported, valid := versionAtLeast(formatVersion, "1.1.0")
	return valid && supported
}

func supportsPuzzleFields(formatVersion string) bool {
	supported, valid := versionAtLeast(formatVersion, "1.2.0")
	return valid && supported
}

func hasPuzzleFields(story game.Storyline) bool {
	for _, location := range story.Locations {
		if len(location.Puzzles) != 0 {
			return true
		}
	}
	return false
}

func supportsStoryFormatVersion(formatVersion string) bool {
	schema, err := semver.StrictNewVersion(formatVersion)
	if err != nil {
		return false
	}
	current, err := semver.StrictNewVersion(game.StorylineFormatVersion)
	return err == nil && schema.Major() == current.Major() && !schema.GreaterThan(current)
}

func minimumGameVersionSupportsAcquisition(minimumVersion string) bool {
	supported, valid := versionAtLeast(minimumVersion, "1.0.0-rc.1")
	return valid && supported
}

func hasAcquisitionFields(story game.Storyline) bool {
	if len(story.Events) > 0 {
		return true
	}
	for _, location := range story.Locations {
		for _, entity := range location.Entities {
			if entity.PickupItem != "" || entity.PickupEventID != "" {
				return true
			}
		}
	}
	return false
}

func hasScenePerspectiveFields(story game.Storyline) bool {
	for _, location := range story.Locations {
		if len(location.SpatialRelations) > 0 || len(location.AvailablePerspectives) > 0 {
			return true
		}
	}
	return false
}

func hasPresentationProfileFields(story game.Storyline) bool {
	if len(story.PresentationProfiles) > 0 || story.DefaultPresentationProfileID != "" ||
		story.AllowPresentationProfileSelection || len(story.PresentationProfileTransitions) > 0 {
		return true
	}
	for _, location := range story.Locations {
		if location.EventID != "" {
			return true
		}
		for _, entity := range location.Entities {
			for _, itemUse := range entity.ItemUses {
				if itemUse.EventID != "" {
					return true
				}
			}
		}
	}
	return false
}

func validateAssetPath(name string) error {
	if name == "" || !strings.HasPrefix(name, "assets/") || strings.Contains(name, "\\") || strings.HasPrefix(name, "/") || path.Clean(name) != name || strings.Contains(name, "..") || strings.ContainsRune(name, 0) {
		return errors.New("path must be normalized and remain below assets/")
	}
	return nil
}

func safeArchivePath(name string) bool {
	if name == "manifest.json" || name == "story.json" {
		return true
	}
	return validateAssetPath(name) == nil && !strings.HasSuffix(name, "/")
}

func digest(data []byte) string {
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

func versionAtLeast(current, minimum string) (bool, bool) {
	currentVersion, currentErr := semver.StrictNewVersion(current)
	minimumVersion, minimumErr := semver.StrictNewVersion(minimum)
	if currentErr != nil || minimumErr != nil {
		return false, false
	}
	return currentVersion.Compare(minimumVersion) >= 0, true
}

func checkJSON(source string) error {
	decoder := json.NewDecoder(strings.NewReader(source))
	decoder.UseNumber()
	if err := consumeJSONValue(decoder); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return errors.New("trailing data after JSON value")
	}
	return nil
}

func consumeJSONValue(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return errors.New("invalid JSON")
	}
	delimiter, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delimiter {
	case '{':
		seen := make(map[string]struct{})
		for decoder.More() {
			keyToken, err := decoder.Token()
			key, keyOK := keyToken.(string)
			if err != nil || !keyOK {
				return errors.New("invalid JSON object key")
			}
			if _, exists := seen[key]; exists {
				return fmt.Errorf("duplicate JSON object key %q", key)
			}
			seen[key] = struct{}{}
			if err := consumeJSONValue(decoder); err != nil {
				return err
			}
		}
		if _, err := decoder.Token(); err != nil {
			return errors.New("unterminated JSON object")
		}
	case '[':
		for decoder.More() {
			if err := consumeJSONValue(decoder); err != nil {
				return err
			}
		}
		if _, err := decoder.Token(); err != nil {
			return errors.New("unterminated JSON array")
		}
	default:
		return errors.New("unexpected JSON delimiter")
	}
	return nil
}
