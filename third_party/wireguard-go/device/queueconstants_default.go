//go:build !android && !ios && !windows

/* SPDX-License-Identifier: MIT
 *
 * Copyright (C) 2017-2025 WireGuard LLC. All Rights Reserved.
 */

package device

// LightWarp patch: low-memory queue constants (same idea as the iOS build).
// Every in-flight packet owns a MaxSegmentSize buffer; upstream uses 64 KiB
// so that Linux UDP GSO/GRO batches fit. LightWarp uses its own batch-1 bind
// without offloads, so packets never exceed MTU+overhead and 2 KiB suffices.
// The pool cap bounds worst-case memory per tunnel (256 x 2 KiB) and adds
// back-pressure: under overload packets wait in the UDP socket buffer, not in
// the Go heap. It must stay well above QueueStagedSize, which staged packets
// can hold while a handshake is pending.
const (
	QueueStagedSize            = 128
	QueueOutboundSize          = 1024
	QueueInboundSize           = 1024
	QueueHandshakeSize         = 1024
	MaxSegmentSize             = 2048 - 32
	PreallocatedBuffersPerPool = 256
)
