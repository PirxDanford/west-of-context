package storylib

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/PirxDanford/west-of-context/internal/game"
)

func TestPackageDocumentOpenValidateExportAndInstall(t *testing.T) {
	sourceLibrary, err := New(t.TempDir(), "1.0.0")
	if err != nil {
		t.Fatalf("New(source library) error = %v", err)
	}
	if _, err := sourceLibrary.Install(testSourceJSON(t), nil, false); err != nil {
		t.Fatalf("Install() error = %v", err)
	}
	packagePath := installedTestPackage(sourceLibrary)

	document, err := sourceLibrary.OpenPackageFile(packagePath)
	if err != nil {
		t.Fatalf("OpenPackageFile() error = %v", err)
	}
	if document.Manifest.StoryID != testStoryID || document.Story.Title != "Test Story" {
		t.Fatalf("opened package = %#v", document)
	}
	if len(document.Assets) != 0 {
		t.Fatalf("opened assets = %#v, want none", document.Assets)
	}
	summary, issues := sourceLibrary.ValidateDocument(document)
	if len(issues) != 0 || summary.ID != testStoryID {
		t.Fatalf("ValidateDocument() = (%#v, %#v)", summary, issues)
	}

	built, err := sourceLibrary.BuildPackage(document)
	if err != nil {
		t.Fatalf("BuildPackage() error = %v", err)
	}
	original, err := os.ReadFile(packagePath)
	if err != nil {
		t.Fatalf("ReadFile(original) error = %v", err)
	}
	if !bytes.Equal(built, original) {
		t.Fatal("building an unchanged package produced different bytes")
	}

	exportPath := filepath.Join(t.TempDir(), testStoryID+PackageExtension)
	exported, err := sourceLibrary.ExportPackageFile(exportPath, document)
	if err != nil {
		t.Fatalf("ExportPackageFile() error = %v", err)
	}
	if exported.ID != testStoryID {
		t.Fatalf("export summary = %#v", exported)
	}
	exportedBytes, err := os.ReadFile(exportPath)
	if err != nil {
		t.Fatalf("ReadFile(export) error = %v", err)
	}
	if !bytes.Equal(exportedBytes, original) {
		t.Fatal("exporting an unchanged package produced different bytes")
	}

	targetLibrary, err := New(t.TempDir(), "1.0.0")
	if err != nil {
		t.Fatalf("New(target library) error = %v", err)
	}
	installed, err := targetLibrary.InstallPackageFile(exportPath, false)
	if err != nil {
		t.Fatalf("InstallPackageFile() error = %v", err)
	}
	if installed.ID != testStoryID {
		t.Fatalf("install summary = %#v", installed)
	}
	if _, err := targetLibrary.InstallPackageFile(exportPath, false); err == nil {
		t.Fatal("InstallPackageFile() replaced an existing package without permission")
	}
	if _, err := targetLibrary.InstallPackageFile(exportPath, true); err != nil {
		t.Fatalf("InstallPackageFile(replace=true) error = %v", err)
	}
}

func TestAgeAssessmentsRoundTripAndUnratedDefault(t *testing.T) {
	library, err := New(t.TempDir(), "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := library.Install(testSourceJSON(t), nil, false); err != nil {
		t.Fatal(err)
	}
	unrated := library.List().Stories[0].ContentAdvisory
	if unrated.Status != "unrated" || !strings.Contains(unrated.Message, "treat as mature") {
		t.Fatalf("unrated advisory = %#v", unrated)
	}
	document, err := library.OpenPackageFile(installedTestPackage(library))
	if err != nil {
		t.Fatal(err)
	}
	document.Manifest.AgeAssessments = []AgeAssessment{
		{System: "custom", Level: "19"},
		{System: "pegi", Level: "12"},
		{System: "esrb", Level: "T"},
	}
	filename := filepath.Join(t.TempDir(), "rated.wocstory")
	exported, err := library.ExportPackageFile(filename, document)
	if err != nil {
		t.Fatal(err)
	}
	if exported.ContentAdvisory.Status != "author_assessed" || len(exported.ContentAdvisory.Assessments) != 3 {
		t.Fatalf("export advisory = %#v", exported.ContentAdvisory)
	}
	opened, err := library.OpenPackageFile(filename)
	if err != nil || !reflect.DeepEqual(opened.Manifest.AgeAssessments, document.Manifest.AgeAssessments) {
		t.Fatalf("opened assessments = %#v, error = %v", opened.Manifest.AgeAssessments, err)
	}
	target, err := New(t.TempDir(), "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := target.InstallPackageFile(filename, false); err != nil {
		t.Fatal(err)
	}
	listed := target.List().Stories[0].ContentAdvisory
	if !reflect.DeepEqual(listed, exported.ContentAdvisory) || !strings.Contains(listed.Message, "not official") {
		t.Fatalf("listed advisory = %#v, want %#v", listed, exported.ContentAdvisory)
	}
}

func TestAgeAssessmentsRejectInvalidSourceAndPackages(t *testing.T) {
	library, err := New(t.TempDir(), "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := library.Install(testSourceJSON(t), nil, false); err != nil {
		t.Fatal(err)
	}
	document, err := library.OpenPackageFile(installedTestPackage(library))
	if err != nil {
		t.Fatal(err)
	}
	for _, assessments := range [][]AgeAssessment{
		{{System: "unknown", Level: "3"}},
		{{System: "pegi", Level: "10"}},
		{{System: "custom", Level: "-1"}},
		{{System: "custom", Level: "121"}},
		{{System: "usk", Level: "6"}},
		{{System: "fsk", Level: "6"}},
		{{System: "grac", Level: "12"}},
		{{System: "pegi", Level: "7"}, {System: "pegi", Level: "12"}},
	} {
		document.Manifest.AgeAssessments = assessments
		if _, issues := library.ValidateDocument(document); len(issues) == 0 {
			t.Errorf("ValidateDocument accepted assessments %#v", assessments)
		}
		data, issues := makePackage(document.Manifest, document.Story, nil)
		if len(issues) != 0 {
			t.Fatalf("makePackage() issues = %#v", issues)
		}
		filename := filepath.Join(t.TempDir(), "invalid.wocstory")
		if err := os.WriteFile(filename, data, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := library.OpenPackageFile(filename); err == nil {
			t.Errorf("OpenPackageFile accepted assessments %#v", assessments)
		}
	}
}

func TestPuzzleRequiresStorySchema12(t *testing.T) {
	library, err := New(t.TempDir(), "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := library.Install(testSourceJSON(t), nil, false); err != nil {
		t.Fatal(err)
	}
	document, err := library.OpenPackageFile(installedTestPackage(library))
	if err != nil {
		t.Fatal(err)
	}
	locationID := document.Story.StartLocation
	location := document.Story.Locations[locationID]
	location.Puzzles = []game.Puzzle{{
		ID: "riddle", Prompt: "Answer?", AcceptedAnswers: []string{"yes"},
		SuccessOutcome: "Right.", FailureOutcome: "Wrong.",
	}}
	document.Story.Locations[locationID] = location
	document.Manifest.StoryFormatVersion = "1.1.0"
	if _, issues := library.ValidateDocument(document); len(issues) == 0 {
		t.Fatal("schema 1.1.0 accepted puzzle fields")
	}
	document.Manifest.StoryFormatVersion = "1.2.0"
	if _, issues := library.ValidateDocument(document); len(issues) != 0 {
		t.Fatalf("schema 1.2.0 rejected puzzle: %#v", issues)
	}
	filename := filepath.Join(t.TempDir(), "puzzle.wocstory")
	if _, err := library.ExportPackageFile(filename, document); err != nil {
		t.Fatal(err)
	}
	if _, err := library.InstallPackageFile(filename, true); err != nil {
		t.Fatal(err)
	}
	installed, err := library.Get(document.Story.ID)
	if err != nil {
		t.Fatal(err)
	}
	engine := game.NewEngine("1.0.0")
	started, err := engine.StartGame(installed)
	if err != nil {
		t.Fatal(err)
	}
	result, err := engine.AnswerPuzzle(started.ID, "riddle", " YES ", game.VerbosityNormal)
	if err != nil || !strings.HasPrefix(result.Outcome, "Correct.") {
		t.Fatalf("answer from installed puzzle = %#v, %v", result, err)
	}
}

func TestBuildPackageValidatesEditedDocument(t *testing.T) {
	library, err := New(t.TempDir(), "1.0.0")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if _, err := library.Install(testSourceJSON(t), nil, false); err != nil {
		t.Fatalf("Install() error = %v", err)
	}
	document, err := library.OpenPackageFile(installedTestPackage(library))
	if err != nil {
		t.Fatalf("OpenPackageFile() error = %v", err)
	}
	document.Story.Title = "Changed title without updating manifest"
	if _, err := library.BuildPackage(document); err == nil {
		t.Fatal("BuildPackage() accepted mismatched manifest and story metadata")
	} else {
		var importErr *ImportError
		if !errors.As(err, &importErr) {
			t.Fatalf("BuildPackage() error = %T %v, want ImportError", err, err)
		}
	}
}

func TestOpenPackageFileAcceptsDescriptiveFilename(t *testing.T) {
	library, err := New(t.TempDir(), "1.0.0")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if _, err := library.Install(testSourceJSON(t), nil, false); err != nil {
		t.Fatalf("Install() error = %v", err)
	}
	sourcePath := installedTestPackage(library)
	wrongPath := filepath.Join(t.TempDir(), "story.wocstory")
	data, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if err := os.WriteFile(wrongPath, data, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	document, err := library.OpenPackageFile(wrongPath)
	if err != nil {
		t.Fatalf("OpenPackageFile(descriptive filename) error = %v", err)
	}
	if document.Manifest.StoryID != testStoryID {
		t.Fatalf("opened story ID = %q, want %q", document.Manifest.StoryID, testStoryID)
	}
	exportedPath := filepath.Join(t.TempDir(), "a-readable-story-v1.0.0.wocstory")
	if _, err := library.ExportPackageFile(exportedPath, document); err != nil {
		t.Fatalf("ExportPackageFile(descriptive filename) error = %v", err)
	}
	if _, err := library.OpenPackageFile(exportedPath); err != nil {
		t.Fatalf("OpenPackageFile(exported descriptive filename) error = %v", err)
	}
}

func TestAuthoringDirIsSiblingOfLibraryRoot(t *testing.T) {
	base := t.TempDir()
	library, err := New(filepath.Join(base, "storylines"), "1.0.0")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	dir, err := library.AuthoringDir()
	if err != nil {
		t.Fatalf("AuthoringDir() error = %v", err)
	}
	if want := filepath.Join(base, "authoring"); dir != want {
		t.Fatalf("AuthoringDir() = %q, want %q", dir, want)
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Fatalf("authoring folder was not created: %v", err)
	}
}

func TestDefaultPackageFilenameIncludesTitleAndVersion(t *testing.T) {
	tests := []struct {
		title   string
		version string
		want    string
	}{
		{title: "The Brass Meridian", version: "1.2.3", want: "the-brass-meridian-v1.2.3.wocstory"},
		{title: "  Café & Stars! ", version: "2.0.0-beta.1", want: "caf-stars-v2.0.0-beta.1.wocstory"},
		{title: "世界", version: "1.0.0", want: "story-v1.0.0.wocstory"},
	}
	for _, test := range tests {
		if got := DefaultPackageFilename(test.title, test.version); got != test.want {
			t.Errorf("DefaultPackageFilename(%q, %q) = %q, want %q", test.title, test.version, got, test.want)
		}
	}
}

func TestPackageDocumentPreservesAssets(t *testing.T) {
	library, err := New(t.TempDir(), "1.0.0")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if _, err := library.Install(testSourceJSON(t), nil, false); err != nil {
		t.Fatalf("Install() error = %v", err)
	}
	document, err := library.OpenPackageFile(installedTestPackage(library))
	if err != nil {
		t.Fatalf("OpenPackageFile() error = %v", err)
	}

	var encoded bytes.Buffer
	imageData := image.NewRGBA(image.Rect(0, 0, 2, 2))
	imageData.Set(0, 0, color.RGBA{R: 30, G: 60, B: 90, A: 255})
	if err := png.Encode(&encoded, imageData); err != nil {
		t.Fatalf("png.Encode() error = %v", err)
	}
	location := document.Story.Locations["room"]
	location.AssetPaths = []string{"assets/room.png"}
	document.Story.Locations["room"] = location
	document.Assets = []PackageAsset{{Path: "assets/room.png", MediaType: "image/png", Data: encoded.Bytes()}}
	packagePath := filepath.Join(t.TempDir(), testStoryID+PackageExtension)
	if _, err := library.ExportPackageFile(packagePath, document); err != nil {
		t.Fatalf("ExportPackageFile() error = %v", err)
	}
	opened, err := library.OpenPackageFile(packagePath)
	if err != nil {
		t.Fatalf("OpenPackageFile(exported) error = %v", err)
	}
	if len(opened.Assets) != 1 || opened.Assets[0].Path != "assets/room.png" || !bytes.Equal(opened.Assets[0].Data, encoded.Bytes()) {
		t.Fatalf("opened assets = %#v", opened.Assets)
	}
}
