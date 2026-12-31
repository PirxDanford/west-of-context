//go:build !windows && !linux && !darwin

package librarylock

import (
	"errors"
	"os"
)

func lockFile(*os.File) error {
	return errors.New("library locking is not supported on this platform")
}

func isBusy(error) bool { return false }
