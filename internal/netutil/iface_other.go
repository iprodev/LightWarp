//go:build !linux && !darwin && !windows

package netutil

import "errors"

// DefaultInterface is not available on this system.
func DefaultInterface(...string) (*Iface, error) {
	return nil, errors.New("finding the default interface is not supported on this system")
}
