# wireguard-go (vendored)

Upstream: https://git.zx2c4.com/wireguard-go — module `golang.zx2c4.com/wireguard`
version `v0.0.0-20261024220952-b3bc704ef0ee`, MIT licensed (see LICENSE).

Only the packages LightWarp needs are copied (tests, `tun/netstack` and the
command are left out) and imports point at this directory.

The first functional change is in `device/queueconstants_default.go` and
`device/queueconstants_android.go`: the low-memory constants

    MaxSegmentSize             = 2048 - 32   // upstream: 65535
    PreallocatedBuffersPerPool = 256         // upstream: 0 (unbounded)

Upstream sizes every packet buffer for 64 KiB UDP GSO/GRO batches. LightWarp
uses its own batch-1 UDP bind without offloads, so each 1280-byte packet only
needs ~1.3 KiB. With upstream values a busy tunnel can pin hundreds of 64 KiB
buffers; with these it uses 2 KiB each and at most 256 of them (512 KiB).
When the cap is reached, new packets wait in the UDP socket buffer (kernel
memory) instead of the Go heap. Keep it well above `QueueStagedSize` (128):
packets staged while a handshake is pending hold buffers too.

To update: copy the same packages from a newer upstream, rewrite the import
paths and re-apply the two constants.

Second change: `device/workers.go` (+ one line in `device/device.go`) adds
`SetMaxWorkers`, a cap on the encryption/decryption/handshake goroutines
each device starts (upstream: one of each per CPU core). LightWarp runs many
devices in one process and sets it from `tunnel.workers` (default 2).
