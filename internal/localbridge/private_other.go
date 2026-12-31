//go:build !windows && !linux && !darwin

package localbridge

import "errors"

func createPrivateDirectory() (string, error) {
	return "", errors.New("local bridge is not supported on this platform")
}
