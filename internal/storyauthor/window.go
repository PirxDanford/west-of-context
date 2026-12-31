package storyauthor

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	westofcontext "github.com/PirxDanford/west-of-context"
	"github.com/PirxDanford/west-of-context/internal/game"
	"github.com/PirxDanford/west-of-context/internal/librarylock"
	"github.com/PirxDanford/west-of-context/internal/storylib"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed frontend/*
var frontendAssets embed.FS

type ValidationResult struct {
	Summary storylib.Summary           `json:"summary"`
	Issues  []storylib.ValidationIssue `json:"issues"`
}

type Window struct {
	library     *storylib.Library
	ctx         context.Context
	mu          sync.Mutex
	currentPath string
}

func NewWindow(library *storylib.Library) *Window {
	return &Window{library: library}
}

func (w *Window) Run() error {
	assets, err := fs.Sub(frontendAssets, "frontend")
	if err != nil {
		return err
	}
	return wails.Run(&options.App{
		Title:            "West of Context Story Author",
		Width:            1280,
		Height:           860,
		MinWidth:         900,
		MinHeight:        640,
		BackgroundColour: options.NewRGB(15, 23, 21),
		AssetServer:      &assetserver.Options{Assets: assets},
		Bind:             []interface{}{w},
		OnStartup:        w.onStartup,
		OnShutdown:       w.onShutdown,
	})
}

func (w *Window) onStartup(ctx context.Context) {
	w.ctx = ctx
}

func (w *Window) onShutdown(context.Context) {
	w.ctx = nil
}

func (w *Window) GetTemplates() []TemplateInfo {
	return Templates()
}

func (w *Window) GetInstalledStories() storylib.ListResult {
	return w.library.List()
}

func (w *Window) GetContentRoot() string {
	return w.library.Root()
}

func (w *Window) GetAuthoringGuide() string {
	return AuthoringGuide()
}

func (w *Window) GetReadme() string {
	return westofcontext.Readme
}

func (w *Window) GetAgeRatingSystems() []storylib.AgeRatingSystem {
	return storylib.AgeRatingSystems()
}

func (w *Window) CopyAuthoringGuide() error {
	if w.ctx == nil {
		return errors.New("authoring app is not ready")
	}
	if err := wailsruntime.ClipboardSetText(w.ctx, AuthoringGuide()); err != nil {
		return fmt.Errorf("copy AI authoring guide: %w", err)
	}
	return nil
}

func (w *Window) NewStory(template string) (storylib.PackageDocument, error) {
	document, err := NewPackageDocument(Template(template), game.CurrentGameVersion)
	if err != nil {
		return storylib.PackageDocument{}, err
	}
	w.mu.Lock()
	w.currentPath = ""
	w.mu.Unlock()
	return document, nil
}

func (w *Window) OpenStory() (storylib.PackageDocument, error) {
	if w.ctx == nil {
		return storylib.PackageDocument{}, errors.New("authoring app is not ready")
	}
	draftsDir, err := w.library.AuthoringDir()
	if err != nil {
		return storylib.PackageDocument{}, err
	}
	filename, err := wailsruntime.OpenFileDialog(w.ctx, wailsruntime.OpenDialogOptions{
		Title:            "Open a West of Context story",
		DefaultDirectory: draftsDir,
		Filters: []wailsruntime.FileFilter{{
			DisplayName: "West of Context story (*.wocstory)",
			Pattern:     "*.wocstory",
		}},
	})
	if err != nil {
		return storylib.PackageDocument{}, fmt.Errorf("choose story package: %w", err)
	}
	if filename == "" {
		return storylib.PackageDocument{}, nil
	}
	document, err := w.library.OpenPackageFile(filename)
	if err != nil {
		return storylib.PackageDocument{}, err
	}
	inLibrary, err := w.isLibraryPath(filename)
	if err != nil {
		return storylib.PackageDocument{}, err
	}
	w.mu.Lock()
	if inLibrary {
		w.currentPath = ""
	} else {
		w.currentPath = filename
	}
	w.mu.Unlock()
	w.rememberLastStory(filename)
	return document, nil
}

func (w *Window) lastStoryFile() (string, error) {
	dir, err := w.library.AuthoringDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(dir), "authoring-last-story.txt"), nil
}

func (w *Window) rememberLastStory(path string) {
	file, err := w.lastStoryFile()
	if err == nil {
		err = os.WriteFile(file, []byte(path), 0o644)
	}
	if err != nil {
		if w.ctx != nil {
			wailsruntime.LogErrorf(w.ctx, "could not remember the recent story: %v", err)
		} else {
			log.Printf("could not remember the recent story: %v", err)
		}
	}
}

// LastStoryName returns the file name of the most recently opened or saved story, or "" if it no longer exists.
func (w *Window) LastStoryName() string {
	path, err := w.lastStoryPath()
	if err != nil {
		return ""
	}
	return filepath.Base(path)
}

func (w *Window) lastStoryPath() (string, error) {
	file, err := w.lastStoryFile()
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(file)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", errors.New("there is no previous story to continue")
		}
		return "", fmt.Errorf("read recent story: %w", err)
	}
	filename := strings.TrimSpace(string(data))
	info, err := os.Stat(filename)
	if err != nil {
		return "", fmt.Errorf("inspect recent story: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("the recent story is not a regular file")
	}
	return filename, nil
}

func (w *Window) ContinueLastStory() (storylib.PackageDocument, error) {
	filename, err := w.lastStoryPath()
	if err != nil {
		return storylib.PackageDocument{}, err
	}
	document, err := w.library.OpenPackageFile(filename)
	if err != nil {
		return storylib.PackageDocument{}, err
	}
	inLibrary, err := w.isLibraryPath(filename)
	if err != nil {
		return storylib.PackageDocument{}, err
	}
	w.mu.Lock()
	if inLibrary {
		w.currentPath = ""
	} else {
		w.currentPath = filename
	}
	w.mu.Unlock()
	w.rememberLastStory(filename)
	return document, nil
}

func (w *Window) ValidateStory(document storylib.PackageDocument) ValidationResult {
	summary, issues := w.library.ValidateDocument(document)
	return ValidationResult{Summary: summary, Issues: issues}
}

func (w *Window) SaveStory(document storylib.PackageDocument) (storylib.Summary, error) {
	w.mu.Lock()
	filename := w.currentPath
	w.mu.Unlock()
	if filename == "" || !strings.EqualFold(filepath.Ext(filename), storylib.PackageExtension) {
		var err error
		filename, err = w.chooseExportPath(document)
		if err != nil || filename == "" {
			return storylib.Summary{}, err
		}
	}
	summary, err := w.exportPackage(filename, document)
	if err != nil {
		return storylib.Summary{}, err
	}
	w.mu.Lock()
	w.currentPath = filename
	w.mu.Unlock()
	w.rememberLastStory(filename)
	return summary, nil
}

func (w *Window) ExportStory(document storylib.PackageDocument) (storylib.Summary, error) {
	filename, err := w.chooseExportPath(document)
	if err != nil || filename == "" {
		return storylib.Summary{}, err
	}
	return w.exportPackage(filename, document)
}

func (w *Window) exportPackage(filename string, document storylib.PackageDocument) (storylib.Summary, error) {
	inLibrary, err := w.isLibraryPath(filename)
	if err != nil {
		return storylib.Summary{}, err
	}
	if inLibrary {
		return storylib.Summary{}, errors.New("save or export outside the game story library; use Add to game to install a story")
	}
	return w.library.ExportPackageFile(filename, document)
}

func (w *Window) isLibraryPath(filename string) (bool, error) {
	directory, err := filepath.EvalSymlinks(filepath.Dir(filename))
	if err != nil {
		return false, fmt.Errorf("resolve story directory: %w", err)
	}
	root, err := filepath.EvalSymlinks(w.library.Root())
	if err != nil {
		return false, fmt.Errorf("resolve story library: %w", err)
	}
	directory, err = filepath.Abs(directory)
	if err != nil {
		return false, err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return false, err
	}
	relative, err := filepath.Rel(root, directory)
	if err != nil {
		if filepath.VolumeName(root) != filepath.VolumeName(directory) {
			return false, nil
		}
		return false, fmt.Errorf("compare story directory with library: %w", err)
	}
	return relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))), nil
}

func (w *Window) InstallStory(document storylib.PackageDocument, replace bool) (storylib.Summary, error) {
	owner, err := librarylock.Acquire(w.library.Root())
	if err != nil {
		return storylib.Summary{}, fmt.Errorf("story library is in use: %w", err)
	}
	summary, installErr := w.library.InstallDocument(document, replace)
	return summary, errors.Join(installErr, owner.Close())
}

func (w *Window) PlaytestStory(document storylib.PackageDocument) (bool, error) {
	if w.ctx == nil {
		return false, errors.New("authoring app is not ready")
	}
	if _, err := w.library.BuildPackage(document); err != nil {
		return false, err
	}
	filter := "*"
	if runtime.GOOS == "windows" {
		filter = "*.exe"
	}
	executable, err := wailsruntime.OpenFileDialog(w.ctx, wailsruntime.OpenDialogOptions{
		Title: "Choose the West of Context game app",
		Filters: []wailsruntime.FileFilter{{
			DisplayName: "West of Context game app",
			Pattern:     filter,
		}},
	})
	if err != nil {
		return false, fmt.Errorf("choose the game app: %w", err)
	}
	if executable == "" {
		return false, nil
	}
	tempDir, err := os.MkdirTemp("", "west-of-context-playtest-*")
	if err != nil {
		return false, fmt.Errorf("create temporary playtest directory: %w", err)
	}
	packagePath := filepath.Join(tempDir, storylib.DefaultPackageFilename(document.Manifest.Title, document.Manifest.StoryVersion))
	if _, err := w.library.ExportPackageFile(packagePath, document); err != nil {
		cleanupErr := os.RemoveAll(tempDir)
		return false, errors.Join(fmt.Errorf("prepare playtest package: %w", err), cleanupErr)
	}
	command := exec.Command(executable, "-playtest-package", packagePath)
	command.Dir = filepath.Dir(executable)
	if err := command.Start(); err != nil {
		cleanupErr := os.RemoveAll(tempDir)
		return false, errors.Join(fmt.Errorf("start the game for playtesting: %w", err), cleanupErr)
	}
	ctx := w.ctx
	go func() {
		if err := command.Wait(); err != nil {
			wailsruntime.LogErrorf(ctx, "playtest game exited with an error: %v", err)
		}
		if err := os.RemoveAll(tempDir); err != nil {
			wailsruntime.LogErrorf(ctx, "could not remove temporary playtest data: %v", err)
		}
	}()
	return true, nil
}

func (w *Window) chooseExportPath(document storylib.PackageDocument) (string, error) {
	if w.ctx == nil {
		return "", errors.New("authoring app is not ready")
	}
	draftsDir, err := w.library.AuthoringDir()
	if err != nil {
		return "", err
	}
	filename, err := wailsruntime.SaveFileDialog(w.ctx, wailsruntime.SaveDialogOptions{
		Title:            "Save West of Context story",
		DefaultDirectory: draftsDir,
		DefaultFilename:  storylib.DefaultPackageFilename(document.Manifest.Title, document.Manifest.StoryVersion),
		Filters: []wailsruntime.FileFilter{{
			DisplayName: "West of Context story (*.wocstory)",
			Pattern:     "*.wocstory",
		}},
	})
	if err != nil {
		return "", fmt.Errorf("choose export location: %w", err)
	}
	if filename == "" {
		return "", nil
	}
	if !strings.HasSuffix(strings.ToLower(filename), storylib.PackageExtension) {
		filename += storylib.PackageExtension
	}
	if !strings.EqualFold(filepath.Ext(filename), storylib.PackageExtension) {
		return "", errors.New("story package filename must use the .wocstory extension")
	}
	return filename, nil
}
