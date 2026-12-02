/* SPDX-License-Identifier: MIT
 *
 * Copyright (C) 2017-2025 WireGuard LLC. All Rights Reserved.
 */

package device

import (
	"runtime"
	"sync/atomic"
)

// LightWarp patch. Upstream starts runtime.NumCPU() encryption, decryption
// and handshake goroutines for every device. LightWarp runs dozens of
// devices in one process, so on a 16-core server that is ~48 idle
// goroutines per tunnel. maxWorkers caps it; 0 keeps the upstream default.
var maxWorkers atomic.Int32

// SetMaxWorkers sets the per-device worker cap for devices created later.
func SetMaxWorkers(n int) {
	if n < 0 {
		n = 0
	}
	maxWorkers.Store(int32(n))
}

func workerCount() int {
	n := runtime.NumCPU()
	if m := int(maxWorkers.Load()); m > 0 && m < n {
		n = m
	}
	return n
}
