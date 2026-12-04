//go:build !linux && !darwin

package registry

import "errors"

// Scan is not implemented on this OS yet.
func Scan() ([]Session, error) {
	return nil, errors.New("process scan is not implemented on this OS")
}
