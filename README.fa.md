<div dir="rtl">

# LightWarp

**استخر پروکسی SOCKS5/HTTP بسیار سبک روی Cloudflare WARP، با WireGuard در فضای کاربر.**

[![CI](https://github.com/iprodev/LightWarp/actions/workflows/ci.yml/badge.svg)](https://github.com/iprodev/LightWarp/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/iprodev/LightWarp?sort=semver)](https://github.com/iprodev/LightWarp/releases/latest) [![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

[English](README.md) · **فارسی** · [کوردی](README.ckb.md) · [中文](README.zh-CN.md)

LightWarp تعداد N اکانت رایگان (یا WARP+) کلادفلر را به N پروکسی SOCKS5/HTTP تبدیل می‌کند. هر پروکسی از تونل WARP خودش خارج می‌شود. یک پورت چرخشی هم هست که اتصال‌ها را بین همه‌ی تونل‌های سالم پخش می‌کند. همه‌ی تونل‌ها داخل **یک باینری کوچک و استاتیک Go** اجرا می‌شوند. به root، `/dev/net/tun`، WireGuard کرنل، network namespace و Docker نیازی نیست.

هر اکانت WARP پورت مخصوص خودش را دارد، همه‌چیز به‌طور پیش‌فرض فقط روی 127.0.0.1 گوش می‌دهد، و نصب‌کننده‌ی یک‌خطی آن را به‌صورت سرویس systemd با دستورهای `status`، `test` و `export` راه می‌اندازد. به‌جای یک پروسه برای هر پروکسی، همه‌ی تونل‌ها در یک پروسه اجرا می‌شوند که برای مصرف کم رم بهینه شده است.

## مصرف رم

این اعداد با خود باینری و در برابر یک سرور جعلی WARP روی همان سیستم (`tools/fakewarp`) روی Linux amd64 اندازه‌گیری شده‌اند. منظور از «زیر بار»، چهار دانلود همزمان ۲ مگابایتی برای هر تونل است.

<div dir="ltr">

| تونل‌ها | RSS در حالت بیکار | بیشینه‌ی RSS زیر بار | حافظه‌ی ناشناس (anon) در حالت بیکار |
|------:|------:|------:|------:|
| 1  | 15 MB | 18 MB | 2.8 MB |
| 12 | 19 MB | 32 MB | 6.3 MB |
| 50 | 28 MB | 68 MB | 15 MB  |

</div>

حدود ۱۲ مگابایت از این RSS صفحه‌های کد خود باینری است. این صفحه‌ها file-backed و اشتراکی‌اند و فقط یک بار حساب می‌شوند، پس هر تونل بیکار اضافه فقط حدود **۰٫۳ مگابایت** خرج دارد. بعد از یک انفجار ترافیک، رم در حدود یک دقیقه به سطح حالت بیکار برمی‌گردد. این اعداد روی یک ماشین مجازی ۲ هسته‌ای گرفته شده‌اند. `tunnel.workers` (پیش‌فرض ۲) تعداد goroutineهای رمزنگاری هر تونل را محدود می‌کند، پس روی سرورهای پرهسته هم هزینه‌ی هر تونل همین‌قدر می‌ماند.

چرا این‌قدر سبک است:

* **یک پروسه.** یک runtime، یک نگاشت باینری و یک API، هر تعداد تونل که باشد.
* **bind یوزرلند با batch یک.** bind پیش‌فرض wireguard-go برای هر سوکت ۱۲۸ بافر ۶۴ کیلوبایتی از قبل رزرو می‌کند. bind خود LightWarp فقط یکی نگه می‌دارد.
* **ثابت‌های کم‌حافظه برای wireguard-go**، به همان ایده‌ی نسخه‌ی iOS خود WireGuard: بافر ۲ کیلوبایتی به‌جای ۶۴ کیلوبایتی، و حداکثر ۱۰۲۴ بافر برای هر تونل. توضیح کامل در [`third_party/wireguard-go/LIGHTWARP.md`](third_party/wireguard-go/LIGHTWARP.md) است.
* **پشته‌ی gVisor تنظیم‌شده.** بافرهای TCP از ۱۲۸ کیلوبایت شروع می‌شوند و تا سقف قابل تنظیم `tcp_buffer_max` خودکار بزرگ می‌شوند. بافرهای ۱۶ کیلوبایتی relay هم از یک pool بازاستفاده می‌شوند.
* **تنظیم GC و یک جمع‌کننده‌ی حافظه** که بعد از انفجار ترافیک، رم آزادشده را به سیستم‌عامل پس می‌دهد (`gc_percent`، `memory_trim` و `memory_limit`).

## امکانات

* N تونل WARP به N پورت SOCKS5 (`40001…`)، پورت HTTP اختیاری برای هر تونل، و **پورت چرخشی SOCKS5 (`40000`) و HTTP (`41000`)**. استراتژی‌ها: `round_robin`، `random`، `least_conn` و `sticky` (هر IP کلاینت همیشه به یک تونل می‌رود).
* SOCKS5 با `CONNECT` و **`UDP ASSOCIATE`**، و HTTP با `CONNECT` و درخواست ساده و keep-alive. احراز هویت با نام کاربری و رمز اختیاری است. DNS از داخل تونل حل می‌شود (`socks5h`).
* **ثبت خودکار اکانت** با اثر انگشت TLS اپ اندروید. محدودیت حدود ۶ ثبت‌نام پشت‌سرهم کلادفلر رعایت می‌شود (منتظر ماندن بعد از HTTP 429). می‌تواند از داخل یک تونل سالم ثبت‌نام کند و کلید WARP+ را هم اعمال می‌کند.
* **ایمپورت** فایل `.conf` وایرگارد (خروجی wgcf، warp-plus و Hiddify، همراه خط `Reserved =`)، فایل `wgcf-account.toml` یا `accounts.json` یک LightWarp دیگر.
* **Health check** با `/cdn-cgi/trace` که IP خروجی، دیتاسنتر، کشور و تأخیر را ثبت می‌کند. تونل خراب اول از چرخش بیرون می‌رود، بعد endpointش درجا عوض می‌شود، و در آخر اکانت رایگانش جایگزین می‌شود. اکانت‌های ایمپورتی و WARP+ هیچ‌وقت خودکار دور ریخته نمی‌شوند.
* **Failover روی پورت‌های چرخشی**: اگر تونلِ انتخاب‌شده مرده باشد، اتصال روی تونل دیگری دوباره امتحان می‌شود، و خطاهای پشت‌سرهم به‌جای صبر تا دور بعد، فوراً یک health check راه می‌اندازند.
* **محدودیت‌ها**: اتصال‌های بیکار، از جمله نیمه‌بسته‌ها، بعد از `proxy.idle_timeout` (۱۰ دقیقه) بسته می‌شوند، و `proxy.max_conns` (۴۰۹۶) سقف تعداد کلاینت‌های هم‌زمان است.
* **IP خروجی یکتا** (`unique_ip.enabled`، به‌طور پیش‌فرض خاموش): اگر دو تونل سالم یک IP خروجی داشته باشند، تونلی که زودتر آن IP را گرفته نگهش می‌دارد و دیگری عوض می‌شود: اول با endpoint جدید، و برای اکانت‌های رایگان بعد با یک اکانت یدکی یا تازه‌ثبت‌شده. بعد از `unique_ip.attempts` (۴) بار تغییر، IP تکراری را نگه می‌دارد و ۳۰ دقیقه بعد دوباره امتحان می‌کند. WARP اغلب IPv4 خروجی را بین اکانت‌ها مشترک می‌کند، پس این کار تضمینی نیست. مقایسه روی همان نوع آدرسی انجام می‌شود که health check استفاده می‌کند (IPv4، یا IPv6 با `ip_preference: ipv6`). `lightwarp status` موارد تکراری را با `(dup)` نشان می‌دهد.
* **اسکنر endpoint** که به IP و پورت‌های تصادفی در رنج‌های WARP یک handshake واقعی WireGuard می‌فرستد و نتیجه‌ها را بر اساس RTT مرتب می‌کند. می‌تواند هنگام شروع هم خودکار اجرا شود (`scan_on_start`).
* **گزینه‌های ضد DPI**: بایت‌های `reserved` کلادفلر، بسته‌های «نویز» اختیاری قبل از هر handshake، و endpoint و پورت دلخواه.
* انتخاب IPv4 یا IPv6 داخل تونل (`ip_preference: ipv6` برای خروج با IPv6 وارپ). روی سرورهای فقط-IPv6، endpointهای IPv6 وارپ خودکار استفاده می‌شوند.
* REST API، متریک Prometheus روی `/metrics` و دستورهای `status`، `test`، `export`، `rotate` و `replace`.
* باینری استاتیک برای لینوکس (amd64، arm64، armv6/7، 386، mips/mipsle softfloat برای OpenWrt، mips64، riscv64 و loong64)، اندروید/Termux، مک، ویندوز و FreeBSD، به‌همراه ایمیج Docker چندمعماری.

## نصب

### سرور لینوکس (systemd)

<div dir="ltr">

```bash
curl -fsSL https://raw.githubusercontent.com/iprodev/LightWarp/main/install.sh | sudo bash
```

</div>

گزینه‌ها: `--count 12`، `--listen 0.0.0.0`، `--user U --pass P`، `--port 40001`، `--version v0.1.0` و `--uninstall [--purge]`. سرویس با کاربر بدون دسترسی `lightwarp` و با محدودیت‌های امنیتی systemd اجرا می‌شود. کانفیگ در `/etc/lightwarp/config.yaml` و اکانت‌ها در `/var/lib/lightwarp` ذخیره می‌شوند.

دستورهای اکانت (`sudo lightwarp register`، `import`، `license` و `remove`) وقتی سرویس روشن است هم امن‌اند: فایل اکانت‌ها هنگام تغییر قفل می‌شود و مالکش حفظ می‌شود، و سرویس اکانت‌های جدید را به‌عنوان یدکی برمی‌دارد.

### Docker

<div dir="ltr">

```bash
docker run -d --name lightwarp --restart unless-stopped \
  -v lightwarp-data:/data \
  -p 127.0.0.1:40000-40004:40000-40004 -p 127.0.0.1:41000:41000 -p 127.0.0.1:9090:9090 \
  ghcr.io/iprodev/lightwarp:latest
```

</div>

یا از [`docker-compose.yml`](docker-compose.yml) استفاده کنید.

ایمیج یک `HEALTHCHECK` داخلی دارد (`lightwarp status -q`)، پس وقتی یک تونل از کار بیفتد، `docker ps` کانتینر را unhealthy نشان می‌دهد.

### باینری تکی و اندروید/Termux

باینری را از [Releases](https://github.com/iprodev/LightWarp/releases) دانلود کنید و بعد:

<div dir="ltr">

```bash
chmod +x lightwarp-linux-amd64
./lightwarp-linux-amd64 run -n 4       # اطلاعات در ./data ذخیره می‌شود
```

</div>

در Termux فایل `lightwarp-android-arm64` را به همین شکل اجرا کنید. root لازم نیست.

## استفاده از پروکسی‌ها

<div dir="ltr">

```bash
curl --socks5-hostname 127.0.0.1:40001 https://www.cloudflare.com/cdn-cgi/trace   # تونل ۱
curl --socks5-hostname 127.0.0.1:40000 https://ifconfig.co                        # چرخشی
curl -x http://127.0.0.1:41000 https://ifconfig.co                                # HTTP چرخشی
```

```python
import random, requests
proxies = [f"socks5h://127.0.0.1:{p}" for p in range(40001, 40013)]
p = random.choice(proxies)
requests.get("https://api.example.com", proxies={"http": p, "https": p})
```

</div>

اگر IP خروجی ثابت می‌خواهید (session affinity)، از پورت مخصوص هر تونل استفاده کنید. برای پخش بار، پورت چرخشی مناسب است.

## دستورها

<div dir="ltr">

```
lightwarp run [-c config.yaml] [-n N]    اجرای استخر
lightwarp status [-q] [--min-healthy N] وضعیت تونل‌ها، IP خروجی، تأخیر، ترافیک، رم
lightwarp test [-q] [--min-healthy N]   health check همه‌ی تونل‌ها همین حالا
lightwarp export [list|json] [--host IP] لیست آدرس پروکسی‌ها
lightwarp rotate N | replace N           endpoint یا اکانت جدید برای تونل N
lightwarp register -n 5 [--license KEY]  ثبت اکانت
lightwarp import wgcf-profile.conf ...   ایمپورت اکانت
lightwarp accounts                       لیست اکانت‌ها
lightwarp license 3 XXXX-XXXX-XXXX       اعمال کلید WARP+ روی اکانت ۳
lightwarp remove 3 [--delete]            حذف اکانت
lightwarp scan [-n 300] [--top 10] [-o endpoints.txt] [--noise 5] [-6]
lightwarp config > config.yaml           کانفیگ پیش‌فرض با توضیحات
```

</div>

## پیکربندی

همه‌ی کلیدها اختیاری‌اند. `lightwarp config` همه را با مقدار پیش‌فرض و توضیح چاپ می‌کند؛ فایل [`config.example.yaml`](config.example.yaml) را هم ببینید. کلیدهایی که بیشتر تغییر می‌کنند:

<div dir="ltr">

```yaml
count: 12
listen: 0.0.0.0              # باز کردن پورت‌ها برای بیرون (حتماً auth بگذارید!)
public_host: 203.0.113.10    # آدرسی که "lightwarp export" نشان می‌دهد (پیش‌فرض: خودکار)
auth: {username: me, password: secret}
pool: {socks: 0.0.0.0:40000, http: 0.0.0.0:41000, strategy: least_conn}
tunnel:
  endpoints: ["162.159.192.1:2408", "188.114.97.3:4500"]
  ip_preference: ipv6        # خروج با IPv6 وارپ
  noise: {count: 5}          # برای شبکه‌های فیلترشده
proxy: {idle_timeout: 10m, max_conns: 4096}
unique_ip: {enabled: true}   # یک IP خروجی برای هر تونل (بدون تضمین)
memory_limit: 64MiB          # سقف رم برای VPS یا روتر کوچک
```

</div>

## شبکه‌های فیلترشده (مثلاً ایران)

1. دستور `lightwarp scan --top 10 -o endpoints.txt` را اجرا کنید. اگر هیچ endpointی جواب نداد، `--noise 5` و/یا `-6` را اضافه کنید.
2. نتیجه را زیر `tunnel.endpoints` بگذارید، یا `tunnel.scan_on_start: true` را فعال کنید.
3. مقدار `tunnel.noise.count` را بین ۵ تا ۱۰ امتحان کنید.
4. اگر API ثبت‌نام مسدود است، اکانت‌هایی را که جای دیگری ساخته‌اید با `lightwarp import` وارد کنید. همین که یک تونل کار کند، ثبت‌نام‌های بعدی خودکار از داخل همان تونل انجام می‌شوند.

## API

آدرس `api.listen` به‌طور پیش‌فرض `127.0.0.1:9090` است و توکن `api.token` اختیاری است.

<div dir="ltr">

| Method | Path | |
|---|---|---|
| GET  | `/api/status` | full status JSON |
| GET  | `/api/export?format=list\|json&healthy=1&type=socks\|http` | proxy URLs |
| POST | `/api/check` | health-check all tunnels now |
| POST | `/api/slots/{n}/check` · `/rotate` · `/replace` | per-tunnel actions |
| GET  | `/metrics` | Prometheus |
| GET  | `/healthz` | 200 when at least one tunnel is healthy |

</div>

## نحوه‌ی کار

<div dir="ltr">

```
client ──SOCKS5/HTTP──► LightWarp (one process)
                         ├─ slot 1: gVisor TCP/IP ─► wireguard-go ─► batch-1 UDP ─► WARP edge ─► Internet
                         ├─ slot 2: …
                         └─ rotating port → picks a healthy slot per connection
```

</div>

هر اسلات یک اکانت، یک دیوایس WireGuard در فضای کاربر و یک پشته‌ی شبکه‌ی gVisor دارد. پروکسی‌ها مستقیم داخل همین پشته dial می‌کنند، پس بسته‌ها هیچ‌وقت به جدول routing سیستم نمی‌رسند.

## توسعه

<div dir="ltr">

```bash
make test                                   # تست‌های واحد و end-to-end (بدون نیاز به کلادفلر)
go run ./tools/fakewarp -n 12 -dir /tmp/b   # سرور جعلی WARP و کانفیگ
go run ./cmd/lightwarp run -c /tmp/b/config.yaml
scripts/build-release.sh v0.1.0             # ساخت همه‌ی باینری‌ها در ./dist
```

</div>

## Health check و کد خروج

`lightwarp status` و `lightwarp test` وقتی همه‌ی تونل‌ها سالم باشند با کد **۰** خارج می‌شوند، و اگر حتی یکی سالم نباشد (یا API در دسترس نباشد) با کد **۱**. دستور `test` اول همه‌ی تونل‌ها را چک می‌کند؛ `status` از آخرین نتیجه‌ها استفاده می‌کند، پس آن‌قدر سبک است که بشود هر چند ثانیه اجرایش کرد.

<div dir="ltr">

```bash
lightwarp status -q                  # فقط وقتی مشکل هست چیزی چاپ می‌کند: Docker، cron، مانیتورینگ
lightwarp status -q --min-healthy 8  # تا وقتی ۸ تونل سالم باشند، سالم حساب می‌شود
```

</div>

Docker کد خروج ۱ را «unhealthy» حساب می‌کند (کد ۲ رزرو است)، و این دستورها دقیقاً همین را برمی‌گردانند. از طریق HTTP هم `GET /healthz?min=all` (یا `?min=8`) به همین شکل ۲۰۰ یا ۵۰۳ برمی‌گرداند.

## انتشار و نسخه‌بندی

نسخه‌ها از [نسخه‌بندی معنایی](https://semver.org) پیروی می‌کنند و به شکل تگ git هستند (`v1.2.3`). هر انتشار همه‌ی باینری‌ها، فایل `sha256sums.txt` و ایمیج Docker را دارد. ایمیج هم با نام تگ git و هم بدون `v` منتشر می‌شود: `ghcr.io/iprodev/lightwarp:v1.2.3` و `:1.2.3`، به‌علاوه‌ی `:1.2` و `:latest`. (نسخه‌ی v0.1.1 فقط با `:v0.1.1`، `:0.1` و `:latest` منتشر شد.) شماره‌ی نسخه داخل باینری ثبت می‌شود (`lightwarp version`).

* **از مرورگر یا گوشی:** به *Actions → Release → Run workflow* بروید. یکی از `patch` (v0.1.0 → v0.1.1)، `minor` (→ v0.2.0) یا `major` (→ v1.0.0) را انتخاب کنید، یا نسخه‌ی دقیق مثل `v1.0.0-beta.1` را بنویسید. workflow خودش تگ را می‌سازد، باینری‌ها را build می‌کند و release را منتشر می‌کند.
* **با git:** `git tag v0.2.0 && git push origin v0.2.0`

نسخه‌هایی که پسوند دارند (مثل `-beta.1`) به‌صورت pre-release منتشر می‌شوند و تگ `latest` داکر را تغییر نمی‌دهند. نصب‌کننده با `--version vX.Y.Z` نسخه‌ی مشخصی نصب می‌کند. بعد از اولین انتشار Docker، اگر می‌خواهید دیگران بدون لاگین ایمیج را بگیرند، پکیج `lightwarp` را در بخش *Packages* عمومی (public) کنید.

## مجوز و قدردانی

MIT © 2026 Hemin Chawroka Yekshava

این پروژه [wireguard-go](https://git.zx2c4.com/wireguard-go) را (با مجوز MIT و ثابت‌های کم‌حافظه) در خود دارد و از netstack پروژه‌ی [gVisor](https://gvisor.dev) (Apache-2.0) و [uTLS](https://github.com/refraction-networking/utls) (BSD-3-Clause) استفاده می‌کند. کلاینت API وارپ بر اساس پیاده‌سازی [wgcf](https://github.com/ViRb3/wgcf) (MIT) نوشته شده است.

LightWarp هیچ ارتباطی با Cloudflare ندارد. WARP سرویس کلادفلر است؛ شرایط استفاده‌ی آن را رعایت کنید.

</div>
