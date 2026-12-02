//go:build !linux

package registry

import "errors"

// Scan is not implemented on this OS yet (macOS: use ps/lsof, planned).
func Scan() ([]Session, error) {
	return nil, errors.New("process scan is only implemented on Linux so far")
}
