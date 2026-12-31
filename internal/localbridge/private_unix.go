//go:build linux || darwin

package localbridge

import (
	"errors"
	"os"
)

func createPrivateDirectory() (string, error) {
	temp := os.TempDir()
	info, err := os.Stat(temp)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || (info.Mode().Perm()&0o022 != 0 && info.Mode()&os.ModeSticky == 0) {
		return "", errors.New("temporary directory is writable by other users without sticky protection")
	}
	return os.MkdirTemp(temp, "woc-bridge-")
}
