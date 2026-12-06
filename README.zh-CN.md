# LightWarp

[![CI](https://github.com/iprodev/LightWarp/actions/workflows/ci.yml/badge.svg)](https://github.com/iprodev/LightWarp/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/iprodev/LightWarp?sort=semver)](https://github.com/iprodev/LightWarp/releases/latest) [![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

[English](README.md) · [فارسی](README.fa.md) · [کوردی](README.ckb.md) · **中文** · [Русский](README.ru.md)

**基于用户态 WireGuard 或 MASQUE（HTTP/3）的超轻量 Cloudflare WARP SOCKS5/HTTP 多代理池。**

LightWarp 把 N 个免费（或 WARP+）Cloudflare WARP 账户变成 N 个 SOCKS5/HTTP 代理，每个代理都从自己的 WARP 隧道出口。另有一个轮换端口，会把连接分配到所有健康的隧道上。所有隧道都运行在**一个小巧的静态 Go 二进制文件**里：不需要 root、`/dev/net/tun`、内核 WireGuard、网络命名空间，也不需要 Docker（只有应用的可选 VPN 模式会用到 TUN 网卡）。隧道可以使用 WireGuard，也可以使用 **MASQUE**：官方客户端的 HTTP/3 传输方式，在网络上看起来就像访问 UDP 443 的普通 HTTPS，适合 WireGuard 被封锁的网络。

每个 WARP 账户都有自己的端口，默认只监听 127.0.0.1，一行命令即可安装为 systemd 服务，并提供 `status`/`test`/`export` 命令。所有隧道共享同一个为低内存优化的进程，而不是每个代理一个进程。

## 内存占用

以下数据用真实二进制文件对接本机的模拟 WARP 节点（`tools/fakewarp`，加 `-masque` 则为 MASQUE 节点）测得，平台为 Linux amd64。“负载”指每条隧道同时进行 4 个 2 MiB 下载。

| 隧道数 | 传输方式 | 空闲 RSS | 负载下峰值 RSS | 空闲时匿名内存 |
|------:|------|------:|------:|------:|
| 1  | WireGuard | 17 MB | 19 MB | 3.4 MB |
| 12 | WireGuard | 21 MB | 40 MB | 7.1 MB |
| 50 | WireGuard | 30 MB | 95 MB | 16 MB  |
| 1  | MASQUE    | 18 MB | 20 MB | 3.4 MB |
| 12 | MASQUE    | 23 MB | 34 MB | 7.6 MB |
| 50 | MASQUE    | 32 MB | 92 MB | 17 MB  |

其中约 13 MB 是二进制文件自身的代码页。这部分由文件映射、可共享，而且只计算一次，因此每多一条空闲隧道只增加约 **0.3 MB**。流量突发结束后，内存清理器会把释放的内存归还给操作系统，随着已关闭的连接过期，RSS 逐渐回落到空闲水平。以上数据来自一台 2 vCPU 的虚拟机；`tunnel.workers`（默认 2）限制了每条隧道的加密 goroutine 数量，因此在多核服务器上每条隧道的开销保持不变。

为什么这么轻：

* **单进程。** 无论有多少条隧道，都只有一个 Go 运行时、一份二进制映射和一个 API。
* **批量为 1 的 UDP bind。** wireguard-go 默认的 bind 会为每个套接字预分配 128 × 64 KiB 的接收缓冲区，LightWarp 自己的 bind 只保留一个。
* **低内存版 wireguard-go 常量**，思路与 WireGuard 的 iOS 版本相同：数据包缓冲区为 2 KiB 而不是 64 KiB，每条隧道最多 256 个。详见 [`third_party/wireguard-go/LIGHTWARP.md`](third_party/wireguard-go/LIGHTWARP.md)。
* **调优过的 gVisor 协议栈。** TCP 缓冲区从 128 KiB 起步，自动增长到可配置的上限（`tcp_buffer_max`）；16 KiB 的转发缓冲区通过池复用。
* **GC 调优加内存清理器**，在流量突发后把释放的内存归还给操作系统（`gc_percent`、`memory_trim`、`memory_limit`）。

## 速度与 CPU：WireGuard 对比 MASQUE

使用 [`tools/bench`](tools/bench) 对接本机的模拟 WARP 节点测得：4 条隧道，流量经过每条隧道各自的 SOCKS5 端口。LightWarp 被绑定在一台 2 vCPU 虚拟机（Intel Xeon 2.1 GHz，Linux amd64）的一个核心上，模拟节点和客户端共用另一个核心。每项测试传输 512 MiB（并行测试为 16 × 128 MiB）。表中为每种传输方式 4 次运行的中位数；两种方式交替运行，使虚拟机的性能波动对两者的影响相同；单次运行与中位数的偏差最大为 17%。

| | WireGuard | MASQUE |
|---|---:|---:|
| 下载，1 个连接 | 835 Mbit/s | 444 Mbit/s |
| 上传，1 个连接 | 750 Mbit/s | 357 Mbit/s |
| 下载，4 条隧道 × 4 个连接 | 836 Mbit/s | 567 Mbit/s |
| 每 GiB 的 CPU 时间，下载 | 8.3 s | 15.4 s |
| 每 GiB 的 CPU 时间，上传 | 10.6 s | 20.0 s |
| 每 GiB 的 CPU 时间，4 × 4 下载 | 9.0 s | 13.5 s |
| 以 100 Mbit/s 持续下载时的 CPU | 12 % | 21 % |
| 测试期间的峰值 RSS | 32 MB | 35 MB |
| 空闲 CPU | 0.02 % | 0.00 % |
| 空闲 RSS | 17.7 MB | 19.2 MB |

CPU 数据只计 LightWarp 本身，以单个核心的百分比表示。

* **WireGuard 更快，也更省 CPU。** MASQUE 每字节需要 1.5–1.9 倍的 CPU：QUIC 在用户态为每个数据包做的工作比 WireGuard 多（确认、丢包检测、发送节奏控制，以及每个 datagram 多一次拷贝），而且它的拥塞控制叠加在隧道内的 TCP 之上。
* **空闲隧道几乎不占 CPU**，两种传输方式的空闲内存也基本相同。负载下的 RSS 主要是等待较慢一方（这里是客户端）的数据（每个连接最多 `tcp_buffer_max`），传输结束后会回落。
* 每 GiB 的 CPU 时间是 LightWarp 自身的开销：一个满载的核心大约能承载 1040 Mbit/s 的 WireGuard 下载，或 560 Mbit/s 的 MASQUE 下载。表中的速度低于这个数，因为瓶颈并不总在 LightWarp 的核心上：在下载测试中，另一个核心（模拟节点和客户端）至少同样繁忙。
* 在真实网络中，速度通常取决于你的网络和 Cloudflare。能用 WireGuard 的地方就用 WireGuard；UDP 或 WireGuard 被封锁或限速时再用 MASQUE。

自己运行（需要 Linux、`taskset` 和至少 2 个核心）：

```bash
go build -o /tmp/lightwarp ./cmd/lightwarp
go run ./tools/bench -bin /tmp/lightwarp -transports wireguard,masque,masque,wireguard -rounds 2
```

### UDP 缓冲区

内核默认的 UDP 缓冲区（约 208 KiB）在几个 TCP 流同时经由一条隧道突发发送时会溢出，而每丢一个包都会让 TCP 降速。LightWarp 会申请 2 MiB 的缓冲区。没有 root 权限时，Linux 会把它限制在 `net.core.rmem_max`/`wmem_max` 以内，因此安装脚本会把这两个值提高到 4 MiB（`--no-sysctl` 可跳过），`lightwarp doctor` 也会在它们偏低时发出警告。使用 Docker 或手动安装时，请在宿主机上运行：

```bash
sudo sysctl -w net.core.rmem_max=4194304 net.core.wmem_max=4194304
```

在 50 条 WireGuard 隧道、每条同时进行 4 个 2 MiB 下载的测试中，默认缓冲区丢弃了约 13,700 个数据包，下载耗时 33 秒；使用 2 MiB 缓冲区时没有丢包，耗时 11 秒。

## 功能

* N 条 WARP 隧道对应 N 个 SOCKS5 端口（`40001…`），每条隧道可另开 HTTP 端口，并提供**轮换 SOCKS5 端口（`40000`）和 HTTP 端口（`41000`）**。分配策略：`round_robin`、`random`、`least_conn` 和 `sticky`（同一客户端 IP 始终走同一条隧道）。
* SOCKS5 支持 `CONNECT` 和 **`UDP ASSOCIATE`**；HTTP 支持 `CONNECT` 和普通请求（含 keep-alive）；可选用户名/密码认证。远程 DNS 在隧道内解析（`socks5h`）。
* **自动注册账户**，使用安卓客户端的 TLS 指纹。遵守 Cloudflare 每批约 6 个的注册限制（收到 HTTP 429 后自动退避），可以经由已连通的隧道注册，也能应用 WARP+ 许可证。
* **导入** WireGuard `.conf`（wgcf、warp-plus、Hiddify 导出的文件，包括 `Reserved =` 行）、`wgcf-account.toml`、MASQUE 客户端的 `config.json` 或其他 LightWarp 的 `accounts.json`（损坏的条目会被跳过并报告）。
* **健康检查**通过 `/cdn-cgi/trace` 记录出口 IP、机房、国家和延迟。出问题的隧道会先退出轮换，然后原地切换 endpoint，最后替换其免费账户。导入的账户和 WARP+ 账户永远不会被自动丢弃。
* **两种传输方式**：WireGuard（默认）或 **MASQUE**（`tunnel.transport: masque`）：IP 数据包封装在 HTTP/3 datagram 中，经 QUIC 发往 UDP 443，与官方客户端较新的模式相同。账户会自动注册（enroll）该方式所需的密钥。
* **轮换端口故障转移**：如果选中的隧道已失效，连接会改用另一条隧道重试；连续失败会立即触发健康检查，而不是等到下一轮。
* **默认安全**：对外开放且没有密码的代理不会启动；限制每个客户端的连接数；连续输错密码会被封禁；HTTP 请求头大小受限；处理某个客户端时出错不会拖垮其他隧道。详见[安全](#安全)。
* **限制**：空闲连接（包括半关闭的连接）在 `proxy.idle_timeout`（10 分钟）后关闭，`proxy.max_conns`（4096）限制并发客户端数量，`proxy.max_conns_per_ip`（256）限制单个公网地址。
* **无需重启即可重载**：`systemctl reload lightwarp`、`kill -HUP` 或 `lightwarp reload` 会即时应用修改后的配置文件。
* **`lightwarp doctor`** 检查系统时钟、DNS（包括被劫持的应答）、UDP/WireGuard、QUIC/MASQUE、UDP 缓冲区上限、WARP API 以及正在运行的服务，并给出修改建议。
* **唯一出口 IP**（`unique_ip.enabled`，默认关闭）：当两条健康的隧道报告相同的出口 IP 时，先拿到该 IP 的隧道保留它，另一条会被更换：先换 endpoint，对免费账户再换成备用或新注册的账户。被换下的账户仍然可用，会作为备用保留；整个代理池为此每小时最多注册 `unique_ip.new_accounts_per_hour`（2）个账户。尝试 `unique_ip.attempts`（4）次后会暂时保留重复的 IP，并在 30 分钟、1 小时、2 小时……最长 12 小时后再试。WARP 经常让多个账户共用出口 IPv4，所以这只是尽力而为。比较使用的是健康检查所用的地址族（IPv4；设置 `ip_preference: ipv6` 时为 IPv6）。`lightwarp status` 会用 `(dup)` 标出重复项。
* **Endpoint 扫描器**：向 WARP 地址段内随机的 IP 和端口发送真实的 WireGuard 握手，并按握手 RTT 排序。也可以在启动时自动运行（`scan_on_start`）。
* **抗 DPI 选项**：Cloudflare 的 `reserved` 字节、每次握手前可选的“噪声”垃圾包、自定义 endpoint 和端口。
* 隧道内的 IPv4/IPv6 优先级（设置 `ip_preference: ipv6` 即可通过 WARP IPv6 出口）。在仅有 IPv6 的服务器上会自动使用 WARP 的 IPv6 endpoint。
* REST API、Prometheus `/metrics`，以及 `status`/`test`/`export`/`rotate`/`replace`/`reload`/`doctor` 命令。
* 静态二进制文件覆盖 Linux（amd64、arm64、armv6/7、386、OpenWrt 用的 mips/mipsle softfloat、mips64、riscv64、loong64）、Android/Termux、macOS、Windows 和 FreeBSD，另有多架构 Docker 镜像。

## 应用

LightWarp 应用支持 **Android、Windows、macOS 和 Linux**，把同一个引擎放在一个“连接”按钮后面。请从[应用发布页](https://github.com/iprodev/LightWarp/releases?q=app-v&expanded=true)下载（标签为 `app-v…`；引擎仍使用自己的 `v…` 发布）。

“连接”有三种模式：

* **整台设备（VPN）**，默认模式。在 Android 上是一个 VPN：所有应用和 DNS 都经由 WARP 隧道，Android 13 及以上版本的局域网保持直连。在 Windows、macOS 和 Linux 上，引擎会创建一个 TUN 网卡（Windows 上为 Wintun）并接管默认路由，因此连接时会请求管理员权限：UAC、macOS 的密码提示或 `pkexec`。LightWarp 自己发往 Cloudflare 的流量固定走真实网卡，局域网照常可用。DNS 经隧道发往 1.1.1.1（Linux 上通过 `resolvectl`）。如果应用退出或崩溃，引擎会自行停止，并撤销它对路由和 DNS 的修改。
* **系统代理**（桌面）：把系统代理指向轮换 HTTP 端口，断开时恢复原来的设置。无需管理员权限，覆盖遵循系统代理的浏览器和应用（Windows、macOS、GNOME）。
* **仅代理**：只启动 SOCKS5/HTTP 端口，不改动其他任何设置。

应用还包括隧道（检测、更换端点、更换账户）、账户（注册、导入文件、WARP+ 密钥）、设置、`doctor` 和日志，界面提供 English、فارسی、کوردی、中文 和 Русский。至少有一条隧道正常工作时，按钮才显示“已连接”。

**用手机管理服务器。** 安装服务器时加上 `--app`：

```bash
curl -fsSL https://raw.githubusercontent.com/iprodev/LightWarp/main/install.sh | sudo bash -s -- --app
```

这会在 TCP 端口 9090（可用 `--app-port N` 修改）上开启管理 API，使用 HTTPS、自签名证书和随机令牌，并输出一个链接（`lightwarp://HOST:9090?token=…&tls=1&fp=…`）。在应用中打开页面顶部的服务器菜单，选择“添加服务器”并粘贴链接。应用只信任指纹与链接中一致的证书。请妥善保管该链接：它可以完全控制服务器。在防火墙中放行该端口（`ufw allow 9090/tcp`）；`sudo lightwarp link` 可再次输出链接。

自行构建应用：`app/tool/build_engine.sh android|linux|windows|macos`，然后在 `app/` 中运行 `flutter build …`（Flutter 3.50）。详见 [`app/README.md`](app/README.md)。

## 安装

### Linux 服务器（systemd）

```bash
curl -fsSL https://raw.githubusercontent.com/iprodev/LightWarp/main/install.sh | sudo bash
```

可用选项：`--count 12`、`--listen 0.0.0.0`、`--user U --pass P`、`--open`、`--port 40001`、`--version v0.3.0`、`--no-sysctl`、`--app [--app-port N]`（见[应用](#应用)）、`--uninstall [--purge]`。服务以无特权用户 `lightwarp` 运行，并启用了 systemd 沙箱。配置文件在 `/etc/lightwarp/config.yaml`，账户数据在 `/var/lib/lightwarp`。

使用 `--listen 0.0.0.0` 且未提供 `--user/--pass` 时，安装脚本会生成一个密码并显示出来（`--open` 则不生成，适用于有防火墙保护的端口）。升级时会先用新版本检查现有配置；如果新版本无法用该配置启动，脚本会在不做任何改动的情况下停止。安装脚本还会把内核的 UDP 缓冲区上限提高到 4 MiB（见 [UDP 缓冲区](#udp-缓冲区)；`--no-sysctl` 可跳过）。

服务运行期间也可以安全地执行账户命令（`sudo lightwarp register`、`import`、`license`、`remove`）：修改时账户文件会被加锁并保持原有属主，服务会把新账户作为备用账户使用。

### Docker

```bash
docker run -d --name lightwarp --restart unless-stopped \
  -v lightwarp-data:/data \
  -p 127.0.0.1:40000-40004:40000-40004 -p 127.0.0.1:41000:41000 -p 127.0.0.1:9090:9090 \
  ghcr.io/iprodev/lightwarp:latest
```

也可以使用 [`docker-compose.yml`](docker-compose.yml)。

镜像内置了 `HEALTHCHECK`（`lightwarp status -q`），隧道出问题时 `docker ps` 会把容器显示为 unhealthy。

容器内的配置设置了 `allow_open_proxy: true`：在容器中，端口只在你发布（publish）的地方可访问，而示例都发布在 127.0.0.1 上。如果要发布到公网地址，请挂载一个设置了 `auth.username`/`auth.password` 和 `api.token` 的配置。`docker kill -s HUP lightwarp` 可以重载配置。如需满速，请在宿主机上提高 UDP 缓冲区上限（见 [UDP 缓冲区](#udp-缓冲区)）。

### 单个二进制 / Android Termux

从 [Releases](https://github.com/iprodev/LightWarp/releases) 下载二进制文件，然后：

```bash
chmod +x lightwarp-linux-amd64
./lightwarp-linux-amd64 run -n 4       # 数据保存在 ./data
```

在 Termux 中以同样方式运行 `lightwarp-android-arm64`，无需 root。

## 使用代理

```bash
curl --socks5-hostname 127.0.0.1:40001 https://www.cloudflare.com/cdn-cgi/trace   # 隧道 1
curl --socks5-hostname 127.0.0.1:40000 https://ifconfig.co                        # 轮换
curl -x http://127.0.0.1:41000 https://ifconfig.co                                # 轮换 HTTP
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

需要固定出口 IP（会话保持）时用各隧道自己的端口；需要分散负载时用轮换端口。

## 命令

```
lightwarp run [-c config.yaml] [-n N]    启动代理池
lightwarp status [-q] [--min-healthy N] 隧道状态、出口 IP、延迟、流量、内存
lightwarp test [-q] [--min-healthy N]   立即对所有隧道做健康检查
lightwarp export [list|json] [--host IP] 输出代理地址
lightwarp rotate N | replace N           为隧道 N 更换 endpoint / 账户
lightwarp register -n 5 [--license KEY]  注册账户
lightwarp import wgcf-profile.conf ...   导入账户
lightwarp accounts                       列出已保存的账户
lightwarp license 3 XXXX-XXXX-XXXX       为 3 号账户应用 WARP+ 许可证
lightwarp remove 3 [--delete]            删除账户
lightwarp scan [-n 300] [--top 10] [-o endpoints.txt] [--noise 5] [-6]
lightwarp reload                         应用修改后的配置文件（等同 SIGHUP）
lightwarp doctor [--json]                找出本机/本网络中阻碍 WARP 的原因
lightwarp config > config.yaml           输出带注释的默认配置
lightwarp config check [-c FILE]         检查配置文件
lightwarp config get KEY                 输出单个设置，例如 api.token
lightwarp config set KEY=VALUE ...       修改配置文件中的设置（保留注释）
lightwarp link [--host HOST]             输出把本服务器添加到应用的链接
lightwarp run --tun                      让本机所有流量经过代理池（需要 root/管理员）
lightwarp sysproxy on --http ADDR | off | status   桌面系统代理（供应用使用）
lightwarp manage OPERATION                         关闭时以 JSON 管理账户和设置（供应用使用）
```

## 配置

所有配置项都是可选的。`lightwarp config` 会打印全部配置项及其默认值和注释，另见 [`config.example.yaml`](config.example.yaml)。常改的配置项：

```yaml
count: 12
listen: 0.0.0.0              # 对外开放各隧道端口（务必设置认证！）
public_host: 203.0.113.10    # "lightwarp export" 显示的地址（默认自动）
auth: {username: me, password: secret, max_failures: 10, ban_time: 10m}
pool: {socks: 0.0.0.0:40000, http: 0.0.0.0:41000, strategy: least_conn}
tunnel:
  transport: masque          # 用 HTTP/3 代替 WireGuard
  endpoints: ["162.159.192.1:2408", "188.114.97.3:4500"]   # WireGuard 用
  ip_preference: ipv6        # 通过 WARP IPv6 出口
  noise: {count: 5}          # 受限网络
proxy: {idle_timeout: 10m, max_conns: 4096, max_conns_per_ip: 256}
unique_ip: {enabled: true}   # 每条隧道一个出口 IP（尽力而为）
memory_limit: 64MiB          # 小型 VPS/路由器的内存上限
```

## 无需重启的重载

修改配置文件后，运行以下任意一条：

```bash
sudo systemctl reload lightwarp      # systemd（发送 SIGHUP）
kill -HUP $(pidof lightwarp)         # 任何系统
lightwarp reload                     # 通过 API，Windows 上也可用
```

用户名和密码、各项限制、封禁、代理池策略、health、`unique_ip`、`warp` 和内存设置、`log_level` 以及 `api.token` 会立即对新连接生效。`tunnel` 设置（传输方式、MTU、DNS、endpoint 等）的变化会让隧道逐条重建，期间代理池继续提供服务。`data_dir`、`count`、监听地址和端口以及 `api.listen` 需要重启才能生效；重载时会提示，并保留它们当前的值。有错误的配置文件，或会导致代理在没有密码的情况下对外开放的配置，都会被拒绝，什么都不会改变。

## MASQUE（HTTP/3）

```yaml
tunnel:
  transport: masque
```

MASQUE 把隧道的 IP 数据包放在 HTTP/3 datagram（CONNECT-IP，RFC 9484）中经 QUIC 传输，官方 WARP 客户端除 WireGuard 外也支持这种协议。在网络上它与任何访问 UDP 443 的 HTTP/3 连接无异，在封锁或限速 WireGuard 的网络中很有帮助。

* 由 LightWarp 注册的账户（或连同 API 令牌一起导入的账户）会自动注册 MASQUE：生成新的 ECDSA 密钥发送给 WARP API，并保存在 `accounts.json` 中。Cloudflare 每台设备只保留一个密钥，所以切换回 `wireguard` 时会重新注册 WireGuard 密钥。来自 WireGuard `.conf` 文件的账户没有令牌，会继续使用 WireGuard。
* Endpoint：API 返回的地址（`162.159.198.1`，IPv6 为 `2606:4700:103::1`）上的 UDP 443，然后是 500、1701、4500、4443、8443 和 8095 端口。可以用 `tunnel.masque.endpoints` 覆盖。轮换和恢复与 WireGuard 相同；断开的 QUIC 连接会自动重连。
* 服务器的 TLS 证书会与 API 给出的密钥绑定（pin）。
* 扫描器和 `scan_on_start` 只适用于 WireGuard；`lightwarp doctor` 会显示你的网络能否通过 QUIC 到达 MASQUE 节点。
* 内存占用与 WireGuard 基本相同，但 MASQUE 每字节需要 1.5–1.9 倍的 CPU（见“速度与 CPU”一节）。由于 QUIC 库，二进制文件大约增大了 1.7 MB。

## 安全

* **不会意外成为开放代理。** 如果某个代理端口（`listen`、`pool.socks`、`pool.http`）在没有 `auth` 的情况下、或 API（`api.listen`）在没有 `api.token` 的情况下可被其他主机访问，LightWarp 会拒绝启动。请绑定到 127.0.0.1、设置凭据，或者仅对有防火墙保护的端口设置 `allow_open_proxy: true`。`lightwarp config check` 会在重启前告诉你结果。
* **单客户端限制。** 一个公网地址（IPv6 客户端按 /64 计）最多持有 `proxy.max_conns_per_ip` 个连接，无法用半开的握手耗尽 `proxy.max_conns`。
* **登录封禁。** 连续输错 `auth.max_failures`（10）次密码后，该地址会在 `auth.ban_time`（10 分钟）内被拒绝；错误的 API 令牌同样适用。不带凭据的请求（通常的第一个 HTTP 请求）不计入。
* 回环、私有（RFC 1918/ULA）、链路本地和 CGNAT/Tailscale 地址不受单地址限制和封禁的约束：在 Docker 端口发布或 NAT 之后，所有本地客户端共用同一个地址。
* HTTP 请求头最大 64 KiB（超过返回 431），在校验密码之前检查；上游响应头最大 256 KiB。
* 处理某个客户端或后台任务时发生的 panic 会被记录，只会结束该客户端或任务。
* `accounts.json` 中损坏的条目（例如 `null` 或缺少密钥）会被跳过并给出警告，而不会让服务停止。

## 受限网络

1. 运行 `lightwarp doctor`。它会显示错误的系统时钟、被劫持的 DNS 应答（`10.10.34.x`）、WireGuard 握手和 QUIC 能否通过，以及 WARP API 是否可达。
2. 运行 `lightwarp scan --top 10 -o endpoints.txt`。如果没有任何响应，加上 `--noise 5` 和/或 `-6`。
3. 把结果写到 `tunnel.endpoints`，或者设置 `tunnel.scan_on_start: true`。
4. 尝试把 `tunnel.noise.count` 设为 5–10。
5. 如果 WireGuard 仍被封锁但 QUIC 可用，设置 `tunnel.transport: masque`。
6. 如果注册 API 被屏蔽，用 `lightwarp import` 导入在别处创建的账户。只要有一条隧道能用，之后的注册和 MASQUE 密钥注册会自动经由这条隧道完成。

## API

`api.listen` 默认为 `127.0.0.1:9090`，可选 Bearer 令牌 `api.token`：

| 方法 | 路径 | 说明 |
|---|---|---|
| GET  | `/api/status` | 完整状态 JSON |
| GET  | `/api/export?format=list\|json&healthy=1&type=socks\|http` | 代理地址 |
| POST | `/api/check` | 立即检查所有隧道 |
| POST | `/api/slots/{n}/check` · `/rotate` · `/replace` | 单条隧道操作 |
| POST | `/api/reload` | 重新读取配置文件（等同 SIGHUP） |
| GET  | `/api/info` | 版本、系统、配置路径、能否重启 |
| GET · POST | `/api/accounts` | 列出 · 注册（`{"count": 2, "license": "…"}`） |
| POST | `/api/accounts/import` | 导入账户文件（请求体即文件内容） |
| POST | `/api/accounts/{n}/license` | 应用 WARP+ 密钥（`{"key": "…"}`） |
| DELETE | `/api/accounts/{n}?unregister=1` | 删除账户 |
| GET · PUT · PATCH | `/api/config` | 读取 · 替换整个文件 · 修改个别键（`{"pool.strategy": "sticky"}`），然后重载 |
| GET  | `/api/doctor` | 网络检查 |
| GET  | `/api/logs?after=N` | 最近的日志 |
| POST | `/api/restart` | 原地重启（Windows 不支持） |
| POST | `/api/shutdown` | 停止 LightWarp |
| GET  | `/metrics` | Prometheus 指标 |
| GET  | `/healthz` | 至少一条隧道健康时返回 200 |

设置 `api.tls: true` 后，API 通过 HTTPS 提供服务，使用自签名证书（数据目录中的 `api-cert.pem`）；`lightwarp link` 会输出证书指纹。CLI 的 `status`、`test`、`export` 也以同样方式信任它。

## 工作原理

```
client ──SOCKS5/HTTP──► LightWarp (one process)
                         ├─ slot 1: gVisor TCP/IP ─► wireguard-go ─► batch-1 UDP ─► WARP edge ─► Internet
                         ├─ slot 2: gVisor TCP/IP ─► CONNECT-IP over HTTP/3 (QUIC, UDP 443) ─► WARP MASQUE edge
                         ├─ slot 3: …
                         └─ rotating port → picks a healthy slot per connection
```

每个槽位拥有一个账户、一个用户态 WireGuard 设备或 MASQUE 连接，以及一个 gVisor 网络栈。代理前端直接在该网络栈内建立连接，数据包从不经过主机的路由表。

## 健康检查与退出码

所有隧道都健康时，`lightwarp status` 和 `lightwarp test` 以 **0** 退出；只要有一条不健康（或无法连接 API）就以 **1** 退出。`test` 会先检查所有隧道；`status` 使用最近一次的结果，开销很小，可以每隔几秒运行一次。

```bash
lightwarp status -q                  # 只在不健康时输出：适用于 Docker、cron、监控
lightwarp status -q --min-healthy 8  # 只要有 8 条隧道可用就算健康
```

Docker 把退出码 1 视为 unhealthy（2 为保留值），这些命令返回的正是 1。通过 HTTP，`GET /healthz?min=all`（或 `?min=8`）同样返回 200 或 503。

## 发布与版本管理

应用有独立的发布（标签 `app-vX.Y.Z`，通过 *Actions → App release* 发布），每次都与其内置的引擎由同一提交构建。本节其余内容针对引擎。

版本遵循[语义化版本](https://semver.org)，以 git 标签表示（`v1.2.3`）。每次发布都包含全部二进制文件、`sha256sums.txt` 和 Docker 镜像。镜像同时以 git 标签名和去掉 `v` 的形式发布：`ghcr.io/iprodev/lightwarp:v1.2.3` 和 `:1.2.3`，另有 `:1.2` 和 `:latest`。（v0.1.1 只发布了 `:v0.1.1`、`:0.1` 和 `:latest`。）版本号会编译进二进制文件（`lightwarp version`）。

* **在浏览器或手机上：** 打开 *Actions → Release → Run workflow*，选择 `patch`（v0.1.0 → v0.1.1）、`minor`（→ v0.2.0）或 `major`（→ v1.0.0），或者直接填写精确版本，例如 `v1.0.0-beta.1`。工作流会自动创建标签、编译并发布。
* **使用 git：** `git tag v0.2.0 && git push origin v0.2.0`

带后缀的版本（如 `-beta.1`）会作为预发布版本发布，不会更新 Docker 的 `latest` 标签。安装脚本可以用 `--version vX.Y.Z` 安装指定版本。首次发布 Docker 镜像后，如果希望别人无需登录即可拉取，请在 *Packages* 中把 `lightwarp` 包设为公开。

## 开发

```bash
make test                                   # 单元测试 + 端到端测试（无需 Cloudflare）
go run ./tools/fakewarp -n 12 -dir /tmp/b   # 本地模拟 WARP 节点及配置（-masque：MASQUE 节点）
go run ./cmd/lightwarp run -c /tmp/b/config.yaml
go build -o /tmp/lightwarp ./cmd/lightwarp
go run ./tools/bench -bin /tmp/lightwarp    # 速度、CPU 与内存基准测试：WireGuard 对比 MASQUE
scripts/build-release.sh v0.1.0             # 把全部发布二进制输出到 ./dist
```

## 许可与致谢

MIT © 2026 Hemin Chawroka Yekshava

本项目内置了 [wireguard-go](https://git.zx2c4.com/wireguard-go)（MIT，使用低内存常量），并使用了 [gVisor](https://gvisor.dev) 的 netstack（Apache-2.0）和 [uTLS](https://github.com/refraction-networking/utls)（BSD-3-Clause）。MASQUE 使用 [quic-go](https://github.com/quic-go/quic-go) 和 [qpack](https://github.com/quic-go/qpack)（MIT）。WARP API 客户端参考了 [wgcf](https://github.com/ViRb3/wgcf)（MIT）的实现；Cloudflare MASQUE 协议的细节由 [usque](https://github.com/Diniboy1123/usque)（MIT）整理记录。

LightWarp 与 Cloudflare 无任何关联。WARP 是 Cloudflare 的服务，请遵守其服务条款。
