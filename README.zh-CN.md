# LightWarp

[![CI](https://github.com/iprodev/LightWarp/actions/workflows/ci.yml/badge.svg)](https://github.com/iprodev/LightWarp/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/iprodev/LightWarp?sort=semver)](https://github.com/iprodev/LightWarp/releases/latest) [![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

[English](README.md) · [فارسی](README.fa.md) · [کوردی](README.ckb.md) · **中文**

**基于用户态 WireGuard 的超轻量 Cloudflare WARP SOCKS5/HTTP 多代理池。**

LightWarp 把 N 个免费（或 WARP+）Cloudflare WARP 账户变成 N 个 SOCKS5/HTTP 代理，每个代理都从自己的 WARP 隧道出口。另有一个轮换端口，会把连接分配到所有健康的隧道上。所有隧道都运行在**一个小巧的静态 Go 二进制文件**里：不需要 root、`/dev/net/tun`、内核 WireGuard、网络命名空间，也不需要 Docker。

每个 WARP 账户都有自己的端口，默认只监听 127.0.0.1，一行命令即可安装为 systemd 服务，并提供 `status`/`test`/`export` 命令。所有隧道共享同一个为低内存优化的进程，而不是每个代理一个进程。

## 内存占用

以下数据用真实二进制文件对接本机的模拟 WARP 节点（`tools/fakewarp`）测得，平台为 Linux amd64。“负载”指每条隧道同时进行 4 个 2 MiB 下载。

| 隧道数 | 空闲 RSS | 负载下峰值 RSS | 空闲时匿名内存 |
|------:|------:|------:|------:|
| 1  | 15 MB | 18 MB | 2.8 MB |
| 12 | 19 MB | 32 MB | 6.3 MB |
| 50 | 28 MB | 68 MB | 15 MB  |

其中约 12 MB 是二进制文件自身的代码页。这部分由文件映射、可共享，而且只计算一次，因此每多一条空闲隧道只增加约 **0.3 MB**。流量突发结束后，内存大约在一分钟内回落到空闲水平。以上数据来自一台 2 vCPU 的虚拟机；`tunnel.workers`（默认 2）限制了每条隧道的加密 goroutine 数量，因此在多核服务器上每条隧道的开销保持不变。

为什么这么轻：

* **单进程。** 无论有多少条隧道，都只有一个 Go 运行时、一份二进制映射和一个 API。
* **批量为 1 的 UDP bind。** wireguard-go 默认的 bind 会为每个套接字预分配 128 × 64 KiB 的接收缓冲区，LightWarp 自己的 bind 只保留一个。
* **低内存版 wireguard-go 常量**，思路与 WireGuard 的 iOS 版本相同：数据包缓冲区为 2 KiB 而不是 64 KiB，每条隧道最多 1024 个。详见 [`third_party/wireguard-go/LIGHTWARP.md`](third_party/wireguard-go/LIGHTWARP.md)。
* **调优过的 gVisor 协议栈。** TCP 缓冲区从 128 KiB 起步，自动增长到可配置的上限（`tcp_buffer_max`）；16 KiB 的转发缓冲区通过池复用。
* **GC 调优加内存清理器**，在流量突发后把释放的内存归还给操作系统（`gc_percent`、`memory_trim`、`memory_limit`）。

## 功能

* N 条 WARP 隧道对应 N 个 SOCKS5 端口（`40001…`），每条隧道可另开 HTTP 端口，并提供**轮换 SOCKS5 端口（`40000`）和 HTTP 端口（`41000`）**。分配策略：`round_robin`、`random`、`least_conn` 和 `sticky`（同一客户端 IP 始终走同一条隧道）。
* SOCKS5 支持 `CONNECT` 和 **`UDP ASSOCIATE`**；HTTP 支持 `CONNECT` 和普通请求（含 keep-alive）；可选用户名/密码认证。远程 DNS 在隧道内解析（`socks5h`）。
* **自动注册账户**，使用安卓客户端的 TLS 指纹。遵守 Cloudflare 每批约 6 个的注册限制（收到 HTTP 429 后自动退避），可以经由已连通的隧道注册，也能应用 WARP+ 许可证。
* **导入** WireGuard `.conf`（wgcf、warp-plus、Hiddify 导出的文件，包括 `Reserved =` 行）、`wgcf-account.toml` 或其他 LightWarp 的 `accounts.json`。
* **健康检查**通过 `/cdn-cgi/trace` 记录出口 IP、机房、国家和延迟。出问题的隧道会先退出轮换，然后原地切换 endpoint，最后替换其免费账户。导入的账户和 WARP+ 账户永远不会被自动丢弃。
* **轮换端口故障转移**：如果选中的隧道已失效，连接会改用另一条隧道重试；连续失败会立即触发健康检查，而不是等到下一轮。
* **限制**：空闲连接（包括半关闭的连接）在 `proxy.idle_timeout`（10 分钟）后关闭，`proxy.max_conns`（4096）限制并发客户端数量。
* **唯一出口 IP**（`unique_ip.enabled`，默认关闭）：当两条健康的隧道报告相同的出口 IP 时，先拿到该 IP 的隧道保留它，另一条会被更换：先换 endpoint，对免费账户再换成备用或新注册的账户。尝试 `unique_ip.attempts`（4）次后会暂时保留重复的 IP，30 分钟后再试。WARP 经常让多个账户共用出口 IPv4，所以这只是尽力而为。比较使用的是健康检查所用的地址族（IPv4；设置 `ip_preference: ipv6` 时为 IPv6）。`lightwarp status` 会用 `(dup)` 标出重复项。
* **Endpoint 扫描器**：向 WARP 地址段内随机的 IP 和端口发送真实的 WireGuard 握手，并按握手 RTT 排序。也可以在启动时自动运行（`scan_on_start`）。
* **抗 DPI 选项**：Cloudflare 的 `reserved` 字节、每次握手前可选的“噪声”垃圾包、自定义 endpoint 和端口。
* 隧道内的 IPv4/IPv6 优先级（设置 `ip_preference: ipv6` 即可通过 WARP IPv6 出口）。在仅有 IPv6 的服务器上会自动使用 WARP 的 IPv6 endpoint。
* REST API、Prometheus `/metrics`，以及 `status`/`test`/`export`/`rotate`/`replace` 命令。
* 静态二进制文件覆盖 Linux（amd64、arm64、armv6/7、386、OpenWrt 用的 mips/mipsle softfloat、mips64、riscv64、loong64）、Android/Termux、macOS、Windows 和 FreeBSD，另有多架构 Docker 镜像。

## 安装

### Linux 服务器（systemd）

```bash
curl -fsSL https://raw.githubusercontent.com/iprodev/LightWarp/main/install.sh | sudo bash
```

可用选项：`--count 12`、`--listen 0.0.0.0`、`--user U --pass P`、`--port 40001`、`--version v0.1.0`、`--uninstall [--purge]`。服务以无特权用户 `lightwarp` 运行，并启用了 systemd 沙箱。配置文件在 `/etc/lightwarp/config.yaml`，账户数据在 `/var/lib/lightwarp`。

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
lightwarp config > config.yaml           输出带注释的默认配置
```

## 配置

所有配置项都是可选的。`lightwarp config` 会打印全部配置项及其默认值和注释，另见 [`config.example.yaml`](config.example.yaml)。常改的配置项：

```yaml
count: 12
listen: 0.0.0.0              # 对外开放各隧道端口（务必设置认证！）
public_host: 203.0.113.10    # "lightwarp export" 显示的地址（默认自动）
auth: {username: me, password: secret}
pool: {socks: 0.0.0.0:40000, http: 0.0.0.0:41000, strategy: least_conn}
tunnel:
  endpoints: ["162.159.192.1:2408", "188.114.97.3:4500"]
  ip_preference: ipv6        # 通过 WARP IPv6 出口
  noise: {count: 5}          # 受限网络
proxy: {idle_timeout: 10m, max_conns: 4096}
unique_ip: {enabled: true}   # 每条隧道一个出口 IP（尽力而为）
memory_limit: 64MiB          # 小型 VPS/路由器的内存上限
```

## 受限网络

1. 运行 `lightwarp scan --top 10 -o endpoints.txt`。如果没有任何响应，加上 `--noise 5` 和/或 `-6`。
2. 把结果写到 `tunnel.endpoints`，或者设置 `tunnel.scan_on_start: true`。
3. 尝试把 `tunnel.noise.count` 设为 5–10。
4. 如果注册 API 被屏蔽，用 `lightwarp import` 导入在别处创建的账户。只要有一条隧道能用，之后的注册会自动经由这条隧道完成。

## API

`api.listen` 默认为 `127.0.0.1:9090`，可选 Bearer 令牌 `api.token`：

| 方法 | 路径 | 说明 |
|---|---|---|
| GET  | `/api/status` | 完整状态 JSON |
| GET  | `/api/export?format=list\|json&healthy=1&type=socks\|http` | 代理地址 |
| POST | `/api/check` | 立即检查所有隧道 |
| POST | `/api/slots/{n}/check` · `/rotate` · `/replace` | 单条隧道操作 |
| GET  | `/metrics` | Prometheus 指标 |
| GET  | `/healthz` | 至少一条隧道健康时返回 200 |

## 工作原理

```
client ──SOCKS5/HTTP──► LightWarp (one process)
                         ├─ slot 1: gVisor TCP/IP ─► wireguard-go ─► batch-1 UDP ─► WARP edge ─► Internet
                         ├─ slot 2: …
                         └─ rotating port → picks a healthy slot per connection
```

每个槽位拥有一个账户、一个用户态 WireGuard 设备和一个 gVisor 网络栈。代理前端直接在该网络栈内建立连接，数据包从不经过主机的路由表。

## 健康检查与退出码

所有隧道都健康时，`lightwarp status` 和 `lightwarp test` 以 **0** 退出；只要有一条不健康（或无法连接 API）就以 **1** 退出。`test` 会先检查所有隧道；`status` 使用最近一次的结果，开销很小，可以每隔几秒运行一次。

```bash
lightwarp status -q                  # 只在不健康时输出：适用于 Docker、cron、监控
lightwarp status -q --min-healthy 8  # 只要有 8 条隧道可用就算健康
```

Docker 把退出码 1 视为 unhealthy（2 为保留值），这些命令返回的正是 1。通过 HTTP，`GET /healthz?min=all`（或 `?min=8`）同样返回 200 或 503。

## 发布与版本管理

版本遵循[语义化版本](https://semver.org)，以 git 标签表示（`v1.2.3`）。每次发布都包含全部二进制文件、`sha256sums.txt` 和 Docker 镜像。镜像同时以 git 标签名和去掉 `v` 的形式发布：`ghcr.io/iprodev/lightwarp:v1.2.3` 和 `:1.2.3`，另有 `:1.2` 和 `:latest`。（v0.1.1 只发布了 `:v0.1.1`、`:0.1` 和 `:latest`。）版本号会编译进二进制文件（`lightwarp version`）。

* **在浏览器或手机上：** 打开 *Actions → Release → Run workflow*，选择 `patch`（v0.1.0 → v0.1.1）、`minor`（→ v0.2.0）或 `major`（→ v1.0.0），或者直接填写精确版本，例如 `v1.0.0-beta.1`。工作流会自动创建标签、编译并发布。
* **使用 git：** `git tag v0.2.0 && git push origin v0.2.0`

带后缀的版本（如 `-beta.1`）会作为预发布版本发布，不会更新 Docker 的 `latest` 标签。安装脚本可以用 `--version vX.Y.Z` 安装指定版本。首次发布 Docker 镜像后，如果希望别人无需登录即可拉取，请在 *Packages* 中把 `lightwarp` 包设为公开。

## 开发

```bash
make test                                   # 单元测试 + 端到端测试（无需 Cloudflare）
go run ./tools/fakewarp -n 12 -dir /tmp/b   # 本地模拟 WARP 节点及配置
go run ./cmd/lightwarp run -c /tmp/b/config.yaml
scripts/build-release.sh v0.1.0             # 把全部发布二进制输出到 ./dist
```

## 许可与致谢

MIT © 2026 Hemin Chawroka Yekshava

本项目内置了 [wireguard-go](https://git.zx2c4.com/wireguard-go)（MIT，使用低内存常量），并使用了 [gVisor](https://gvisor.dev) 的 netstack（Apache-2.0）和 [uTLS](https://github.com/refraction-networking/utls)（BSD-3-Clause）。WARP API 客户端参考了 [wgcf](https://github.com/ViRb3/wgcf)（MIT）的实现。

LightWarp 与 Cloudflare 无任何关联。WARP 是 Cloudflare 的服务，请遵守其服务条款。
