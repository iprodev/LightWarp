//go:build !linux && !darwin && !windows

package netutil

import "errors"

func bindToInterface(uintptr, bool, *Iface) error {
	return errors.New("pinning sockets to an interface is not supported on this system")
}
