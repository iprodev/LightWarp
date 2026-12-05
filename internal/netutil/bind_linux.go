package netutil

import "syscall"

func bindToInterface(fd uintptr, _ bool, iface *Iface) error {
	return syscall.BindToDevice(int(fd), iface.Name)
}
