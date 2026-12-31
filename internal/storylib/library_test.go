package storylib

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/PirxDanford/west-of-context/internal/game"
)

const testStoryID = "123e4567-e89b-42d3-a456-426614174000"

func installedTestPackage(library *Library) string {
	return filepath.Join(library.Root(), "unknown-author", "test-story-v1.0.0.wocstory")
}

func testSourceJSON(t *testing.T) string {
	t.Helper()
	document := struct {
		Manifest Manifest       `json:"manifest"`
		Story    game.Storyline `json:"story"`
	}{
		Manifest: Manifest{
			FormatVersion: PackageFormatVersion, StoryID: testStoryID, StoryVersion: "1.0.0",
			Title: "Test Story", Language: "en", MinimumGameVersion: "0.1.0",
		},
		Story: game.Storyline{
			ID: testStoryID, Version: "1.0.0", Title: "Test Story", StartLocation: "room",
			Locations: map[string]game.Location{"room": {ID: "room", Name: "Test Room"}},
		},
	}
	data, err := json.Marshal(document)
	if err != nil {
		t.Fatalf("marshal source: %v", err)
	}
	return string(data)
}

func TestInstallDiscoversAndLoadsCanonicalPackage(t *testing.T) {
	library, err := New(t.TempDir(), "0.1.0")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	installed, err := library.Install(testSourceJSON(t), nil, false)
	if err != nil {
		t.Fatalf("Install() error = %v", err)
	}
	if installed.ID != testStoryID || !installed.Available {
		t.Fatalf("Install() summary = %#v", installed)
	}
	listed := library.List()
	if len(listed.Stories) != 1 || len(listed.Unavailable) != 0 || listed.Stories[0].ID != testStoryID {
		t.Fatalf("List() = %#v", listed)
	}
	loaded, err := library.Get(testStoryID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if loaded.StartLocation != "room" || loaded.Title != "Test Story" {
		t.Fatalf("Get() storyline = %#v", loaded)
	}
	if err := library.Remove(testStoryID); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}
	if got := len(library.List().Stories); got != 0 {
		t.Fatalf("List() after remove found %d stories, want 0", got)
	}
}

func TestGetRejectsSymbolicLinkPackages(t *testing.T) {
	library, err := New(t.TempDir(), "0.1.0")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if _, err := library.Install(testSourceJSON(t), nil, false); err != nil {
		t.Fatalf("Install() error = %v", err)
	}
	packagePath := installedTestPackage(library)
	externalPath := filepath.Join(t.TempDir(), "external.wocstory")
	if err := os.Rename(packagePath, externalPath); err != nil {
		t.Fatalf("Rename(package) error = %v", err)
	}
	if err := os.Symlink(externalPath, packagePath); err != nil {
		t.Skipf("symbolic links are unavailable: %v", err)
	}
	if _, err := library.Get(testStoryID); err == nil {
		t.Fatal("Get() followed a package symlink outside the content root")
	}
}

func TestVersionAtLeastUsesSemVerPrereleaseOrdering(t *testing.T) {
	tests := []struct {
		current string
		minimum string
		want    bool
		valid   bool
	}{
		{current: "0.3.0-alpha.1", minimum: "0.3.0", want: false, valid: true},
		{current: "0.3.0", minimum: "0.3.0-alpha.1", want: true, valid: true},
		{current: "1.0.0-alpha.2", minimum: "1.0.0-alpha.10", want: false, valid: true},
		{current: "1.0.0-", minimum: "1.0.0", valid: false},
	}
	for _, test := range tests {
		got, valid := versionAtLeast(test.current, test.minimum)
		if got != test.want || valid != test.valid {
			t.Errorf("versionAtLeast(%q, %q) = (%v, %v), want (%v, %v)", test.current, test.minimum, got, valid, test.want, test.valid)
		}
	}
}

func TestPreviewRejectsOversizedSourceInvalidUTF8AndUnsafeAssetPath(t *testing.T) {
	library, err := New(t.TempDir(), "0.1.0")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if _, issues := library.Preview(strings.Repeat(" ", MaxSourceBytes+1), nil); len(issues) == 0 {
		t.Fatal("Preview(oversized source) succeeded")
	}
	if _, issues := library.Preview(string([]byte{0xff}), nil); len(issues) == 0 {
		t.Fatal("Preview(invalid UTF-8 source) succeeded")
	}
	unsafeAsset := []AssetInput{{Path: "assets/../outside.png", MediaType: "image/png", DataBase64: "AA=="}}
	if _, issues := library.Preview(testSourceJSON(t), unsafeAsset); len(issues) == 0 {
		t.Fatal("Preview(unsafe asset path) succeeded")
	}
}

func TestGetRejectsDuplicateAndTraversalArchiveEntries(t *testing.T) {
	library, err := New(t.TempDir(), "0.1.0")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	manifest, story, assets, issues := library.prepare(testSourceJSON(t), nil)
	if len(issues) != 0 {
		t.Fatalf("prepare() issues = %#v", issues)
	}
	canonical, issues := makePackage(manifest, story, assets)
	if len(issues) != 0 {
		t.Fatalf("makePackage() issues = %#v", issues)
	}
	reader, err := zip.NewReader(bytes.NewReader(canonical), int64(len(canonical)))
	if err != nil {
		t.Fatalf("open canonical package: %v", err)
	}
	entries := make([]struct {
		name string
		data []byte
	}, 0, len(reader.File))
	for _, file := range reader.File {
		opened, err := file.Open()
		if err != nil {
			t.Fatalf("open archive entry %q: %v", file.Name, err)
		}
		data, readErr := io.ReadAll(opened)
		closeErr := opened.Close()
		if readErr != nil || closeErr != nil {
			t.Fatalf("read archive entry %q: read=%v close=%v", file.Name, readErr, closeErr)
		}
		entries = append(entries, struct {
			name string
			data []byte
		}{name: file.Name, data: data})
	}
	writeArchive := func(name string, values []struct {
		name string
		data []byte
	}) {
		t.Helper()
		var output bytes.Buffer
		writer := zip.NewWriter(&output)
		for _, value := range values {
			entry, err := writer.Create(value.name)
			if err != nil {
				t.Fatalf("create archive entry %q: %v", value.name, err)
			}
			if _, err := entry.Write(value.data); err != nil {
				t.Fatalf("write archive entry %q: %v", value.name, err)
			}
		}
		if err := writer.Close(); err != nil {
			t.Fatalf("close archive: %v", err)
		}
		path := installedTestPackage(library)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, output.Bytes(), 0o600); err != nil {
			t.Fatalf("WriteFile(%s) error = %v", name, err)
		}
		if listed := library.List(); len(listed.Unavailable) != 1 {
			t.Fatalf("List(%s) did not report the invalid package: %#v", name, listed)
		}
		if _, err := library.Get(testStoryID); err == nil {
			t.Fatalf("Get(%s) succeeded", name)
		}
	}

	duplicate := append(append([]struct {
		name string
		data []byte
	}(nil), entries...), entries[0])
	writeArchive("duplicate archive entry", duplicate)
	traversal := append(append([]struct {
		name string
		data []byte
	}(nil), entries...), struct {
		name string
		data []byte
	}{name: "assets/../outside", data: []byte("outside")})
	writeArchive("traversal archive entry", traversal)
}

func TestPackageFormatVersionOneSupportsItemUseChecks(t *testing.T) {
	library, err := New(t.TempDir(), "1.0.0")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	baseStory := game.Storyline{
		ID: testStoryID, Version: "1.0.0", Title: "Test Story", StartLocation: "room",
		Locations: map[string]game.Location{"room": {ID: "room", Name: "Test Room"}},
	}
	manifest := func(formatVersion string) Manifest {
		return Manifest{
			FormatVersion: formatVersion, StoryID: testStoryID, StoryVersion: "1.0.0",
			Title: "Test Story", Language: "en", MinimumGameVersion: "1.0.0",
		}
	}
	writePackage := func(formatVersion string, story game.Storyline) {
		t.Helper()
		data, issues := makePackage(manifest(formatVersion), story, nil)
		if len(issues) != 0 {
			t.Fatalf("makePackage(%s) issues = %#v", formatVersion, issues)
		}
		path := installedTestPackage(library)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatalf("WriteFile(package) error = %v", err)
		}
	}

	writePackage("1.0.0", baseStory)
	if _, err := library.Get(testStoryID); err != nil {
		t.Fatalf("Get(1.0 package without checks) error = %v", err)
	}

	checkedStory := baseStory
	checkedStory.Locations = map[string]game.Location{
		"room": {
			ID: "room", Name: "Test Room",
			Entities: []game.Entity{{
				ID: "lock", Name: "Test Lock", Visible: true,
				ItemUses: []game.ItemUse{{
					Item: "key", Outcome: "The lock opens.", FailureOutcome: "The lock resists; try again.",
					Check: &game.CheckSpec{
						RuleID: "test-lock-check", DiceSides: []uint32{20}, Selection: game.RollSelectionSum,
						Target: 8, Operator: game.CheckGreaterThanOrEqual, Disclosure: game.RollDisclosurePublic,
					},
				}},
			}},
		},
	}
	writePackage("1.0.0", checkedStory)
	if _, err := library.Get(testStoryID); err != nil {
		t.Fatalf("Get(1.0 package with check fields) error = %v", err)
	}

	writePackage("1.1.0", checkedStory)
	if _, err := library.Get(testStoryID); err != nil {
		t.Fatalf("Get(1.1 package with check fields) error = %v", err)
	}
}

func TestPackageFormatVersionOneSupportsScenePerspectives(t *testing.T) {
	library, err := New(t.TempDir(), "1.0.0")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	story := game.Storyline{
		ID: testStoryID, Version: "1.0.0", Title: "Test Story", StartLocation: "room",
		Locations: map[string]game.Location{
			"room": {
				ID: "room", Name: "Test Room",
				Entities: []game.Entity{
					{ID: "lamp", Name: "Lamp", Visible: true},
					{ID: "clock", Name: "Clock", Visible: true},
				},
				SpatialRelations:      []game.SpatialRelation{{SubjectID: "lamp", Relation: "behind", ObjectID: "clock"}},
				AvailablePerspectives: []game.ScenePerspective{{ID: "doorway", Label: "From the doorway"}},
			},
		},
	}
	makeAndWritePackage := func(formatVersion string) {
		t.Helper()
		manifest := Manifest{
			FormatVersion: formatVersion, StoryID: testStoryID, StoryVersion: "1.0.0",
			Title: "Test Story", Language: "en", MinimumGameVersion: "1.0.0",
		}
		data, issues := makePackage(manifest, story, nil)
		if len(issues) != 0 {
			t.Fatalf("makePackage(%s) issues = %#v", formatVersion, issues)
		}
		path := installedTestPackage(library)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatalf("WriteFile(package) error = %v", err)
		}
	}

	makeAndWritePackage("1.0.0")
	loaded, err := library.Get(testStoryID)
	if err != nil {
		t.Fatalf("Get(1.0 package with scene perspectives) error = %v", err)
	}
	if len(loaded.Locations["room"].SpatialRelations) != 1 || len(loaded.Locations["room"].AvailablePerspectives) != 1 {
		t.Fatalf("loaded scene annotations = %#v, want relation and perspective", loaded.Locations["room"])
	}
}

func TestItemAcquisitionRequiresStoryAndGameVersionSupport(t *testing.T) {
	library, err := New(t.TempDir(), game.CurrentGameVersion)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	story := game.Storyline{
		ID: testStoryID, Version: "1.0.0", Title: "Test Story", StartLocation: "room",
		Locations: map[string]game.Location{
			"room": {
				ID: "room", Name: "Test Room",
				Entities: []game.Entity{{
					ID: "relic", Name: "Relic", Visible: true, PickupItem: "relic", PickupEventID: "relic-found",
				}},
			},
		},
		Events: map[string]game.StoryEvent{"relic-found": {GrantItems: []string{"shard"}}},
	}
	source := func(storyFormatVersion, minimumGameVersion string) string {
		t.Helper()
		data, err := json.Marshal(map[string]any{
			"manifest": Manifest{
				FormatVersion: PackageFormatVersion, StoryFormatVersion: storyFormatVersion,
				StoryID: testStoryID, StoryVersion: "1.0.0", Title: "Test Story",
				Language: "en", MinimumGameVersion: minimumGameVersion,
			},
			"story": story,
		})
		if err != nil {
			t.Fatalf("marshal source: %v", err)
		}
		return string(data)
	}

	if _, issues := library.Preview(source("1.0.0", game.CurrentGameVersion), nil); len(issues) == 0 {
		t.Fatal("Preview(schema 1.0 with item acquisition) succeeded")
	}
	if _, issues := library.Preview(source("1.1.0", "1.0.0-rc.0"), nil); len(issues) == 0 {
		t.Fatal("Preview(game before item acquisition) succeeded")
	}
	if _, issues := library.Preview(source("1.3.0", game.CurrentGameVersion), nil); len(issues) == 0 {
		t.Fatal("Preview(future story schema) succeeded")
	}
	if _, issues := library.Install(source("1.1.0", game.CurrentGameVersion), nil, false); issues != nil {
		t.Fatalf("Install(schema and game with item acquisition) error = %v", issues)
	}
	if _, err := library.Get(testStoryID); err != nil {
		t.Fatalf("Get(valid item acquisition package) error = %v", err)
	}

	manifest := Manifest{
		FormatVersion: PackageFormatVersion, StoryFormatVersion: "1.1.0",
		StoryID: testStoryID, StoryVersion: "1.0.0", Title: "Test Story",
		Language: "en", MinimumGameVersion: "1.0.0-rc.0",
	}
	packageBytes, issues := makePackage(manifest, story, nil)
	if len(issues) != 0 {
		t.Fatalf("makePackage(invalid minimum game version) issues = %#v", issues)
	}
	if err := os.WriteFile(installedTestPackage(library), packageBytes, 0o600); err != nil {
		t.Fatalf("WriteFile(invalid package) error = %v", err)
	}
	if _, err := library.Get(testStoryID); err == nil {
		t.Fatal("Get(package declaring an insufficient minimum game version) succeeded")
	}
}

func TestBrassMeridianExampleUsesSupportedVersions(t *testing.T) {
	library, err := New(t.TempDir(), game.CurrentGameVersion)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	filename := filepath.Join("..", "..", "examples", "the-brass-meridian-v1.1.0.wocstory")
	document, err := library.OpenPackageFile(filename)
	if err != nil {
		t.Fatalf("OpenPackageFile(example) error = %v", err)
	}
	if !supportsStoryFormatVersion(document.Manifest.StoryFormatVersion) || document.Manifest.MinimumGameVersion != game.CurrentGameVersion {
		t.Fatalf("example versions = schema %q, minimum game %q", document.Manifest.StoryFormatVersion, document.Manifest.MinimumGameVersion)
	}
	if len(document.Story.Locations) != 90 || len(document.Story.Events) == 0 {
		t.Fatalf("example story has %d locations and %d events, want 90 locations and events", len(document.Story.Locations), len(document.Story.Events))
	}
}

func TestPackageAndStorySchemaVersionsAreIndependent(t *testing.T) {
	library, err := New(t.TempDir(), "1.0.0")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	source := map[string]any{
		"manifest": map[string]any{
			"format_version": "1.0.0", "story_format_version": "1.0.0",
			"story_id": testStoryID, "story_version": "1.0.0", "title": "Test Story",
			"language": "en", "minimum_game_version": "1.0.0",
		},
		"story": map[string]any{
			"id": testStoryID, "version": "1.0.0", "title": "Test Story", "start_location": "room",
			"locations": map[string]any{"room": map[string]any{
				"id": "room", "name": "Test Room",
				"entities": []any{
					map[string]any{"id": "lamp", "name": "Lamp", "visible": true},
					map[string]any{"id": "clock", "name": "Clock", "visible": true},
				},
				"spatial_relations": []any{map[string]any{"subject_id": "lamp", "relation": "behind", "object_id": "clock"}},
			}},
		},
	}
	sourceJSON, err := json.Marshal(source)
	if err != nil {
		t.Fatalf("marshal source: %v", err)
	}
	if _, err := library.Install(string(sourceJSON), nil, false); err != nil {
		t.Fatalf("Install(container 1.0, story schema 1.0) error = %v", err)
	}
	loaded, err := library.Get(testStoryID)
	if err != nil {
		t.Fatalf("Get(container 1.0, story schema 1.0) error = %v", err)
	}
	if len(loaded.Locations["room"].SpatialRelations) != 1 {
		t.Fatalf("loaded spatial relations = %#v, want schema 1.3 relation", loaded.Locations["room"].SpatialRelations)
	}
	manifest, story, assets, issues := library.prepare(string(sourceJSON), nil)
	if len(issues) != 0 {
		t.Fatalf("prepare source issues = %#v", issues)
	}
	manifest.FormatVersion = "1.0.0"
	containerOne, issues := makePackage(manifest, story, assets)
	if len(issues) != 0 {
		t.Fatalf("makePackage(container 1.0, story schema 1.0) issues = %#v", issues)
	}
	packagePath := installedTestPackage(library)
	if err := os.WriteFile(packagePath, containerOne, 0o600); err != nil {
		t.Fatalf("WriteFile(independent-version package) error = %v", err)
	}
	if _, err := library.Get(testStoryID); err != nil {
		t.Fatalf("Get(container 1.0, story schema 1.0) error = %v", err)
	}
}

func TestPreviewRejectsDuplicateKeysAndInstallPreservesPreviousPackage(t *testing.T) {
	library, err := New(t.TempDir(), "0.1.0")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	source := testSourceJSON(t)
	if _, err := library.Install(source, nil, false); err != nil {
		t.Fatalf("initial Install() error = %v", err)
	}
	duplicateKeySource := strings.Replace(source, `"title":"Test Story"`, `"title":"Test Story","title":"Overridden"`, 1)
	if _, issues := library.Preview(duplicateKeySource, nil); len(issues) == 0 || !strings.Contains(issues[0].Message, "duplicate") {
		t.Fatalf("Preview(duplicate key) issues = %#v", issues)
	}
	invalid := strings.Replace(source, `"start_location":"room"`, `"start_location":"missing"`, 1)
	if _, err := library.Install(invalid, nil, true); err == nil {
		t.Fatal("Install(invalid replacement) succeeded")
	}
	loaded, err := library.Get(testStoryID)
	if err != nil || loaded.StartLocation != "room" {
		t.Fatalf("existing package after failed replacement = %#v, error = %v", loaded, err)
	}
}

func TestInstallDirectoryReadsSourceJSON(t *testing.T) {
	library, err := New(t.TempDir(), "0.1.0")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	sourceDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(sourceDir, "source.json"), []byte(testSourceJSON(t)), 0o600); err != nil {
		t.Fatalf("WriteFile(source.json) error = %v", err)
	}
	installed, err := library.InstallDirectory(sourceDir, false)
	if err != nil {
		t.Fatalf("InstallDirectory() error = %v", err)
	}
	if installed.ID != testStoryID {
		t.Fatalf("InstallDirectory() story ID = %q, want %q", installed.ID, testStoryID)
	}
	if _, err := library.Get(testStoryID); err != nil {
		t.Fatalf("Get() after directory import error = %v", err)
	}
}

func TestImageAssetRoundTripsWithManifestDigest(t *testing.T) {
	library, err := New(t.TempDir(), "0.1.0")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	var source struct {
		Manifest Manifest       `json:"manifest"`
		Story    game.Storyline `json:"story"`
	}
	if err := json.Unmarshal([]byte(testSourceJSON(t)), &source); err != nil {
		t.Fatalf("decode test source: %v", err)
	}
	location := source.Story.Locations["room"]
	location.AssetPaths = []string{"assets/room.png"}
	source.Story.Locations["room"] = location
	sourceJSON, err := json.Marshal(source)
	if err != nil {
		t.Fatalf("marshal asset source: %v", err)
	}
	imageData := image.NewRGBA(image.Rect(0, 0, 2, 2))
	imageData.Set(0, 0, color.RGBA{R: 40, G: 80, B: 120, A: 255})
	var encodedImage bytes.Buffer
	if err := png.Encode(&encodedImage, imageData); err != nil {
		t.Fatalf("encode PNG: %v", err)
	}
	assets := []AssetInput{{Path: "assets/room.png", MediaType: "image/png", DataBase64: base64.StdEncoding.EncodeToString(encodedImage.Bytes())}}
	if _, issues := library.Preview(string(sourceJSON), assets); len(issues) != 0 {
		t.Fatalf("Preview(asset source) issues = %#v", issues)
	}
	if _, err := library.Install(string(sourceJSON), assets, false); err != nil {
		t.Fatalf("Install(asset source) error = %v", err)
	}
	loaded, err := library.Get(testStoryID)
	if err != nil {
		t.Fatalf("Get(asset package) error = %v", err)
	}
	if len(loaded.Locations["room"].AssetPaths) != 1 || loaded.Locations["room"].AssetPaths[0] != "assets/room.png" {
		t.Fatalf("loaded location asset paths = %v", loaded.Locations["room"].AssetPaths)
	}
	engine := game.NewEngine("0.1.0")
	mismatched := loaded
	mismatched.Title = "Different Story"
	if _, err := engine.StartGame(mismatched); err == nil {
		t.Fatal("StartGame() accepted a story that differs from its package")
	}
	started, err := engine.StartGame(loaded)
	if err != nil {
		t.Fatalf("StartGame() error = %v", err)
	}
	loaded.PackageData[0] ^= 0xff
	if err := library.Remove(testStoryID); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}
	save, err := engine.ExportSave(started.ID)
	if err != nil {
		t.Fatalf("ExportSave() error = %v", err)
	}
	var envelope struct {
		Payload struct {
			StoryPackage []byte `json:"story_package"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(save, &envelope); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(envelope.Payload.StoryPackage), int64(len(envelope.Payload.StoryPackage)))
	if err != nil {
		t.Fatalf("saved story package: %v", err)
	}
	foundImage := false
	for _, entry := range archive.File {
		if entry.Name != "assets/room.png" {
			continue
		}
		file, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(file)
		if closeErr := file.Close(); err != nil || closeErr != nil {
			t.Fatalf("read saved image: %v; close: %v", err, closeErr)
		}
		foundImage = bytes.Equal(data, encodedImage.Bytes())
	}
	if !foundImage {
		t.Fatal("save did not retain the original story image")
	}
	restoredEngine := game.NewEngine("0.1.0")
	restored, err := restoredEngine.ImportSave(save)
	if err != nil {
		t.Fatalf("ImportSave() without installed package: %v", err)
	}
	reexported, err := restoredEngine.ExportSave(restored.ID)
	if err != nil {
		t.Fatal(err)
	}
	var restoredEnvelope struct {
		Payload struct {
			StoryPackage []byte `json:"story_package"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(reexported, &restoredEnvelope); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(restoredEnvelope.Payload.StoryPackage, envelope.Payload.StoryPackage) {
		t.Fatal("restored save did not preserve the original story package")
	}
}

func TestPackageBytesAreDeterministicAndDiscoveryIsShallow(t *testing.T) {
	library, err := New(t.TempDir(), "0.1.0")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	manifest, story, assets, issues := library.prepare(testSourceJSON(t), nil)
	if len(issues) != 0 {
		t.Fatalf("prepare() issues = %#v", issues)
	}
	first, issues := makePackage(manifest, story, assets)
	if len(issues) != 0 {
		t.Fatalf("makePackage(first) issues = %#v", issues)
	}
	second, issues := makePackage(manifest, story, assets)
	if len(issues) != 0 {
		t.Fatalf("makePackage(second) issues = %#v", issues)
	}
	if string(first) != string(second) {
		t.Fatal("identical source produced different package bytes")
	}
	if err := os.MkdirAll(filepath.Join(library.Root(), "nested", "deeper"), 0o700); err != nil {
		t.Fatalf("Mkdir(nested) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(library.Root(), "nested", "deeper", testStoryID+PackageExtension), first, 0o600); err != nil {
		t.Fatalf("WriteFile(nested package) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(library.Root(), "root"+PackageExtension), first, 0o600); err != nil {
		t.Fatalf("WriteFile(root package) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(library.Root(), "nested", "broken"+PackageExtension), []byte("not a zip"), 0o600); err != nil {
		t.Fatalf("WriteFile(broken package) error = %v", err)
	}
	listed := library.List()
	if len(listed.Stories) != 0 || len(listed.Unavailable) != 1 {
		t.Fatalf("List() = %#v, want only the broken author-folder package reported unavailable", listed)
	}
}

func TestBrassboundEscapeRequiresBothRiddlesAndOpensFinalExit(t *testing.T) {
	library, err := New(t.TempDir(), game.CurrentGameVersion)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if err := library.SeedDefault(); err != nil {
		t.Fatalf("SeedDefault() error = %v", err)
	}
	story, err := library.Get(DefaultStoryID)
	if err != nil {
		t.Fatalf("Get(default story) error = %v", err)
	}
	story.PackageData = nil
	roomTwo := story.Locations["room-2"]
	checkFound := false
	for entityIndex := range roomTwo.Entities {
		if roomTwo.Entities[entityIndex].ID != "pressure_wheel" {
			continue
		}
		for useIndex := range roomTwo.Entities[entityIndex].ItemUses {
			itemUse := &roomTwo.Entities[entityIndex].ItemUses[useIndex]
			if itemUse.Item == "ratchet_key" {
				if itemUse.Check == nil || itemUse.Check.Target != 8 {
					t.Fatalf("pressure wheel check = %#v, want authored public d20 target 8", itemUse.Check)
				}
				deterministicCheck := *itemUse.Check
				deterministicCheck.Target = 1
				itemUse.Check = &deterministicCheck
				checkFound = true
			}
		}
	}
	if !checkFound {
		t.Fatal("Brassbound story has no ratchet-key pressure wheel check")
	}
	story.Locations["room-2"] = roomTwo
	roomThreeStart := story
	roomThreeStart.StartLocation = "room-3"
	blockedEngine := game.NewEngine("1.0.0")
	blockedGame, err := blockedEngine.StartGame(roomThreeStart)
	if err != nil {
		t.Fatalf("StartGame(room 3 prerequisite check) error = %v", err)
	}
	blocked, err := blockedEngine.UseItem(blockedGame.ID, "tuning_fork", "resonance_riddle", game.VerbosityNormal)
	if err != nil || blocked.Status != game.ActionRejected || blocked.ReasonCode != "puzzle_locked" {
		t.Fatalf("UseItem(room 3 riddle without room 1 solution) = %#v, error = %v", blocked, err)
	}
	engine := game.NewEngine("1.0.0")
	started, err := engine.StartGame(story)
	if err != nil {
		t.Fatalf("StartGame() error = %v", err)
	}
	gameID := started.ID
	startContext, err := engine.GetGameContext(gameID)
	if err != nil || startContext.PresentationProfile == nil || startContext.PresentationProfile.ID != "storybook" {
		t.Fatalf("initial presentation profile = %#v, error = %v", startContext.PresentationProfile, err)
	}

	if result, err := engine.Move(gameID, "east", game.VerbosityNormal); err != nil || result.Status != game.ActionRejected || result.ReasonCode != "exit_locked" {
		t.Fatalf("Move(to room 2 before opening door) = %#v, error = %v", result, err)
	}
	if result, err := engine.UseItem(gameID, "blackened_glass", "shadow_inscription", game.VerbosityNormal); err != nil || result.Status != game.ActionApplied {
		t.Fatalf("UseItem(solve room 1 riddle) = %#v, error = %v", result, err)
	}
	if result, err := engine.UseItem(gameID, "ratchet_key", "room2_door", game.VerbosityNormal); err != nil || result.Status != game.ActionApplied {
		t.Fatalf("UseItem(open room 2 door) = %#v, error = %v", result, err)
	}
	if result, err := engine.Move(gameID, "east", game.VerbosityNormal); err != nil || result.Status != game.ActionApplied {
		t.Fatalf("Move(to room 2) = %#v, error = %v", result, err)
	}
	if result, err := engine.UseItem(gameID, "brass_key", "room3_door", game.VerbosityNormal); err != nil || result.Status != game.ActionRejected || result.ReasonCode != "puzzle_locked" {
		t.Fatalf("UseItem(open room 3 door before balancing pressure) = %#v, error = %v", result, err)
	}
	if result, err := engine.UseItem(gameID, "ratchet_key", "pressure_wheel", game.VerbosityNormal); err != nil || result.Status != game.ActionApplied || len(result.Checks) != 1 || !result.Checks[0].Passed {
		t.Fatalf("UseItem(balance pressure) = %#v, error = %v", result, err)
	}
	if result, err := engine.UseItem(gameID, "brass_key", "room3_door", game.VerbosityNormal); err != nil || result.Status != game.ActionApplied {
		t.Fatalf("UseItem(open room 3 door) = %#v, error = %v", result, err)
	}
	if result, err := engine.Move(gameID, "north", game.VerbosityNormal); err != nil || result.Status != game.ActionApplied {
		t.Fatalf("Move(to room 3) = %#v, error = %v", result, err)
	}
	roomThreeContext, err := engine.GetGameContext(gameID)
	if err != nil || roomThreeContext.PresentationProfile == nil || roomThreeContext.PresentationProfile.ID != "cinematic" {
		t.Fatalf("profile after entering Room 3 = %#v, error = %v", roomThreeContext.PresentationProfile, err)
	}
	if result, err := engine.UseItem(gameID, "brass_key", "exit_door", game.VerbosityNormal); err != nil || result.Status != game.ActionRejected || result.ReasonCode != "puzzle_locked" {
		t.Fatalf("UseItem(exit before solving bell) = %#v, error = %v", result, err)
	}
	if result, err := engine.UseItem(gameID, "tuning_fork", "resonance_riddle", game.VerbosityNormal); err != nil || result.Status != game.ActionApplied {
		t.Fatalf("UseItem(solve room 3 riddle after room 1) = %#v, error = %v", result, err)
	}
	if result, err := engine.UseItem(gameID, "brass_key", "exit_door", game.VerbosityNormal); err != nil || result.Status != game.ActionApplied || !strings.Contains(result.Outcome, "You win") {
		t.Fatalf("UseItem(open final exit) = %#v, error = %v", result, err)
	}
	if result, err := engine.Move(gameID, "out", game.VerbosityNormal); err != nil || result.Status != game.ActionApplied {
		t.Fatalf("Move(outside) = %#v, error = %v", result, err)
	}
	context, err := engine.GetGameContext(gameID)
	if err != nil || context.Location.ID != "outside" {
		t.Fatalf("GetGameContext() location = %#v, error = %v", context.Location, err)
	}
}

func TestDemoLampSolutionsRemainConsistentInEitherOrder(t *testing.T) {
	library, err := New(t.TempDir(), game.CurrentGameVersion)
	if err != nil {
		t.Fatal(err)
	}
	if err := library.SeedDefault(); err != nil {
		t.Fatal(err)
	}
	story, err := library.Get(DefaultDemoStoryID)
	if err != nil {
		t.Fatal(err)
	}
	for _, keyFirst := range []bool{true, false} {
		name := "riddle then key"
		if keyFirst {
			name = "key then riddle"
		}
		t.Run(name, func(t *testing.T) {
			engine := game.NewEngine(game.CurrentGameVersion)
			started, err := engine.StartGame(story)
			if err != nil {
				t.Fatal(err)
			}
			useKey := func() {
				t.Helper()
				result, err := engine.UseItem(started.ID, "key", "lamp", game.VerbosityNormal)
				if err != nil || result.Status != game.ActionApplied {
					t.Fatalf("use key = %#v, %v", result, err)
				}
			}
			answer := func(value string) game.ActionResult {
				t.Helper()
				result, err := engine.AnswerPuzzle(started.ID, "lamp_riddle", value, game.VerbosityNormal)
				if err != nil || result.Status != game.ActionApplied {
					t.Fatalf("answer riddle = %#v, %v", result, err)
				}
				return result
			}
			if keyFirst {
				useKey()
				failure := answer("shadow")
				if strings.Contains(strings.ToLower(failure.Outcome), "dark") || strings.Contains(strings.ToLower(failure.Outcome), "use the key") {
					t.Fatalf("wrong answer contradicts the lit lamp or consumed key: %q", failure.Outcome)
				}
			} else {
				answer("light")
			}
			context, err := engine.GetGameContext(started.ID)
			if err != nil {
				t.Fatal(err)
			}
			if len(context.Location.Entities) != 1 || strings.Contains(strings.ToLower(context.Location.Entities[0].Description), "dark") {
				t.Fatalf("lit lamp description = %#v", context.Location.Entities)
			}
			if len(context.Location.Puzzles) != 1 || context.Location.Puzzles[0].Solved == keyFirst {
				t.Fatalf("riddle progress after first solution = %#v", context.Location.Puzzles)
			}
			if keyFirst {
				answer("light")
			} else {
				useKey()
			}
			context, err = engine.GetGameContext(started.ID)
			if err != nil || len(context.Location.Puzzles) != 1 || !context.Location.Puzzles[0].Solved ||
				slices.Contains(context.Inventory, "key") || len(context.Journal) != 2 || context.Journal[1] != "The lamp is lit." {
				t.Fatalf("state after both solutions = %#v, %v", context, err)
			}
		})
	}
}

func TestSeedDefaultInstallsNewVersionsWithoutReplacingOldOnes(t *testing.T) {
	library, err := New(t.TempDir(), game.CurrentGameVersion)
	if err != nil {
		t.Fatal(err)
	}
	source, err := defaultStories.ReadFile("defaults/demo-story.json")
	if err != nil {
		t.Fatal(err)
	}
	var old PackageDocument
	if err := json.Unmarshal(source, &old); err != nil {
		t.Fatal(err)
	}
	old.Manifest.StoryVersion = "1.0.0"
	old.Story.Version = "1.0.0"
	hall := old.Story.Locations["hall"]
	hall.Description = "An older, customized hall."
	old.Story.Locations["hall"] = hall
	if _, err := library.InstallDocument(old, false); err != nil {
		t.Fatal(err)
	}
	oldPath := filepath.Join(library.Root(), "example", "demo-story-v1.0.0.wocstory")
	before, err := os.ReadFile(oldPath)
	if err != nil {
		t.Fatal(err)
	}
	oldStory, err := library.GetVersion(DefaultDemoStoryID, "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	engine := game.NewEngine(game.CurrentGameVersion)
	started, err := engine.StartGame(oldStory)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := engine.ExportSave(started.ID)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := library.SeedDefault(); err != nil {
			t.Fatalf("SeedDefault() call %d: %v", i+1, err)
		}
	}
	after, err := os.ReadFile(oldPath)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("old package was changed: %v", err)
	}
	latest, err := library.Get(DefaultDemoStoryID)
	if err != nil || latest.Version != "1.1.1" {
		t.Fatalf("latest story = %#v, %v", latest, err)
	}
	restored, err := engine.ImportSave(saved)
	if err != nil {
		t.Fatalf("restore older save: %v", err)
	}
	context, err := engine.GetGameContext(restored.ID)
	if err != nil || context.StoryVersion != "1.0.0" || context.Location.Description != hall.Description {
		t.Fatalf("restored old story = %#v, %v", context, err)
	}
	if got := len(library.List().Stories); got != 5 {
		t.Fatalf("listed %d stories, want four current versions and the older demo", got)
	}
	currentPath := filepath.Join(library.Root(), "example", "demo-story-v1.1.1.wocstory")
	current, err := library.OpenPackageFile(currentPath)
	if err != nil {
		t.Fatal(err)
	}
	customHall := current.Story.Locations["hall"]
	customHall.Description = "A customized current hall."
	current.Story.Locations["hall"] = customHall
	if _, err := library.InstallDocument(current, true); err != nil {
		t.Fatal(err)
	}
	if err := library.SeedDefault(); err != nil {
		t.Fatal(err)
	}
	currentStory, err := library.Get(DefaultDemoStoryID)
	if err != nil || currentStory.Locations["hall"].Description != customHall.Description {
		t.Fatalf("current installed version was replaced: %#v, %v", currentStory, err)
	}
}

func TestBrassboundEscapeAcceptsSpokenAnswers(t *testing.T) {
	library, err := New(t.TempDir(), game.CurrentGameVersion)
	if err != nil {
		t.Fatal(err)
	}
	if err := library.SeedDefault(); err != nil {
		t.Fatal(err)
	}
	story, err := library.Get(DefaultStoryID)
	if err != nil {
		t.Fatal(err)
	}
	story.PackageData = nil
	room := story.Locations["room-2"]
	for i := range room.Entities {
		if room.Entities[i].ID == "pressure_wheel" {
			room.Entities[i].ItemUses[0].Check.Target = 1
		}
	}
	story.Locations["room-2"] = room
	engine := game.NewEngine(game.CurrentGameVersion)
	started, err := engine.StartGame(story)
	if err != nil {
		t.Fatal(err)
	}
	id := started.ID
	steps := []struct {
		name string
		run  func() (game.ActionResult, error)
	}{
		{"first answer", func() (game.ActionResult, error) {
			return engine.AnswerPuzzle(id, "shadow_riddle", "shadow", game.VerbosityNormal)
		}},
		{"open bulkhead", func() (game.ActionResult, error) {
			return engine.UseItem(id, "ratchet_key", "room2_door", game.VerbosityNormal)
		}},
		{"enter gallery", func() (game.ActionResult, error) { return engine.Move(id, "east", game.VerbosityNormal) }},
		{"balance pressure", func() (game.ActionResult, error) {
			return engine.UseItem(id, "ratchet_key", "pressure_wheel", game.VerbosityNormal)
		}},
		{"open north door", func() (game.ActionResult, error) {
			return engine.UseItem(id, "brass_key", "room3_door", game.VerbosityNormal)
		}},
		{"enter egress", func() (game.ActionResult, error) { return engine.Move(id, "north", game.VerbosityNormal) }},
		{"bell answer", func() (game.ActionResult, error) {
			return engine.AnswerPuzzle(id, "silent_bell", "shadow", game.VerbosityNormal)
		}},
		{"open exit", func() (game.ActionResult, error) {
			return engine.UseItem(id, "brass_key", "exit_door", game.VerbosityNormal)
		}},
		{"escape", func() (game.ActionResult, error) { return engine.Move(id, "out", game.VerbosityNormal) }},
	}
	for _, step := range steps {
		result, err := step.run()
		if err != nil || result.Status != game.ActionApplied || strings.HasPrefix(result.Outcome, "Incorrect.") {
			t.Fatalf("%s = %#v, %v", step.name, result, err)
		}
	}
	context, err := engine.GetGameContext(id)
	if err != nil || context.Location.ID != "outside" {
		t.Fatalf("escape location = %#v, %v", context.Location, err)
	}
}

func TestExamplePuzzles(t *testing.T) {
	library, err := New(t.TempDir(), game.CurrentGameVersion)
	if err != nil {
		t.Fatal(err)
	}
	if err := library.SeedDefault(); err != nil {
		t.Fatal(err)
	}
	meridian, err := library.OpenPackageFile(filepath.Join("..", "..", "examples", "the-brass-meridian-v1.1.0.wocstory"))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, storyID, location, puzzle, wrong, correct, change, reward string
	}{
		{"demo lamp", DefaultDemoStoryID, "hall", "lamp_riddle", "darkness", "light", "quest_flag:lamp_lit", ""},
		{"first escape riddle", DefaultStoryID, "room-1", "shadow_riddle", "glass", "a shadow", "quest_flag:room1_riddle_solved", ""},
		{"silent bell", DefaultStoryID, "room-3", "silent_bell", "light", "shadow", "quest_flag:room3_riddle_solved", ""},
		{"phasing review", DecayOrbitStoryID, "m_ops", "phasing_review", "A higher orbit", "A lower orbit", "", ""},
		{"crypt inscription", DawnbellStoryID, "c_crypt", "blind_your_ears", "A salt charm", "Wax plugs", "", ""},
		{"listening vault", "", "humming_below_07", "listening_hour", "At noon", "Just before dawn", "", "dawn_token"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			story := meridian.Story
			if tt.storyID != "" {
				story, err = library.Get(tt.storyID)
				if err != nil {
					t.Fatal(err)
				}
			}
			story.PackageData = nil
			story.StartLocation = tt.location
			engine := game.NewEngine(game.CurrentGameVersion)
			started, err := engine.StartGame(story)
			if err != nil {
				t.Fatal(err)
			}
			wrong, err := engine.AnswerPuzzle(started.ID, tt.puzzle, tt.wrong, game.VerbosityNormal)
			if err != nil || wrong.Status != game.ActionApplied || !strings.HasPrefix(wrong.Outcome, "Incorrect.") || slices.Contains(wrong.Changes, tt.change) {
				t.Fatalf("wrong answer = %#v, %v", wrong, err)
			}
			hint, err := engine.RequestPuzzleHint(started.ID, tt.puzzle, game.VerbosityNormal)
			if err != nil || hint.Status != game.ActionApplied || hint.Outcome == "" {
				t.Fatalf("hint = %#v, %v", hint, err)
			}
			correct, err := engine.AnswerPuzzle(started.ID, tt.puzzle, tt.correct, game.VerbosityNormal)
			if err != nil || correct.Status != game.ActionApplied || !strings.HasPrefix(correct.Outcome, "Correct.") || tt.change != "" && !slices.Contains(correct.Changes, tt.change) {
				t.Fatalf("correct answer = %#v, %v", correct, err)
			}
			context, err := engine.GetGameContext(started.ID)
			if err != nil || len(context.Location.Puzzles) != 1 || !context.Location.Puzzles[0].Solved || context.Location.Puzzles[0].Attempts != 2 || len(context.Journal) <= len(story.Journal) {
				t.Fatalf("puzzle context = %#v, %v", context, err)
			}
			if tt.reward != "" && !slices.Contains(context.Inventory, tt.reward) {
				t.Fatalf("missing reward %q in %v", tt.reward, context.Inventory)
			}
			repeat, err := engine.AnswerPuzzle(started.ID, tt.puzzle, tt.correct, game.VerbosityNormal)
			if err != nil || repeat.Status != game.ActionRejected {
				t.Fatalf("repeated answer = %#v, %v", repeat, err)
			}
		})
	}
}

func TestDecayOrbitUsesArgoManualForDeorbit(t *testing.T) {
	library, err := New(t.TempDir(), game.CurrentGameVersion)
	if err != nil {
		t.Fatal(err)
	}
	if err := library.SeedDefault(); err != nil {
		t.Fatal(err)
	}
	story, err := library.Get(DecayOrbitStoryID)
	if err != nil {
		t.Fatal(err)
	}
	story.PackageData = nil
	story.StartLocation = "k_cabin"
	story.Inventory = append(story.Inventory, "argo_manual", "burn_card")
	story.QuestFlags["argo_hatch_open"] = true
	cabin := story.Locations["k_cabin"]
	for i := range cabin.Entities {
		if cabin.Entities[i].ID == "deorbit_timer" {
			for j := range cabin.Entities[i].ItemUses {
				if cabin.Entities[i].ItemUses[j].Item == "argo_manual" && cabin.Entities[i].ItemUses[j].Check != nil {
					check := *cabin.Entities[i].ItemUses[j].Check
					check.Target = 1
					cabin.Entities[i].ItemUses[j].Check = &check
				}
			}
		}
	}
	story.Locations["k_cabin"] = cabin
	engine := game.NewEngine(game.CurrentGameVersion)
	started, err := engine.StartGame(story)
	if err != nil {
		t.Fatal(err)
	}
	if result, err := engine.UseItem(started.ID, "burn_card", "deorbit_timer", game.VerbosityNormal); err != nil || result.Status != game.ActionRejected {
		t.Fatalf("Pelican burn card at Argo timer = %#v, %v", result, err)
	}
	if result, err := engine.UseItem(started.ID, "argo_manual", "deorbit_timer", game.VerbosityNormal); err != nil || result.Status != game.ActionApplied || len(result.Checks) != 1 || !result.Checks[0].Passed {
		t.Fatalf("Argo manual at timer = %#v, %v", result, err)
	}
	if result, err := engine.Move(started.ID, "fore", game.VerbosityNormal); err != nil || result.Status != game.ActionApplied {
		t.Fatalf("move to reentry = %#v, %v", result, err)
	}
}

func TestDawnbellQuestItemsAreGivenAway(t *testing.T) {
	library, err := New(t.TempDir(), game.CurrentGameVersion)
	if err != nil {
		t.Fatal(err)
	}
	if err := library.SeedDefault(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		location, item, target, reward string
	}{
		{"b_heartwood", "lightseed", "spirit_tree", "tone_root"},
		{"e_cave", "dragon_egg", "sythariel", "tone_sky"},
	} {
		t.Run(tc.item, func(t *testing.T) {
			story, err := library.Get(DawnbellStoryID)
			if err != nil {
				t.Fatal(err)
			}
			story.PackageData = nil
			story.StartLocation = tc.location
			story.Inventory = append(story.Inventory, tc.item)
			location := story.Locations[tc.location]
			for i := range location.Entities {
				for j := range location.Entities[i].ItemUses {
					use := &location.Entities[i].ItemUses[j]
					if location.Entities[i].ID == tc.target && use.Item == tc.item && use.Check != nil {
						check := *use.Check
						check.Target = 1
						use.Check = &check
					}
				}
			}
			story.Locations[tc.location] = location
			engine := game.NewEngine(game.CurrentGameVersion)
			started, err := engine.StartGame(story)
			if err != nil {
				t.Fatal(err)
			}
			result, err := engine.UseItem(started.ID, tc.item, tc.target, game.VerbosityNormal)
			if err != nil || result.Status != game.ActionApplied {
				t.Fatalf("use %s = %#v, %v", tc.item, result, err)
			}
			context, err := engine.GetGameContext(started.ID)
			if err != nil || slices.Contains(context.Inventory, tc.item) || !slices.Contains(context.Inventory, tc.reward) {
				t.Fatalf("inventory after giving %s = %#v, %v", tc.item, context.Inventory, err)
			}
		})
	}
}

func TestDawnbellBarrowClueOpensHeartwood(t *testing.T) {
	library, err := New(t.TempDir(), game.CurrentGameVersion)
	if err != nil {
		t.Fatal(err)
	}
	if err := library.SeedDefault(); err != nil {
		t.Fatal(err)
	}
	story, err := library.Get(DawnbellStoryID)
	if err != nil {
		t.Fatal(err)
	}
	story.PackageData = nil
	story.StartLocation = "b_hall"
	engine := game.NewEngine(game.CurrentGameVersion)
	started, err := engine.StartGame(story)
	if err != nil {
		t.Fatal(err)
	}
	clue, err := engine.Interact(started.ID, "exit_mark", game.VerbosityNormal)
	if err != nil || !strings.Contains(clue.Outcome, "HOLD THE LIGHT-SEED HERE") {
		t.Fatalf("barrow clue = %#v, %v", clue, err)
	}
	if result, err := engine.TakeItem(started.ID, "lightseed_plinth", game.VerbosityNormal); err != nil || result.Status != game.ActionApplied {
		t.Fatalf("take lightseed = %#v, %v", result, err)
	}
	if result, err := engine.UseItem(started.ID, "lightseed", "exit_mark", game.VerbosityNormal); err != nil || result.Status != game.ActionApplied {
		t.Fatalf("wake lightseed = %#v, %v", result, err)
	}
	for _, direction := range []string{"out", "south", "west", "south", "east"} {
		if result, err := engine.Move(started.ID, direction, game.VerbosityNormal); err != nil || result.Status != game.ActionApplied {
			t.Fatalf("move %s = %#v, %v", direction, result, err)
		}
	}
}

func TestExamplePracticePuzzlesDoNotBypassSafetyGates(t *testing.T) {
	library, err := New(t.TempDir(), game.CurrentGameVersion)
	if err != nil {
		t.Fatal(err)
	}
	if err := library.SeedDefault(); err != nil {
		t.Fatal(err)
	}
	decay, err := library.Get(DecayOrbitStoryID)
	if err != nil {
		t.Fatal(err)
	}
	decay.PackageData = nil
	decay.StartLocation = "m_ops"
	decay.Inventory = append(decay.Inventory, "tle_printout")
	engine := game.NewEngine(game.CurrentGameVersion)
	started, err := engine.StartGame(decay)
	if err != nil {
		t.Fatal(err)
	}
	if result, err := engine.AnswerPuzzle(started.ID, "phasing_review", "A lower orbit", game.VerbosityNormal); err != nil || !strings.HasPrefix(result.Outcome, "Correct.") {
		t.Fatalf("phasing review = %#v, %v", result, err)
	}
	if result, err := engine.UseItem(started.ID, "tle_printout", "nav_console", game.VerbosityNormal); err != nil || result.Status != game.ActionRejected || result.ReasonCode != "puzzle_locked" {
		t.Fatalf("navigation without stable CO2 = %#v, %v", result, err)
	}
	context, err := engine.GetGameContext(started.ID)
	if err != nil || slices.Contains(context.Inventory, "burn_card") {
		t.Fatalf("practice incorrectly granted burn card: %#v, %v", context, err)
	}

	dawnbell, err := library.Get(DawnbellStoryID)
	if err != nil {
		t.Fatal(err)
	}
	dawnbell.PackageData = nil
	dawnbell.StartLocation = "c_crypt"
	dawnbell.Inventory = append(dawnbell.Inventory, "salt_charm")
	dawnbell.QuestFlags["priest_calmed"] = true
	started, err = engine.StartGame(dawnbell)
	if err != nil {
		t.Fatal(err)
	}
	if result, err := engine.AnswerPuzzle(started.ID, "blind_your_ears", "Wax plugs", game.VerbosityNormal); err != nil || !strings.HasPrefix(result.Outcome, "Correct.") {
		t.Fatalf("crypt puzzle = %#v, %v", result, err)
	}
	for _, direction := range []string{"west", "down"} {
		if result, err := engine.Move(started.ID, direction, game.VerbosityNormal); err != nil || result.Status != game.ActionApplied {
			t.Fatalf("move %s = %#v, %v", direction, result, err)
		}
	}
	if result, err := engine.UseItem(started.ID, "salt_charm", "niche", game.VerbosityNormal); err != nil || result.Status != game.ActionRejected || result.ReasonCode != "puzzle_locked" {
		t.Fatalf("choir bypassed without wax = %#v, %v", result, err)
	}
}
