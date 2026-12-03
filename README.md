# LightWarp

**Ultra-lightweight Cloudflare WARP SOCKS5/HTTP multi-proxy pool, in userspace WireGuard.**

[![CI](https://github.com/iprodev/LightWarp/actions/workflows/ci.yml/badge.svg)](https://github.com/iprodev/LightWarp/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/iprodev/LightWarp?sort=semver)](https://github.com/iprodev/LightWarp/releases/latest) [![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

**English** · [فارسی](README.fa.md) · [کوردی](README.ckb.md) · [中文](README.zh-CN.md)

LightWarp turns N free (or WARP+) Cloudflare WARP accounts into N SOCKS5/HTTP
proxies, each leaving through its own WARP tunnel, plus one rotating port that
spreads connections over all healthy tunnels. All tunnels run inside **one
small static Go binary**. It needs no root, no `/dev/net/tun`, no kernel
WireGuard, no network namespaces and no Docker.

Every WARP account gets its own port, everything listens on 127.0.0.1 by
default, and a one-line installer sets it up as a systemd service with
`status`/`test`/`export` commands. Instead of one process per proxy, every
tunnel shares a single process that is tuned for low memory.

## Memory

Measured with the real binary against a local fake WARP edge
(`tools/fakewarp`), Linux amd64. Load = 4 parallel 2 MiB downloads per tunnel
at the same time.

| Tunnels | Idle RSS | Peak RSS under load | Anonymous memory when idle |
|--------:|---------:|--------------------:|---------------------------:|
| 1       | 15 MB    | 18 MB               | 2.8 MB                     |
| 12      | 19 MB    | 32 MB               | 6.3 MB                     |
| 50      | 28 MB    | 68 MB               | 15 MB                      |

About 12 MB of that RSS is the binary's own code pages. They are file-backed,
shared and paid once, so each extra idle tunnel costs roughly **0.3 MB**.
After a burst, memory goes back toward the idle level within about a minute.
These numbers come from a 2-vCPU VM. `tunnel.workers` (default 2) caps the
crypto goroutines per tunnel, so the cost per tunnel stays the same on
servers with many cores.

How it stays small:

* **One process.** There is one Go runtime, one binary mapping and one API,
  whatever the number of tunnels.
* **A batch-1 UDP bind.** wireguard-go's default bind pre-allocates
  128 × 64 KiB receive buffers per socket. LightWarp's own bind keeps one.
* **Low-memory wireguard-go constants**, the same idea as WireGuard's iOS
  build: 2 KiB packet buffers instead of 64 KiB, and at most 1024 per tunnel.
  See [`third_party/wireguard-go/LIGHTWARP.md`](third_party/wireguard-go/LIGHTWARP.md).
* **A tuned gVisor stack.** TCP buffers start at 128 KiB, auto-tune up to a
  configurable cap (`tcp_buffer_max`), and pooled 16 KiB relay buffers are reused.
* **GC tuning plus a memory janitor** that hands freed memory back to the OS
  after traffic bursts (`gc_percent`, `memory_trim`, `memory_limit`).

## Features

* N WARP tunnels → N SOCKS5 ports (`40001…`), optional HTTP ports per tunnel,
  and a **rotating SOCKS5 port (`40000`) and HTTP port (`41000`)**.
  Strategies: `round_robin`, `random`, `least_conn` and `sticky` (same client
  IP gets the same tunnel).
* SOCKS5 `CONNECT` and **`UDP ASSOCIATE`**, HTTP `CONNECT` and plain HTTP with
  keep-alive, optional username/password auth. Remote DNS goes through the
  tunnel (`socks5h`).
* **Automatic account registration** using the Android app's TLS fingerprint.
  It respects Cloudflare's ~6-per-burst limit (HTTP 429 back-off), can
  register through an already working tunnel, and can apply a WARP+ license.
* **Import** WireGuard `.conf` (wgcf, warp-plus, Hiddify exports, including a
  `Reserved =` line), `wgcf-account.toml`, or another LightWarp `accounts.json`.
* **Health checks** via `/cdn-cgi/trace` record exit IP, colo, country and
  latency. A failing tunnel leaves the rotation, then its endpoint is
  rotated in place, then a free account is replaced. Imported and WARP+
  accounts are never discarded.
* **Failover on the rotating ports**: when the chosen tunnel turns out to be
  dead, the connection is retried on another one, and repeated failures
  trigger an immediate health check instead of waiting for the next round.
* **Limits**: idle connections, half-closed ones included, are closed after
  `proxy.idle_timeout` (10 min), and `proxy.max_conns` (4096) caps the number
  of concurrent clients.
* **Unique exit IPs** (`unique_ip.enabled`, off by default): when two healthy
  tunnels report the same exit IP, the one that had it first keeps it and the
  other is changed, first with a new endpoint and then, for free accounts,
  with a spare or newly registered account. After `unique_ip.attempts` (4)
  changes it keeps the duplicate and tries again 30 minutes later. WARP often
  shares exit IPv4 addresses between accounts, so this is best effort. The
  check uses the address family of the health check (IPv4, or IPv6 with
  `ip_preference: ipv6`). `lightwarp status` marks duplicates with `(dup)`.
* **Endpoint scanner** that sends a real WireGuard handshake to random
  addresses and ports in the WARP ranges and ranks them by handshake RTT.
  It can run once at start-up (`scan_on_start`).
* **Anti-DPI options**: Cloudflare `reserved` bytes, optional junk "noise"
  packets before each handshake, custom endpoints and ports.
* IPv4/IPv6 preference inside the tunnel (`ip_preference: ipv6` to egress
  over WARP IPv6). On IPv6-only servers, WARP's IPv6 endpoints are used
  automatically.
* REST API, Prometheus `/metrics`, a CLI `status`/`test`/`export`/`rotate`/`replace`.
* Static binaries for Linux (amd64, arm64, armv6/7, 386, mips/mipsle
  softfloat for OpenWrt, mips64, riscv64, loong64), Android/Termux, macOS,
  Windows and FreeBSD, plus a multi-arch Docker image.

## Install

### Linux server (systemd)

```bash
curl -fsSL https://raw.githubusercontent.com/iprodev/LightWarp/main/install.sh | sudo bash
```

Options: `--count 12`, `--listen 0.0.0.0`, `--user U --pass P`, `--port 40001`,
`--version v0.1.0`, `--uninstall [--purge]`. The service runs as an
unprivileged `lightwarp` user with systemd sandboxing. Config lives in
`/etc/lightwarp/config.yaml` and accounts in `/var/lib/lightwarp`.

Account commands (`sudo lightwarp register`, `import`, `license`, `remove`)
are safe while the service runs: the account file is locked during changes
and keeps its owner, and the service picks up new accounts as spares.

### Docker

```bash
docker run -d --name lightwarp --restart unless-stopped \
  -v lightwarp-data:/data \
  -p 127.0.0.1:40000-40004:40000-40004 -p 127.0.0.1:41000:41000 -p 127.0.0.1:9090:9090 \
  ghcr.io/iprodev/lightwarp:latest
```

Or use [`docker-compose.yml`](docker-compose.yml).

The image has a built-in `HEALTHCHECK` (`lightwarp status -q`), so
`docker ps` shows the container as unhealthy when a tunnel is down.

### Single binary, Android/Termux

Download a binary from [Releases](https://github.com/iprodev/LightWarp/releases),
then:

```bash
chmod +x lightwarp-linux-amd64
./lightwarp-linux-amd64 run -n 4       # data goes to ./data
```

On Termux use `lightwarp-android-arm64` the same way. No root is needed.

## Use the proxies

```bash
curl --socks5-hostname 127.0.0.1:40001 https://www.cloudflare.com/cdn-cgi/trace   # tunnel 1
curl --socks5-hostname 127.0.0.1:40000 https://ifconfig.co                        # rotating
curl -x http://127.0.0.1:41000 https://ifconfig.co                                # rotating HTTP
```

```python
import random, requests
proxies = [f"socks5h://127.0.0.1:{p}" for p in range(40001, 40013)]
p = random.choice(proxies)
requests.get("https://api.example.com", proxies={"http": p, "https": p})
```

```js
import { SocksProxyAgent } from "socks-proxy-agent";
const agent = new SocksProxyAgent("socks5h://127.0.0.1:40000");
await fetch("https://ifconfig.co", { agent });
```

Use a per-tunnel port when you need a stable exit IP (session affinity). Use
the rotating port to spread load.

## Commands

```
lightwarp run [-c config.yaml] [-n N]    start the pool
lightwarp status [-q] [--min-healthy N] tunnels, exit IPs, latency, traffic, RAM
lightwarp test [-q] [--min-healthy N]   health-check every tunnel now
lightwarp export [list|json] [--host IP] proxy URLs (pipe into your app)
lightwarp rotate N | replace N           new endpoint / new account for tunnel N
lightwarp register -n 5 [--license KEY]  register accounts
lightwarp import wgcf-profile.conf ...   import accounts
lightwarp accounts                       list stored accounts
lightwarp license 3 XXXX-XXXX-XXXX       apply a WARP+ key to account #3
lightwarp remove 3 [--delete]            drop an account
lightwarp scan [-n 300] [--top 10] [-o endpoints.txt] [--noise 5] [-6]
lightwarp config > config.yaml           commented default configuration
```

## Configuration

Every key is optional. `lightwarp config` prints all of them with their
defaults and comments. See [`config.example.yaml`](config.example.yaml).
Frequently changed keys:

```yaml
count: 12
listen: 0.0.0.0              # expose per-tunnel ports (set auth!)
public_host: 203.0.113.10    # address "lightwarp export" prints (default: auto)
auth: {username: me, password: secret}
pool: {socks: 0.0.0.0:40000, http: 0.0.0.0:41000, strategy: least_conn}
tunnel:
  endpoints: ["162.159.192.1:2408", "188.114.97.3:4500"]
  ip_preference: ipv6        # leave through WARP IPv6
  noise: {count: 5}          # filtered networks
proxy: {idle_timeout: 10m, max_conns: 4096}
unique_ip: {enabled: true}   # one exit IP per tunnel (best effort)
memory_limit: 64MiB          # hard-ish cap for small VPSes/routers
```

## Filtered networks (e.g. Iran)

1. Run `lightwarp scan --top 10 -o endpoints.txt`. Add `--noise 5` and/or
   `-6` if nothing answers.
2. Put the results under `tunnel.endpoints`, or set `tunnel.scan_on_start: true`.
3. Try `tunnel.noise.count: 5`–`10`.
4. If the registration API is blocked, import accounts made elsewhere with
   `lightwarp import`. Once one tunnel works, new registrations go through it
   automatically.

## API

`api.listen` (default `127.0.0.1:9090`, optional bearer `api.token`):

| Method | Path | |
|---|---|---|
| GET  | `/api/status` | full status JSON |
| GET  | `/api/export?format=list\|json&healthy=1&type=socks\|http` | proxy URLs |
| POST | `/api/check` | health-check all tunnels now |
| POST | `/api/slots/{n}/check` · `/rotate` · `/replace` | per-tunnel actions |
| GET  | `/metrics` | Prometheus |
| GET  | `/healthz` | 200 when at least one tunnel is healthy |

## How it works

```
client ──SOCKS5/HTTP──► LightWarp (one process)
                         ├─ slot 1: gVisor TCP/IP ─► wireguard-go ─► batch-1 UDP ─► WARP edge ─► Internet
                         ├─ slot 2: …
                         └─ rotating port → picks a healthy slot per connection
```

Each slot owns an account, a userspace WireGuard device and a gVisor network
stack. The proxy front-ends dial straight into that stack, so packets never
touch the host's routing table.

## Development

```bash
make test                                   # unit + end-to-end tests (no Cloudflare needed)
go run ./tools/fakewarp -n 12 -dir /tmp/b   # local fake WARP edge + config
go run ./cmd/lightwarp run -c /tmp/b/config.yaml
scripts/build-release.sh v0.1.0             # all release binaries into ./dist
```

## Health checks and exit codes

`lightwarp status` and `lightwarp test` exit with **0** when every tunnel is
healthy and **1** when at least one is not (or the API cannot be reached).
`test` checks every tunnel first; `status` uses the last results, so it is
cheap enough to run every few seconds.

```bash
lightwarp status -q                  # silent unless unhealthy: Docker, cron, monitoring
lightwarp status -q --min-healthy 8  # tolerate broken tunnels as long as 8 work
```

Docker uses exit code 1 for "unhealthy" (2 is reserved), which is what these
commands return. Over HTTP, `GET /healthz?min=all` (or `?min=8`) answers 200 or
503 the same way.

## Releases and versioning

Versions follow [semantic versioning](https://semver.org) and are git tags
(`v1.2.3`). Every release ships all binaries, `sha256sums.txt`, and the Docker
image under the git tag and without the `v`: `ghcr.io/iprodev/lightwarp:v1.2.3`
and `:1.2.3`, plus `:1.2` and `:latest`. (v0.1.1 was published only as
`:v0.1.1`, `:0.1` and `:latest`.) The version is compiled into the binary
(`lightwarp version`).

* **From the browser or phone:** *Actions → Release → Run workflow*. Pick
  `patch` (v0.1.0 → v0.1.1), `minor` (→ v0.2.0) or `major` (→ v1.0.0), or type
  an exact version such as `v1.0.0-beta.1`. The workflow creates the tag,
  builds, and publishes the release.
* **From git:** `git tag v0.2.0 && git push origin v0.2.0`.

Versions with a suffix (`-beta.1`) are published as pre-releases and do not
move the `latest` Docker tag. The installer takes `--version vX.Y.Z` to pin
one. After the first Docker publish, set the `lightwarp` package to public
under *Packages* if others should pull it without logging in.

## Credits and license

MIT © 2026 Hemin Chawroka Yekshava.

Includes [wireguard-go](https://git.zx2c4.com/wireguard-go) (MIT, vendored
with low-memory constants), and uses [gVisor](https://gvisor.dev)'s netstack
(Apache-2.0) and [uTLS](https://github.com/refraction-networking/utls)
(BSD-3-Clause). The WARP API client follows [wgcf](https://github.com/ViRb3/wgcf)'s
implementation (MIT).

LightWarp is not affiliated with Cloudflare. WARP is a Cloudflare service:
follow its terms of service.
