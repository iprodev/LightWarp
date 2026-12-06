# LightWarp

**Ultra-lightweight Cloudflare WARP SOCKS5/HTTP multi-proxy pool, over userspace WireGuard or MASQUE (HTTP/3).**

[![CI](https://github.com/iprodev/LightWarp/actions/workflows/ci.yml/badge.svg)](https://github.com/iprodev/LightWarp/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/iprodev/LightWarp?sort=semver)](https://github.com/iprodev/LightWarp/releases/latest) [![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

**English** · [فارسی](README.fa.md) · [کوردی](README.ckb.md) · [中文](README.zh-CN.md) · [Русский](README.ru.md)

LightWarp turns N free (or WARP+) Cloudflare WARP accounts into N SOCKS5/HTTP
proxies, each leaving through its own WARP tunnel, plus one rotating port that
spreads connections over all healthy tunnels. All tunnels run inside **one
small static Go binary**. It needs no root, no `/dev/net/tun`, no kernel
WireGuard, no network namespaces and no Docker (only the app's optional
VPN mode uses a TUN device). Tunnels use WireGuard, or
**MASQUE**, the HTTP/3 transport of the official client, which looks like
ordinary HTTPS on UDP 443 where WireGuard is blocked.

Every WARP account gets its own port, everything listens on 127.0.0.1 by
default, and a one-line installer sets it up as a systemd service with
`status`/`test`/`export` commands. Instead of one process per proxy, every
tunnel shares a single process that is tuned for low memory.

## Memory

Measured with the real binary against a local fake WARP edge
(`tools/fakewarp`, `-masque` for the MASQUE edge), Linux amd64. Load = 4
parallel 2 MiB downloads per tunnel at the same time.

| Tunnels | Transport | Idle RSS | Peak RSS under load | Anonymous memory when idle |
|--------:|-----------|---------:|--------------------:|---------------------------:|
| 1       | WireGuard | 17 MB    | 19 MB               | 3.4 MB                     |
| 12      | WireGuard | 21 MB    | 40 MB               | 7.1 MB                     |
| 50      | WireGuard | 30 MB    | 95 MB               | 16 MB                      |
| 1       | MASQUE    | 18 MB    | 20 MB               | 3.4 MB                     |
| 12      | MASQUE    | 23 MB    | 34 MB               | 7.6 MB                     |
| 50      | MASQUE    | 32 MB    | 92 MB               | 17 MB                      |

About 13 MB of that RSS is the binary's own code pages. They are file-backed,
shared and paid once, so each extra idle tunnel costs roughly **0.3 MB**.
After a burst, the memory janitor hands freed memory back to the OS, and RSS
falls back toward the idle level as closed connections expire. These numbers
come from a 2-vCPU VM. `tunnel.workers` (default 2) caps the crypto
goroutines per tunnel, so the cost per tunnel stays the same on servers with
many cores.

How it stays small:

* **One process.** There is one Go runtime, one binary mapping and one API,
  whatever the number of tunnels.
* **A batch-1 UDP bind.** wireguard-go's default bind pre-allocates
  128 × 64 KiB receive buffers per socket. LightWarp's own bind keeps one.
* **Low-memory wireguard-go constants**, the same idea as WireGuard's iOS
  build: 2 KiB packet buffers instead of 64 KiB, and at most 256 per tunnel.
  See [`third_party/wireguard-go/LIGHTWARP.md`](third_party/wireguard-go/LIGHTWARP.md).
* **A tuned gVisor stack.** TCP buffers start at 128 KiB, auto-tune up to a
  configurable cap (`tcp_buffer_max`), and pooled 16 KiB relay buffers are reused.
* **GC tuning plus a memory janitor** that hands freed memory back to the OS
  after traffic bursts (`gc_percent`, `memory_trim`, `memory_limit`).

## Speed and CPU: WireGuard vs MASQUE

Measured with [`tools/bench`](tools/bench) against the local fake WARP edges:
4 tunnels, traffic through the per-tunnel SOCKS5 ports. LightWarp is pinned
to one core of a 2-vCPU VM (Intel Xeon 2.1 GHz, Linux amd64), and the fake
edge and the client share the other core. Each test moves 512 MiB (the
parallel one 16 × 128 MiB). The table shows the median of 4 runs per
transport, taken in alternating passes so that drift of the VM affects both;
single runs were up to 17% off the median.

| | WireGuard | MASQUE |
|---|---:|---:|
| Download, 1 connection | 835 Mbit/s | 444 Mbit/s |
| Upload, 1 connection | 750 Mbit/s | 357 Mbit/s |
| Download, 4 tunnels × 4 connections | 836 Mbit/s | 567 Mbit/s |
| CPU time per GiB, download | 8.3 s | 15.4 s |
| CPU time per GiB, upload | 10.6 s | 20.0 s |
| CPU time per GiB, 4 × 4 download | 9.0 s | 13.5 s |
| CPU at a steady 100 Mbit/s download | 12 % | 21 % |
| Peak RSS during the tests | 32 MB | 35 MB |
| Idle CPU | 0.02 % | 0.00 % |
| Idle RSS | 17.7 MB | 19.2 MB |

CPU numbers are LightWarp's own, in percent of one core.

* **WireGuard is faster and needs less CPU.** MASQUE needs 1.5–1.9× the CPU
  per byte. QUIC does more work per packet in user space than WireGuard
  (acknowledgements, loss detection, pacing and an extra copy of every
  datagram), and its congestion control runs on top of the TCP inside the
  tunnel.
* **Idle tunnels cost next to no CPU**, and idle RAM is nearly the same with
  both transports. Under load, RSS mostly holds data waiting for the slower
  side, here the client (at most `tcp_buffer_max` per connection), and it
  falls back after the transfer.
* CPU time per GiB is LightWarp's own cost: one fully busy core is enough for
  about 1040 Mbit/s of WireGuard download or 560 Mbit/s of MASQUE.
  The speeds in the table are lower because LightWarp's core was not always
  the bottleneck: in the download tests the other core (fake edge and client)
  was at least as busy.
* Over the Internet, your connection and Cloudflare usually set the speed.
  Use WireGuard where it works, and MASQUE where UDP or WireGuard is blocked
  or throttled.

Run it yourself (Linux with `taskset` and at least 2 cores):

```bash
go build -o /tmp/lightwarp ./cmd/lightwarp
go run ./tools/bench -bin /tmp/lightwarp -transports wireguard,masque,masque,wireguard -rounds 2
```

### UDP buffers

The kernel's default UDP buffers (about 208 KiB) overflow when a few TCP
flows send bursts through one tunnel, and every dropped packet slows TCP
down. LightWarp asks for 2 MiB. Without root, Linux caps that at
`net.core.rmem_max`/`wmem_max`, so the installer raises both to 4 MiB
(`--no-sysctl` skips this) and `lightwarp doctor` warns when they are lower.
With Docker or a manual install, run this on the host:

```bash
sudo sysctl -w net.core.rmem_max=4194304 net.core.wmem_max=4194304
```

With 50 WireGuard tunnels and 4 parallel 2 MiB downloads on each, the
default buffers dropped about 13,700 packets and the downloads took 33 s;
with 2 MiB buffers nothing was dropped and they took 11 s.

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
  `Reserved =` line), `wgcf-account.toml`, a MASQUE client's `config.json`,
  or another LightWarp `accounts.json` (broken entries are skipped and
  reported).
* **Health checks** via `/cdn-cgi/trace` record exit IP, colo, country and
  latency. A failing tunnel leaves the rotation, then its endpoint is
  rotated in place, then a free account is replaced. Imported and WARP+
  accounts are never discarded.
* **Two transports**: WireGuard (default) or **MASQUE** (`tunnel.transport:
  masque`): IP packets in HTTP/3 datagrams over QUIC to UDP 443, like the
  official client's newer mode. Accounts are enrolled for it automatically.
* **Failover on the rotating ports**: when the chosen tunnel turns out to be
  dead, the connection is retried on another one, and repeated failures
  trigger an immediate health check instead of waiting for the next round.
* **Safe by default**: an exposed proxy without a password refuses to start,
  per-client connection limits, bans after repeated wrong logins, bounded
  HTTP headers, and a crash while serving one client never takes the other
  tunnels down. See [Security](#security).
* **Limits**: idle connections, half-closed ones included, are closed after
  `proxy.idle_timeout` (10 min), `proxy.max_conns` (4096) caps concurrent
  clients and `proxy.max_conns_per_ip` (256) caps one public address.
* **Reload without restart**: `systemctl reload lightwarp`, `kill -HUP` or
  `lightwarp reload` applies a changed config file on the fly.
* **`lightwarp doctor`** checks the clock, DNS (including hijacked answers),
  UDP/WireGuard, QUIC/MASQUE, the UDP buffer limits, the WARP API and the
  running service, and says what to change.
* **Unique exit IPs** (`unique_ip.enabled`, off by default): when two healthy
  tunnels report the same exit IP, the one that had it first keeps it and the
  other is changed, first with a new endpoint and then, for free accounts,
  with a spare or newly registered account. The account it leaves still works
  and is kept as a spare, and at most `unique_ip.new_accounts_per_hour` (2)
  accounts are registered for this over the whole pool. After
  `unique_ip.attempts` (4) changes a tunnel keeps the duplicate and tries
  again after 30 minutes, then 1 h, 2 h... up to 12 h. WARP often shares exit
  IPv4 addresses between accounts, so this is best effort. The check uses the
  address family of the health check (IPv4, or IPv6 with
  `ip_preference: ipv6`). `lightwarp status` marks duplicates with `(dup)`.
* **Endpoint scanner** that sends a real WireGuard handshake to random
  addresses and ports in the WARP ranges and ranks them by handshake RTT.
  It can run once at start-up (`scan_on_start`).
* **Anti-DPI options**: Cloudflare `reserved` bytes, optional junk "noise"
  packets before each handshake, custom endpoints and ports.
* IPv4/IPv6 preference inside the tunnel (`ip_preference: ipv6` to egress
  over WARP IPv6). On IPv6-only servers, WARP's IPv6 endpoints are used
  automatically.
* REST API, Prometheus `/metrics`, a CLI `status`/`test`/`export`/`rotate`/`replace`/`reload`/`doctor`.
* Static binaries for Linux (amd64, arm64, armv6/7, 386, mips/mipsle
  softfloat for OpenWrt, mips64, riscv64, loong64), Android/Termux, macOS,
  Windows and FreeBSD, plus a multi-arch Docker image.

## App

The LightWarp app for **Android, Windows, macOS and Linux** puts the same
engine behind one Connect button. Download it from the
[app releases](https://github.com/iprodev/LightWarp/releases?q=app-v&expanded=true)
(tags `app-v…`; the engine keeps its own `v…` releases).

**Connect** has three modes:

* **Whole device (VPN)**, the default. On Android this is a VPN: every app and
  DNS go through the WARP tunnels, and the local network stays direct on
  Android 13+. On Windows, macOS and Linux the engine creates a TUN device
  (Wintun on Windows) and takes the default route, so it asks for
  administrator permission when you connect: UAC, the macOS password prompt
  or `pkexec`. LightWarp's own traffic to Cloudflare stays pinned to the real
  network interface, and the LAN keeps working. DNS goes through the tunnels
  to 1.1.1.1 (`resolvectl` on Linux). If the app quits or crashes, the engine
  stops by itself and undoes its routes and DNS changes.
* **System proxy** (desktops): points the system proxy at the rotating HTTP
  port and restores the old settings on disconnect. It needs no administrator
  permission and covers browsers and apps that follow the system proxy
  (Windows, macOS, GNOME).
* **Proxy only**: starts the SOCKS5/HTTP ports and changes nothing else.

The app also covers tunnels (check, new endpoint, new account), accounts
(register, import files, WARP+ keys), settings, `doctor` and logs. It comes in
English, فارسی, کوردی, 中文 and Русский. The button shows "Connected" once a
tunnel works.

**Manage a server from your phone.** Install the server with `--app`:

```bash
curl -fsSL https://raw.githubusercontent.com/iprodev/LightWarp/main/install.sh | sudo bash -s -- --app
```

This opens the management API on TCP port 9090 (`--app-port N` to change it)
with HTTPS, a self-signed certificate and a random token, and prints a link
(`lightwarp://HOST:9090?token=…&tls=1&fp=…`). In the app, open the server
menu at the top, choose *Add server* and paste the link. The app trusts only
the certificate whose fingerprint is in the link. Keep the link private: it
gives full control. Open the port in the firewall (`ufw allow 9090/tcp`);
`sudo lightwarp link` prints the link again.

Building the app yourself: `app/tool/build_engine.sh android|linux|windows|macos`,
then `flutter build …` in `app/` (Flutter 3.50). See
[`app/README.md`](app/README.md).

## Install

### Linux server (systemd)

```bash
curl -fsSL https://raw.githubusercontent.com/iprodev/LightWarp/main/install.sh | sudo bash
```

Options: `--count 12`, `--listen 0.0.0.0`, `--user U --pass P`, `--open`,
`--port 40001`, `--version v0.3.0`, `--no-sysctl`, `--app [--app-port N]`
(see [App](#app)), `--uninstall [--purge]`. The service runs
as an unprivileged `lightwarp` user with systemd sandboxing. Config lives in
`/etc/lightwarp/config.yaml` and accounts in `/var/lib/lightwarp`.

With `--listen 0.0.0.0` and no `--user/--pass`, the installer generates a
password and prints it (`--open` skips that, for ports a firewall protects).
On an upgrade it first checks the existing config with the new version and
stops, without changing anything, if that version would refuse to start. It
also raises the kernel's UDP buffer limits to 4 MiB (see
[UDP buffers](#udp-buffers); `--no-sysctl` skips this).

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

The container's config sets `allow_open_proxy: true`: inside a container the
ports are only reachable where you publish them, and the examples publish on
127.0.0.1. If you publish on a public address, mount a config with
`auth.username`/`auth.password` and `api.token`. `docker kill -s HUP
lightwarp` reloads the config. For full speed, raise the host's UDP buffer
limits (see [UDP buffers](#udp-buffers)).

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
lightwarp reload                         apply a changed config file (same as SIGHUP)
lightwarp doctor [--json]                what blocks WARP on this host/network?
lightwarp config > config.yaml           commented default configuration
lightwarp config check [-c FILE]         validate a config file
lightwarp config get KEY                 print one setting, e.g. api.token
lightwarp config set KEY=VALUE ...       change settings in the file (comments are kept)
lightwarp link [--host HOST]             the link that adds this server to the app
lightwarp run --tun                      route this computer through the pool (root/administrator)
lightwarp sysproxy on --http ADDR | off | status   desktop system proxy (used by the app)
lightwarp manage OPERATION                         accounts and settings as JSON while off (used by the app)
```

## Configuration

Every key is optional. `lightwarp config` prints all of them with their
defaults and comments. See [`config.example.yaml`](config.example.yaml).
Frequently changed keys:

```yaml
count: 12
listen: 0.0.0.0              # expose per-tunnel ports (set auth!)
public_host: 203.0.113.10    # address "lightwarp export" prints (default: auto)
auth: {username: me, password: secret, max_failures: 10, ban_time: 10m}
pool: {socks: 0.0.0.0:40000, http: 0.0.0.0:41000, strategy: least_conn}
tunnel:
  transport: masque          # HTTP/3 instead of WireGuard
  endpoints: ["162.159.192.1:2408", "188.114.97.3:4500"]   # WireGuard
  ip_preference: ipv6        # leave through WARP IPv6
  noise: {count: 5}          # filtered networks
proxy: {idle_timeout: 10m, max_conns: 4096, max_conns_per_ip: 256}
unique_ip: {enabled: true}   # one exit IP per tunnel (best effort)
memory_limit: 64MiB          # hard-ish cap for small VPSes/routers
```

## Reload without restart

Edit the config file, then run one of:

```bash
sudo systemctl reload lightwarp      # systemd (sends SIGHUP)
kill -HUP $(pidof lightwarp)         # anywhere
lightwarp reload                     # through the API, also on Windows
```

Credentials, limits, bans, the pool strategy, the health, `unique_ip`,
`warp` and memory settings, `log_level` and `api.token` apply at once to new
connections. Changed `tunnel` settings (transport, MTU, DNS, endpoints...)
rebuild the tunnels one after the other, so the pool keeps serving.
`data_dir`, `count`, the listen addresses and ports and `api.listen` need a
restart; the reload says so and keeps their running values. A file with an
error, or one that would expose a proxy without a password, is rejected and
nothing changes.

## MASQUE (HTTP/3)

```yaml
tunnel:
  transport: masque
```

MASQUE carries the tunnel's IP packets in HTTP/3 datagrams (CONNECT-IP,
RFC 9484) over QUIC, the protocol the official WARP client uses besides
WireGuard. On the wire it looks like any HTTP/3 connection to UDP 443, which
helps on networks that block or throttle WireGuard.

* Accounts registered by LightWarp (or imported with their API token) are
  enrolled for MASQUE automatically: a new ECDSA key is sent to the WARP API
  and saved in `accounts.json`. Cloudflare keeps one key per device, so
  switching back to `wireguard` enrolls the WireGuard key again. Accounts from
  WireGuard `.conf` files have no token and stay on WireGuard.
* Endpoints: the address the API returns (`162.159.198.1`, IPv6
  `2606:4700:103::1`) on UDP 443, then 500, 1701, 4500, 4443, 8443 and 8095.
  Override them with `tunnel.masque.endpoints`. Rotation and recovery work
  like with WireGuard; a broken QUIC connection reconnects on its own.
* The endpoint's TLS certificate is pinned to the key from the API.
* The scanner and `scan_on_start` are for WireGuard; `lightwarp doctor`
  shows whether QUIC reaches the MASQUE edge from your network.
* Memory is about the same as WireGuard, but MASQUE needs 1.5–1.9× the CPU
  per byte (see [Speed and CPU](#speed-and-cpu-wireguard-vs-masque)). The
  binary is about 1.7 MB bigger because of the QUIC library.

## Security

* **No open proxies by accident.** LightWarp refuses to start when a proxy
  port (`listen`, `pool.socks`, `pool.http`) is reachable from other hosts
  without `auth`, or the API (`api.listen`) without `api.token`. Bind to
  127.0.0.1, set credentials, or, only for ports a firewall protects, set
  `allow_open_proxy: true`. `lightwarp config check` tells you before a
  restart.
* **Per-client limits.** One public address (an IPv6 client counts per /64)
  may hold at most `proxy.max_conns_per_ip` connections, so it cannot use up
  `proxy.max_conns` with half-open handshakes.
* **Login bans.** After `auth.max_failures` (10) wrong passwords in a row an
  address is refused for `auth.ban_time` (10 min); the same applies to wrong
  API tokens. A request without credentials (the usual first HTTP request)
  does not count.
* Loopback, private (RFC 1918/ULA), link-local and CGNAT/Tailscale client
  addresses are exempt from the per-address limit and from bans: behind Docker
  port publishing or a NAT all local clients share one address.
* HTTP request headers are limited to 64 KiB (431 above that), checked before
  the password, and upstream response headers to 256 KiB.
* A panic while serving a client or in a background task is logged and only
  ends that client or task.
* Broken entries in `accounts.json` (for example `null` or missing keys) are
  skipped with a warning instead of stopping the service.

## Filtered networks (e.g. Iran)

1. Run `lightwarp doctor`. It shows a wrong clock, hijacked DNS answers
   (`10.10.34.x`), whether WireGuard handshakes and QUIC get through, and
   whether the WARP API is reachable.
2. Run `lightwarp scan --top 10 -o endpoints.txt`. Add `--noise 5` and/or
   `-6` if nothing answers.
3. Put the results under `tunnel.endpoints`, or set `tunnel.scan_on_start: true`.
4. Try `tunnel.noise.count: 5`–`10`.
5. If WireGuard stays blocked but QUIC works, set `tunnel.transport: masque`.
6. If the registration API is blocked, import accounts made elsewhere with
   `lightwarp import`. Once one tunnel works, new registrations and MASQUE
   enrollments go through it automatically.

## API

`api.listen` (default `127.0.0.1:9090`, optional bearer `api.token`):

| Method | Path | |
|---|---|---|
| GET  | `/api/status` | full status JSON |
| GET  | `/api/export?format=list\|json&healthy=1&type=socks\|http` | proxy URLs |
| POST | `/api/check` | health-check all tunnels now |
| POST | `/api/slots/{n}/check` · `/rotate` · `/replace` | per-tunnel actions |
| POST | `/api/reload` | re-read the config file (like SIGHUP) |
| GET  | `/api/info` | version, system, config path, whether it can restart |
| GET · POST | `/api/accounts` | list · register (`{"count": 2, "license": "…"}`) |
| POST | `/api/accounts/import` | import an account file (the body is the file) |
| POST | `/api/accounts/{n}/license` | apply a WARP+ key (`{"key": "…"}`) |
| DELETE | `/api/accounts/{n}?unregister=1` | remove an account |
| GET · PUT · PATCH | `/api/config` | read · replace the file · change keys (`{"pool.strategy": "sticky"}`), then reload |
| GET  | `/api/doctor` | network checks |
| GET  | `/api/logs?after=N` | recent log lines |
| POST | `/api/restart` | restart in place (not on Windows) |
| POST | `/api/shutdown` | stop LightWarp |
| GET  | `/metrics` | Prometheus |
| GET  | `/healthz` | 200 when at least one tunnel is healthy |

`api.tls: true` serves the API over HTTPS with a self-signed certificate
(`api-cert.pem` in the data directory); `lightwarp link` prints its
fingerprint. The CLI's `status`/`test`/`export` trust it the same way.

## How it works

```
client ──SOCKS5/HTTP──► LightWarp (one process)
                         ├─ slot 1: gVisor TCP/IP ─► wireguard-go ─► batch-1 UDP ─► WARP edge ─► Internet
                         ├─ slot 2: gVisor TCP/IP ─► CONNECT-IP over HTTP/3 (QUIC, UDP 443) ─► WARP MASQUE edge
                         ├─ slot 3: …
                         └─ rotating port → picks a healthy slot per connection
```

Each slot owns an account, a userspace WireGuard device or MASQUE connection,
and a gVisor network stack. The proxy front-ends dial straight into that stack, so packets never
touch the host's routing table.

## Development

```bash
make test                                   # unit + end-to-end tests (no Cloudflare needed)
go run ./tools/fakewarp -n 12 -dir /tmp/b   # local fake WARP edge + config (-masque: MASQUE edge)
go run ./cmd/lightwarp run -c /tmp/b/config.yaml
go build -o /tmp/lightwarp ./cmd/lightwarp
go run ./tools/bench -bin /tmp/lightwarp    # speed, CPU and RAM: WireGuard vs MASQUE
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

The app has its own releases (tags `app-vX.Y.Z`, *Actions → App release*),
built from the same commit as the engine inside it. The rest of this section
is about the engine.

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
(BSD-3-Clause), [quic-go](https://github.com/quic-go/quic-go) and
[qpack](https://github.com/quic-go/qpack) (MIT) for MASQUE. The WARP API client
follows [wgcf](https://github.com/ViRb3/wgcf)'s implementation (MIT); the
details of Cloudflare's MASQUE protocol were documented by
[usque](https://github.com/Diniboy1123/usque) (MIT).

LightWarp is not affiliated with Cloudflare. WARP is a Cloudflare service:
follow its terms of service.
