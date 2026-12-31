package librarylock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

type Lock struct {
	files []*os.File
}

var ErrInUse = errors.New("library is in use")

// Acquire exclusively locks the story and game directories until Close.
func Acquire(directories ...string) (*Lock, error) {
	paths := make(map[string]bool)
	for _, directory := range directories {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			return nil, fmt.Errorf("create library directory: %w", err)
		}
		canonical, err := filepath.EvalSymlinks(directory)
		if err != nil {
			return nil, fmt.Errorf("resolve library directory: %w", err)
		}
		canonical, err = filepath.Abs(canonical)
		if err != nil {
			return nil, fmt.Errorf("resolve library directory: %w", err)
		}
		paths[filepath.Join(canonical, ".west-of-context.lock")] = true
	}
	ordered := make([]string, 0, len(paths))
	for path := range paths {
		ordered = append(ordered, path)
	}
	sort.Strings(ordered)
	lock := &Lock{}
	for _, path := range ordered {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			_ = lock.Close()
			return nil, fmt.Errorf("open library lock: %w", err)
		}
		if err := lockFile(file); err != nil {
			_ = file.Close()
			_ = lock.Close()
			if isBusy(err) {
				return nil, fmt.Errorf("%w: %v", ErrInUse, err)
			}
			return nil, fmt.Errorf("library is in use or cannot be locked: %w", err)
		}
		lock.files = append(lock.files, file)
	}
	return lock, nil
}

func (l *Lock) Close() error {
	var result error
	for i := len(l.files) - 1; i >= 0; i-- {
		result = errors.Join(result, l.files[i].Close())
	}
	l.files = nil
	return result
}
