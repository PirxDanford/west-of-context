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
	"strings"
	"testing"

	"github.com/PirxDanford/west-of-context/internal/game"
)

const testStoryID = "123e4567-e89b-42d3-a456-426614174000"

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
	packagePath := filepath.Join(library.Root(), testStoryID+PackageExtension)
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
		path := filepath.Join(library.Root(), testStoryID+PackageExtension)
		if err := os.WriteFile(path, output.Bytes(), 0o600); err != nil {
			t.Fatalf("WriteFile(%s) error = %v", name, err)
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
		path := filepath.Join(library.Root(), testStoryID+PackageExtension)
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
		path := filepath.Join(library.Root(), testStoryID+PackageExtension)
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

	if _, issues := library.Preview(source("1.0.0", "1.0.0"), nil); len(issues) == 0 {
		t.Fatal("Preview(schema 1.0 with item acquisition) succeeded")
	}
	if _, issues := library.Preview(source("1.1.0", "1.0.0"), nil); len(issues) == 0 {
		t.Fatal("Preview(game 1.0 with item acquisition) succeeded")
	}
	if _, issues := library.Preview(source("1.2.0", "1.1.0"), nil); len(issues) == 0 {
		t.Fatal("Preview(future story schema) succeeded")
	}
	if _, issues := library.Install(source("1.1.0", "1.1.0"), nil, false); issues != nil {
		t.Fatalf("Install(schema and game 1.1 with item acquisition) error = %v", issues)
	}
	if _, err := library.Get(testStoryID); err != nil {
		t.Fatalf("Get(valid item acquisition package) error = %v", err)
	}

	manifest := Manifest{
		FormatVersion: PackageFormatVersion, StoryFormatVersion: "1.1.0",
		StoryID: testStoryID, StoryVersion: "1.0.0", Title: "Test Story",
		Language: "en", MinimumGameVersion: "1.0.0",
	}
	packageBytes, issues := makePackage(manifest, story, nil)
	if len(issues) != 0 {
		t.Fatalf("makePackage(invalid minimum game version) issues = %#v", issues)
	}
	if err := os.WriteFile(filepath.Join(library.Root(), testStoryID+PackageExtension), packageBytes, 0o600); err != nil {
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
	filename := filepath.Join("..", "..", "examples", "the-brass-meridian-v1.0.0.wocstory")
	document, err := library.OpenPackageFile(filename)
	if err != nil {
		t.Fatalf("OpenPackageFile(example) error = %v", err)
	}
	if document.Manifest.StoryFormatVersion != game.StorylineFormatVersion || document.Manifest.MinimumGameVersion != game.CurrentGameVersion {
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
	packagePath := filepath.Join(library.Root(), testStoryID+PackageExtension)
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
	if err := os.Mkdir(filepath.Join(library.Root(), "nested"), 0o700); err != nil {
		t.Fatalf("Mkdir(nested) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(library.Root(), "nested", testStoryID+PackageExtension), first, 0o600); err != nil {
		t.Fatalf("WriteFile(nested package) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(library.Root(), "broken"+PackageExtension), []byte("not a zip"), 0o600); err != nil {
		t.Fatalf("WriteFile(broken package) error = %v", err)
	}
	listed := library.List()
	if len(listed.Stories) != 0 || len(listed.Unavailable) != 1 {
		t.Fatalf("List() = %#v, want only the top-level broken package reported unavailable", listed)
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
