//go:build !windows && !darwin && (!linux || android)

package main

import (
	"errors"
	"net/netip"
)

var errNoSysproxy = errors.New("setting the system proxy is not supported on this system")

func sysproxyCurrent() (sysproxyStatus, error)           { return sysproxyStatus{}, errNoSysproxy }
func sysproxySave() (sysproxySettings, error)            { return nil, errNoSysproxy }
func sysproxyApply(netip.AddrPort, netip.AddrPort) error { return errNoSysproxy }
func sysproxyRestore(sysproxySettings) error             { return errNoSysproxy }
