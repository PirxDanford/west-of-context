package storylib

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/Masterminds/semver/v3"
)

type installedPackage struct {
	path     string
	display  string
	manifest Manifest
}

func sameFilesystemPath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

func authorFolder(manifest Manifest) string {
	switch manifest.StoryID {
	case DefaultStoryID, DefaultDemoStoryID, DecayOrbitStoryID, DawnbellStoryID:
		return "example"
	}
	name := filenameSlug(manifest.Author)
	if name == "" {
		return "unknown-author"
	}
	switch strings.ToLower(name) {
	case "con", "prn", "aux", "nul", "com1", "com2", "com3", "com4", "com5", "com6", "com7", "com8", "com9",
		"lpt1", "lpt2", "lpt3", "lpt4", "lpt5", "lpt6", "lpt7", "lpt8", "lpt9":
		return "author-" + name
	}
	return name
}

func filenameSlug(value string) string {
	var slug strings.Builder
	lastWasSeparator := true
	for _, char := range strings.ToLower(value) {
		if slug.Len() >= 80 {
			break
		}
		if char >= 'a' && char <= 'z' || char >= '0' && char <= '9' {
			slug.WriteRune(char)
			lastWasSeparator = false
		} else if !lastWasSeparator {
			slug.WriteByte('-')
			lastWasSeparator = true
		}
	}
	return strings.Trim(slug.String(), "-")
}

func (l *Library) authorDirectory(manifest Manifest) (string, error) {
	dir := filepath.Join(l.root, authorFolder(manifest))
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return "", fmt.Errorf("create author folder: %w", err)
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", fmt.Errorf("inspect author folder: %w", err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("author folder is not a real directory")
	}
	return dir, nil
}

func (l *Library) scanPackages() ([]installedPackage, []Diagnostic) {
	var packages []installedPackage
	var diagnostics []Diagnostic
	entries, err := os.ReadDir(l.root)
	if err != nil {
		return nil, []Diagnostic{{File: "storylines", Issues: []ValidationIssue{{Path: "library", Message: "content root could not be read", SuggestedFix: "check the configured content directory"}}}}
	}
	scanFile := func(filename, display string, entry fs.DirEntry) {
		if !strings.EqualFold(filepath.Ext(entry.Name()), PackageExtension) {
			return
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			diagnostics = append(diagnostics, Diagnostic{File: display, Issues: []ValidationIssue{{Path: "package", Message: "symbolic links are not accepted as packages", SuggestedFix: "copy the package file into the library"}}})
			return
		}
		manifest, _, issues := l.readPackage(filename, entry.Name())
		if len(issues) != 0 {
			diagnostics = append(diagnostics, Diagnostic{File: display, Issues: issues})
			return
		}
		packages = append(packages, installedPackage{path: filename, display: display, manifest: manifest})
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		filename := filepath.Join(l.root, entry.Name())
		children, err := os.ReadDir(filename)
		if err != nil {
			diagnostics = append(diagnostics, Diagnostic{File: entry.Name(), Issues: []ValidationIssue{{Path: "library", Message: "author folder could not be read", SuggestedFix: "check the folder permissions"}}})
			continue
		}
		for _, child := range children {
			if !child.IsDir() {
				scanFile(filepath.Join(filename, child.Name()), filepath.Join(entry.Name(), child.Name()), child)
			}
		}
	}
	return packages, diagnostics
}

func versionLess(a, b string) bool {
	av, _ := semver.StrictNewVersion(a)
	bv, _ := semver.StrictNewVersion(b)
	if av.Equal(bv) {
		return a < b
	}
	return av.LessThan(bv)
}

func (l *Library) matchingPackages(storyID, version string) ([]installedPackage, error) {
	if !storyIDPattern.MatchString(storyID) {
		return nil, errors.New("story ID must be a lowercase UUID v4")
	}
	if version != "" {
		if _, err := semver.StrictNewVersion(version); err != nil {
			return nil, errors.New("story version must be valid SemVer")
		}
	}
	packages, diagnostics := l.scanPackages()
	for _, diagnostic := range diagnostics {
		if len(diagnostic.Issues) > 0 && diagnostic.Issues[0].Path == "library" {
			return nil, errors.New("story library could not be read")
		}
	}
	var matches []installedPackage
	versions := make(map[string]bool)
	for _, item := range packages {
		if item.manifest.StoryID != storyID || version != "" && item.manifest.StoryVersion != version {
			continue
		}
		if versions[item.manifest.StoryVersion] {
			return nil, fmt.Errorf("story %q version %q has duplicate packages; resolve the duplicates", storyID, item.manifest.StoryVersion)
		}
		versions[item.manifest.StoryVersion] = true
		matches = append(matches, item)
	}
	sort.Slice(matches, func(i, j int) bool {
		return versionLess(matches[i].manifest.StoryVersion, matches[j].manifest.StoryVersion)
	})
	return matches, nil
}
