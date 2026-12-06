<div dir="rtl">

# LightWarp

**استخر پروکسی SOCKS5/HTTP بسیار سبک روی Cloudflare WARP، با WireGuard در فضای کاربر یا MASQUE (HTTP/3).**

[![CI](https://github.com/iprodev/LightWarp/actions/workflows/ci.yml/badge.svg)](https://github.com/iprodev/LightWarp/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/iprodev/LightWarp?sort=semver)](https://github.com/iprodev/LightWarp/releases/latest) [![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

[English](README.md) · **فارسی** · [کوردی](README.ckb.md) · [中文](README.zh-CN.md) · [Русский](README.ru.md)

LightWarp تعداد N اکانت رایگان (یا WARP+) کلادفلر را به N پروکسی SOCKS5/HTTP تبدیل می‌کند. هر پروکسی از تونل WARP خودش خارج می‌شود. یک پورت چرخشی هم هست که اتصال‌ها را بین همه‌ی تونل‌های سالم پخش می‌کند. همه‌ی تونل‌ها داخل **یک باینری کوچک و استاتیک Go** اجرا می‌شوند. به root، `/dev/net/tun`، WireGuard کرنل، network namespace و Docker نیازی نیست (فقط حالت VPN اپ از کارت TUN استفاده می‌کند). تونل‌ها با WireGuard کار می‌کنند، یا با **MASQUE**، پروتکل HTTP/3 کلاینت رسمی که روی UDP 443 شبیه HTTPS معمولی است و جایی که WireGuard بسته است به کار می‌آید.

هر اکانت WARP پورت مخصوص خودش را دارد، همه‌چیز به‌طور پیش‌فرض فقط روی 127.0.0.1 گوش می‌دهد، و نصب‌کننده‌ی یک‌خطی آن را به‌صورت سرویس systemd با دستورهای `status`، `test` و `export` راه می‌اندازد. به‌جای یک پروسه برای هر پروکسی، همه‌ی تونل‌ها در یک پروسه اجرا می‌شوند که برای مصرف کم رم بهینه شده است.

## مصرف رم

این اعداد با خود باینری و در برابر یک سرور جعلی WARP روی همان سیستم (`tools/fakewarp`، و با `-masque` برای سرور MASQUE) روی Linux amd64 اندازه‌گیری شده‌اند. منظور از «زیر بار»، چهار دانلود همزمان ۲ مگابایتی برای هر تونل است.

<div dir="ltr">

| تونل‌ها | انتقال | RSS در حالت بیکار | بیشینه‌ی RSS زیر بار | حافظه‌ی ناشناس (anon) در حالت بیکار |
|------:|------|------:|------:|------:|
| 1  | WireGuard | 17 MB | 19 MB | 3.4 MB |
| 12 | WireGuard | 21 MB | 40 MB | 7.1 MB |
| 50 | WireGuard | 30 MB | 95 MB | 16 MB  |
| 1  | MASQUE    | 18 MB | 20 MB | 3.4 MB |
| 12 | MASQUE    | 23 MB | 34 MB | 7.6 MB |
| 50 | MASQUE    | 32 MB | 92 MB | 17 MB  |

</div>

حدود ۱۳ مگابایت از این RSS صفحه‌های کد خود باینری است. این صفحه‌ها file-backed و اشتراکی‌اند و فقط یک بار حساب می‌شوند، پس هر تونل بیکار اضافه فقط حدود **۰٫۳ مگابایت** خرج دارد. بعد از یک انفجار ترافیک، جمع‌کننده‌ی حافظه رم آزادشده را به سیستم‌عامل پس می‌دهد و با بسته‌شدن اتصال‌ها، RSS به سمت سطح حالت بیکار برمی‌گردد. این اعداد روی یک ماشین مجازی ۲ هسته‌ای گرفته شده‌اند. `tunnel.workers` (پیش‌فرض ۲) تعداد goroutineهای رمزنگاری هر تونل را محدود می‌کند، پس روی سرورهای پرهسته هم هزینه‌ی هر تونل همین‌قدر می‌ماند.

چرا این‌قدر سبک است:

* **یک پروسه.** یک runtime، یک نگاشت باینری و یک API، هر تعداد تونل که باشد.
* **bind یوزرلند با batch یک.** bind پیش‌فرض wireguard-go برای هر سوکت ۱۲۸ بافر ۶۴ کیلوبایتی از قبل رزرو می‌کند. bind خود LightWarp فقط یکی نگه می‌دارد.
* **ثابت‌های کم‌حافظه برای wireguard-go**، به همان ایده‌ی نسخه‌ی iOS خود WireGuard: بافر ۲ کیلوبایتی به‌جای ۶۴ کیلوبایتی، و حداکثر ۲۵۶ بافر برای هر تونل. توضیح کامل در [`third_party/wireguard-go/LIGHTWARP.md`](third_party/wireguard-go/LIGHTWARP.md) است.
* **پشته‌ی gVisor تنظیم‌شده.** بافرهای TCP از ۱۲۸ کیلوبایت شروع می‌شوند و تا سقف قابل تنظیم `tcp_buffer_max` خودکار بزرگ می‌شوند. بافرهای ۱۶ کیلوبایتی relay هم از یک pool بازاستفاده می‌شوند.
* **تنظیم GC و یک جمع‌کننده‌ی حافظه** که بعد از انفجار ترافیک، رم آزادشده را به سیستم‌عامل پس می‌دهد (`gc_percent`، `memory_trim` و `memory_limit`).

## سرعت و CPU: مقایسه‌ی WireGuard و MASQUE

این اعداد با [`tools/bench`](tools/bench) و در برابر سرورهای جعلی WARP روی همان سیستم اندازه‌گیری شده‌اند: ۴ تونل، و ترافیک از پورت SOCKS5 هر تونل. LightWarp روی یک هسته از یک ماشین مجازی ۲ هسته‌ای (Intel Xeon با ۲٫۱ گیگاهرتز، Linux amd64) قفل شده است و سرور جعلی و کلاینت روی هسته‌ی دیگر اجرا می‌شوند. هر تست ۵۱۲ مگابایت جابه‌جا می‌کند (تست موازی ۱۶ × ۱۲۸ مگابایت). جدول میانه‌ی ۴ اجرا برای هر نوع انتقال را نشان می‌دهد؛ اجراها به‌نوبت انجام شده‌اند تا نوسان سرعت ماشین مجازی روی هر دو یکسان اثر بگذارد، و هر اجرای تکی حداکثر ۱۷٪ با میانه فاصله داشت.

<div dir="ltr">

| | WireGuard | MASQUE |
|---|---:|---:|
| دانلود، ۱ اتصال | 835 Mbit/s | 444 Mbit/s |
| آپلود، ۱ اتصال | 750 Mbit/s | 357 Mbit/s |
| دانلود، ۴ تونل × ۴ اتصال | 836 Mbit/s | 567 Mbit/s |
| زمان CPU برای هر GiB، دانلود | 8.3 s | 15.4 s |
| زمان CPU برای هر GiB، آپلود | 10.6 s | 20.0 s |
| زمان CPU برای هر GiB، دانلود ۴ × ۴ | 9.0 s | 13.5 s |
| CPU هنگام دانلود پیوسته با ۱۰۰ مگابیت بر ثانیه | 12 % | 21 % |
| بیشینه‌ی RSS در طول تست‌ها | 32 MB | 35 MB |
| CPU در حالت بیکار | 0.02 % | 0.00 % |
| RSS در حالت بیکار | 17.7 MB | 19.2 MB |

</div>

اعداد CPU مربوط به خود LightWarp هستند، به درصد از یک هسته.

* **WireGuard سریع‌تر است و CPU کمتری می‌خواهد.** MASQUE برای هر بایت ۱٫۵ تا ۱٫۹ برابر CPU مصرف می‌کند. QUIC در فضای کاربر برای هر بسته کار بیشتری از WireGuard انجام می‌دهد (تأیید دریافت، تشخیص بسته‌های گم‌شده، تنظیم آهنگ ارسال و یک کپی اضافه از هر datagram)، و کنترل ازدحامش روی TCP داخل تونل اجرا می‌شود.
* **تونل‌های بیکار تقریباً هیچ CPUای مصرف نمی‌کنند** و رم حالت بیکار در هر دو نوع انتقال تقریباً یکی است. زیر بار، بیشتر RSS داده‌هایی است که منتظر طرف کندتر مانده‌اند، که این‌جا کلاینت است (حداکثر `tcp_buffer_max` برای هر اتصال)، و بعد از پایان انتقال پایین می‌آید.
* زمان CPU برای هر GiB هزینه‌ی خود LightWarp است: یک هسته‌ی کاملاً مشغول برای حدود ۱۰۴۰ مگابیت بر ثانیه دانلود با WireGuard یا ۵۶۰ مگابیت با MASQUE کافی است. سرعت‌های جدول از این کمترند، چون هسته‌ی LightWarp همیشه گلوگاه نبود: در تست‌های دانلود، هسته‌ی دیگر (سرور جعلی و کلاینت) دست‌کم به همان اندازه مشغول بود.
* روی اینترنت معمولاً اتصال شما و کلادفلر سرعت را تعیین می‌کنند. هر جا WireGuard کار می‌کند از آن استفاده کنید، و MASQUE را برای جایی بگذارید که UDP یا WireGuard بسته یا کند شده است.

برای اجرای این بنچمارک (لینوکس با `taskset` و دست‌کم ۲ هسته):

<div dir="ltr">

```bash
go build -o /tmp/lightwarp ./cmd/lightwarp
go run ./tools/bench -bin /tmp/lightwarp -transports wireguard,masque,masque,wireguard -rounds 2
```

</div>

### بافرهای UDP

بافر پیش‌فرض UDP در کرنل (حدود ۲۰۸ کیلوبایت) وقتی چند اتصال TCP هم‌زمان از یک تونل بسته‌های پشت‌سرهم بفرستند پر می‌شود، و هر بسته‌ای که دور ریخته شود TCP را کند می‌کند. LightWarp بافر ۲ مگابایتی درخواست می‌کند. بدون root، لینوکس این مقدار را به `net.core.rmem_max` و `wmem_max` محدود می‌کند؛ برای همین نصب‌کننده هر دو را به ۴ مگابایت می‌رساند (`--no-sysctl` این کار را نمی‌کند) و `lightwarp doctor` اگر کمتر باشند هشدار می‌دهد. با Docker یا نصب دستی، این دستور را روی خود سرور (host) اجرا کنید:

<div dir="ltr">

```bash
sudo sysctl -w net.core.rmem_max=4194304 net.core.wmem_max=4194304
```

</div>

با ۵۰ تونل WireGuard و ۴ دانلود موازی ۲ مگابایتی روی هر کدام، با بافر پیش‌فرض حدود ۱۳٬۷۰۰ بسته دور ریخته شد و دانلودها ۳۳ ثانیه طول کشید؛ با بافر ۲ مگابایتی هیچ بسته‌ای دور ریخته نشد و ۱۱ ثانیه طول کشید.

## امکانات

* N تونل WARP به N پورت SOCKS5 (`40001…`)، پورت HTTP اختیاری برای هر تونل، و **پورت چرخشی SOCKS5 (`40000`) و HTTP (`41000`)**. استراتژی‌ها: `round_robin`، `random`، `least_conn` و `sticky` (هر IP کلاینت همیشه به یک تونل می‌رود).
* SOCKS5 با `CONNECT` و **`UDP ASSOCIATE`**، و HTTP با `CONNECT` و درخواست ساده و keep-alive. احراز هویت با نام کاربری و رمز اختیاری است. DNS از داخل تونل حل می‌شود (`socks5h`).
* **ثبت خودکار اکانت** با اثر انگشت TLS اپ اندروید. محدودیت حدود ۶ ثبت‌نام پشت‌سرهم کلادفلر رعایت می‌شود (منتظر ماندن بعد از HTTP 429). می‌تواند از داخل یک تونل سالم ثبت‌نام کند و کلید WARP+ را هم اعمال می‌کند.
* **ایمپورت** فایل `.conf` وایرگارد (خروجی wgcf، warp-plus و Hiddify، همراه خط `Reserved =`)، فایل `wgcf-account.toml`، فایل `config.json` یک کلاینت MASQUE یا `accounts.json` یک LightWarp دیگر (ورودی‌های خراب رد و گزارش می‌شوند).
* **Health check** با `/cdn-cgi/trace` که IP خروجی، دیتاسنتر، کشور و تأخیر را ثبت می‌کند. تونل خراب اول از چرخش بیرون می‌رود، بعد endpointش درجا عوض می‌شود، و در آخر اکانت رایگانش جایگزین می‌شود. اکانت‌های ایمپورتی و WARP+ هیچ‌وقت خودکار دور ریخته نمی‌شوند.
* **دو نوع انتقال**: WireGuard (پیش‌فرض) یا **MASQUE** (`tunnel.transport: masque`): بسته‌های IP داخل datagramهای HTTP/3 روی QUIC به UDP 443، مثل حالت جدیدتر کلاینت رسمی. اکانت‌ها خودکار برای آن ثبت (enroll) می‌شوند.
* **Failover روی پورت‌های چرخشی**: اگر تونلِ انتخاب‌شده مرده باشد، اتصال روی تونل دیگری دوباره امتحان می‌شود، و خطاهای پشت‌سرهم به‌جای صبر تا دور بعد، فوراً یک health check راه می‌اندازند.
* **امن به‌طور پیش‌فرض**: پروکسیِ بازِ بدون رمز اجرا نمی‌شود، تعداد اتصال هر کلاینت محدود است، بعد از رمزهای اشتباه پشت‌سرهم IP بن می‌شود، اندازه‌ی هدر HTTP محدود است، و خطای یک کلاینت هیچ‌وقت بقیه‌ی تونل‌ها را از کار نمی‌اندازد. بخش [امنیت](#امنیت) را ببینید.
* **محدودیت‌ها**: اتصال‌های بیکار، از جمله نیمه‌بسته‌ها، بعد از `proxy.idle_timeout` (۱۰ دقیقه) بسته می‌شوند، `proxy.max_conns` (۴۰۹۶) سقف کلاینت‌های هم‌زمان است و `proxy.max_conns_per_ip` (۲۵۶) سقف یک آدرس عمومی.
* **Reload بدون ری‌استارت**: `systemctl reload lightwarp`، `kill -HUP` یا `lightwarp reload` تغییرات فایل کانفیگ را درجا اعمال می‌کند.
* **`lightwarp doctor`** ساعت، DNS (از جمله جواب‌های جعلی)، UDP/WireGuard، QUIC/MASQUE، سقف بافرهای UDP، API وارپ و سرویس در حال اجرا را چک می‌کند و می‌گوید چه چیزی را باید عوض کرد.
* **IP خروجی یکتا** (`unique_ip.enabled`، به‌طور پیش‌فرض خاموش): اگر دو تونل سالم یک IP خروجی داشته باشند، تونلی که زودتر آن IP را گرفته نگهش می‌دارد و دیگری عوض می‌شود: اول با endpoint جدید، و برای اکانت‌های رایگان بعد با یک اکانت یدکی یا تازه‌ثبت‌شده. اکانت قبلی سالم است و به‌عنوان یدکی نگه داشته می‌شود، و برای این کار در کل استخر حداکثر `unique_ip.new_accounts_per_hour` (۲) اکانت در ساعت ثبت می‌شود. بعد از `unique_ip.attempts` (۴) بار تغییر، تونل IP تکراری را نگه می‌دارد و بعد از ۳۰ دقیقه، بعد ۱ ساعت، ۲ ساعت و... تا حداکثر ۱۲ ساعت دوباره امتحان می‌کند. WARP اغلب IPv4 خروجی را بین اکانت‌ها مشترک می‌کند، پس این کار تضمینی نیست. مقایسه روی همان نوع آدرسی انجام می‌شود که health check استفاده می‌کند (IPv4، یا IPv6 با `ip_preference: ipv6`). `lightwarp status` موارد تکراری را با `(dup)` نشان می‌دهد.
* **اسکنر endpoint** که به IP و پورت‌های تصادفی در رنج‌های WARP یک handshake واقعی WireGuard می‌فرستد و نتیجه‌ها را بر اساس RTT مرتب می‌کند. می‌تواند هنگام شروع هم خودکار اجرا شود (`scan_on_start`).
* **گزینه‌های ضد DPI**: بایت‌های `reserved` کلادفلر، بسته‌های «نویز» اختیاری قبل از هر handshake، و endpoint و پورت دلخواه.
* انتخاب IPv4 یا IPv6 داخل تونل (`ip_preference: ipv6` برای خروج با IPv6 وارپ). روی سرورهای فقط-IPv6، endpointهای IPv6 وارپ خودکار استفاده می‌شوند.
* REST API، متریک Prometheus روی `/metrics` و دستورهای `status`، `test`، `export`، `rotate`، `replace`، `reload` و `doctor`.
* باینری استاتیک برای لینوکس (amd64، arm64، armv6/7، 386، mips/mipsle softfloat برای OpenWrt، mips64، riscv64 و loong64)، اندروید/Termux، مک، ویندوز و FreeBSD، به‌همراه ایمیج Docker چندمعماری.

## اپ

اپ LightWarp برای **اندروید، ویندوز، مک و لینوکس** همین موتور را پشت یک دکمه‌ی «اتصال» می‌گذارد. آن را از [انتشارهای اپ](https://github.com/iprodev/LightWarp/releases?q=app-v&expanded=true) دانلود کنید (تگ‌های `app-v…`؛ موتور انتشارهای `v…` خودش را دارد).

«اتصال» سه حالت دارد:

* **کل دستگاه (VPN)**، حالت پیش‌فرض. در اندروید یک VPN است: همه‌ی برنامه‌ها و DNS از تونل‌های WARP عبور می‌کنند و در اندروید ۱۳ به بالا شبکه‌ی محلی مستقیم می‌ماند. در ویندوز، مک و لینوکس موتور یک کارت شبکه‌ی TUN می‌سازد (در ویندوز Wintun) و مسیر پیش‌فرض را می‌گیرد؛ برای همین موقع اتصال دسترسی ادمین می‌خواهد: UAC، پنجره‌ی رمز مک یا `pkexec`. ترافیک خود LightWarp به کلادفلر روی کارت شبکه‌ی واقعی می‌ماند و LAN کار می‌کند. DNS از تونل‌ها به 1.1.1.1 می‌رود (در لینوکس با `resolvectl`). اگر اپ بسته شود یا کرش کند، موتور خودش متوقف می‌شود و مسیرها و تغییرات DNS را برمی‌گرداند.
* **پروکسی سیستم** (دسکتاپ): پروکسی سیستم را روی پورت چرخشی HTTP می‌گذارد و هنگام قطع اتصال تنظیمات قبلی را برمی‌گرداند. دسترسی ادمین نمی‌خواهد و مرورگرها و برنامه‌هایی را پوشش می‌دهد که از پروکسی سیستم پیروی می‌کنند (ویندوز، مک، GNOME).
* **فقط پروکسی**: فقط پورت‌های SOCKS5/HTTP را روشن می‌کند و چیز دیگری را تغییر نمی‌دهد.

تونل‌ها (بررسی، اندپوینت جدید، اکانت جدید)، اکانت‌ها (ثبت، ایمپورت فایل، کلید WARP+)، تنظیمات، `doctor` و لاگ‌ها هم در اپ هستند. زبان‌ها: English، فارسی، کوردی، 中文 و Русский. دکمه وقتی «متصل» نشان می‌دهد که دست‌کم یک تونل کار کند.

**مدیریت سرور از گوشی.** سرور را با `--app` نصب کنید:

<div dir="ltr">

```bash
curl -fsSL https://raw.githubusercontent.com/iprodev/LightWarp/main/install.sh | sudo bash -s -- --app
```

</div>

این کار API مدیریت را روی پورت TCP 9090 (با `--app-port N` عوض می‌شود) با HTTPS، گواهی self-signed و توکن تصادفی باز می‌کند و یک لینک چاپ می‌کند (`lightwarp://HOST:9090?token=…&tls=1&fp=…`). در اپ، منوی سرور را در بالای صفحه باز کنید، «افزودن سرور» را بزنید و لینک را بچسبانید. اپ فقط به گواهی‌ای اعتماد می‌کند که اثر انگشتش در لینک است. لینک را محرمانه نگه دارید، چون کنترل کامل سرور را می‌دهد. پورت را در فایروال باز کنید (`ufw allow 9090/tcp`). دستور `sudo lightwarp link` لینک را دوباره چاپ می‌کند.

ساختن اپ: `app/tool/build_engine.sh android|linux|windows|macos` و بعد `flutter build …` در پوشه‌ی `app/` (Flutter 3.50). [`app/README.md`](app/README.md) را ببینید.

## نصب

### سرور لینوکس (systemd)

<div dir="ltr">

```bash
curl -fsSL https://raw.githubusercontent.com/iprodev/LightWarp/main/install.sh | sudo bash
```

</div>

گزینه‌ها: `--count 12`، `--listen 0.0.0.0`، `--user U --pass P`، `--open`، `--port 40001`، `--version v0.3.0`، `--no-sysctl`، `--app [--app-port N]` (بخش «اپ» را ببینید) و `--uninstall [--purge]`. سرویس با کاربر بدون دسترسی `lightwarp` و با محدودیت‌های امنیتی systemd اجرا می‌شود. کانفیگ در `/etc/lightwarp/config.yaml` و اکانت‌ها در `/var/lib/lightwarp` ذخیره می‌شوند.

با `--listen 0.0.0.0` و بدون `--user/--pass`، نصب‌کننده یک رمز می‌سازد و نشان می‌دهد (`--open` این کار را نمی‌کند، برای پورت‌هایی که فایروال از آن‌ها محافظت می‌کند). موقع به‌روزرسانی، اول کانفیگ فعلی را با نسخه‌ی جدید چک می‌کند و اگر نسخه‌ی جدید با آن اجرا نشود، بدون هیچ تغییری متوقف می‌شود. نصب‌کننده سقف بافرهای UDP کرنل را هم به ۴ مگابایت می‌رساند (بخش «بافرهای UDP» را ببینید؛ `--no-sysctl` این کار را نمی‌کند).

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

کانفیگ کانتینر `allow_open_proxy: true` دارد: داخل کانتینر پورت‌ها فقط جایی در دسترس‌اند که publishشان کنید، و مثال‌ها روی 127.0.0.1 publish می‌کنند. اگر روی آدرس عمومی publish می‌کنید، کانفیگی با `auth.username`/`auth.password` و `api.token` mount کنید. دستور `docker kill -s HUP lightwarp` کانفیگ را reload می‌کند. برای سرعت کامل، سقف بافرهای UDP را روی خود سرور (host) بالا ببرید (بخش «بافرهای UDP» را ببینید).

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
lightwarp reload                         اعمال کانفیگ تغییرکرده (مثل SIGHUP)
lightwarp doctor [--json]                چه چیزی جلوی WARP را در این شبکه گرفته؟
lightwarp config > config.yaml           کانفیگ پیش‌فرض با توضیحات
lightwarp config check [-c FILE]         بررسی درستی فایل کانفیگ
lightwarp config get KEY                 چاپ یک تنظیم، مثلاً api.token
lightwarp config set KEY=VALUE ...       تغییر تنظیمات در فایل (توضیحات می‌مانند)
lightwarp link [--host HOST]             لینک افزودن این سرور به اپ
lightwarp run --tun                      عبور ترافیک کل این کامپیوتر از استخر (root/ادمین)
lightwarp sysproxy on --http ADDR | off | status   پروکسی سیستم دسکتاپ (برای اپ)
lightwarp manage OPERATION                         اکانت‌ها و تنظیمات به‌صورت JSON وقتی خاموش است (برای اپ)
```

</div>

## پیکربندی

همه‌ی کلیدها اختیاری‌اند. `lightwarp config` همه را با مقدار پیش‌فرض و توضیح چاپ می‌کند؛ فایل [`config.example.yaml`](config.example.yaml) را هم ببینید. کلیدهایی که بیشتر تغییر می‌کنند:

<div dir="ltr">

```yaml
count: 12
listen: 0.0.0.0              # باز کردن پورت‌ها برای بیرون (حتماً auth بگذارید!)
public_host: 203.0.113.10    # آدرسی که "lightwarp export" نشان می‌دهد (پیش‌فرض: خودکار)
auth: {username: me, password: secret, max_failures: 10, ban_time: 10m}
pool: {socks: 0.0.0.0:40000, http: 0.0.0.0:41000, strategy: least_conn}
tunnel:
  transport: masque          # HTTP/3 به‌جای WireGuard
  endpoints: ["162.159.192.1:2408", "188.114.97.3:4500"]   # برای WireGuard
  ip_preference: ipv6        # خروج با IPv6 وارپ
  noise: {count: 5}          # برای شبکه‌های فیلترشده
proxy: {idle_timeout: 10m, max_conns: 4096, max_conns_per_ip: 256}
unique_ip: {enabled: true}   # یک IP خروجی برای هر تونل (بدون تضمین)
memory_limit: 64MiB          # سقف رم برای VPS یا روتر کوچک
```

</div>

## Reload بدون ری‌استارت

فایل کانفیگ را ویرایش کنید و یکی از این‌ها را اجرا کنید:

<div dir="ltr">

```bash
sudo systemctl reload lightwarp      # systemd (سیگنال SIGHUP می‌فرستد)
kill -HUP $(pidof lightwarp)         # همه‌جا
lightwarp reload                     # از طریق API، روی ویندوز هم
```

</div>

رمز و نام کاربری، محدودیت‌ها، بن‌ها، استراتژی استخر، تنظیمات health، `unique_ip`، `warp` و حافظه، `log_level` و `api.token` بلافاصله برای اتصال‌های جدید اعمال می‌شوند. تغییر تنظیمات `tunnel` (نوع انتقال، MTU، DNS، endpointها و...) تونل‌ها را یکی‌یکی از نو می‌سازد تا استخر در این مدت کار کند. `data_dir`، `count`، آدرس‌ها و پورت‌های listen و `api.listen` به ری‌استارت نیاز دارند؛ reload این را اعلام می‌کند و مقدار فعلی‌شان را نگه می‌دارد. فایلی که خطا دارد، یا پروکسی را بدون رمز باز می‌گذارد، رد می‌شود و هیچ چیز تغییر نمی‌کند.

## MASQUE (HTTP/3)

<div dir="ltr">

```yaml
tunnel:
  transport: masque
```

</div>

MASQUE بسته‌های IP تونل را داخل datagramهای HTTP/3 (CONNECT-IP، RFC 9484) روی QUIC می‌فرستد؛ همان پروتکلی که کلاینت رسمی WARP علاوه بر WireGuard دارد. روی شبکه شبیه هر اتصال HTTP/3 دیگری به UDP 443 است، و در شبکه‌هایی که WireGuard را می‌بندند یا کند می‌کنند کمک می‌کند.

* اکانت‌هایی که LightWarp ثبت کرده (یا همراه توکن API ایمپورت شده‌اند) خودکار برای MASQUE ثبت می‌شوند: یک کلید ECDSA جدید به API وارپ فرستاده و در `accounts.json` ذخیره می‌شود. کلادفلر برای هر دستگاه فقط یک کلید نگه می‌دارد، پس برگشت به `wireguard` کلید WireGuard را دوباره ثبت می‌کند. اکانت‌های فایل `.conf` وایرگارد توکن ندارند و روی WireGuard می‌مانند.
* endpointها: آدرسی که API برمی‌گرداند (`162.159.198.1` و برای IPv6 `2606:4700:103::1`) روی UDP 443، و بعد پورت‌های 500، 1701، 4500، 4443، 8443 و 8095. با `tunnel.masque.endpoints` می‌توانید آن‌ها را عوض کنید. چرخش و بازیابی مثل WireGuard کار می‌کند و اتصال QUIC قطع‌شده خودش دوباره وصل می‌شود.
* گواهی TLS سرور به کلیدی که API داده pin می‌شود.
* اسکنر و `scan_on_start` مخصوص WireGuard هستند؛ `lightwarp doctor` نشان می‌دهد QUIC از شبکه‌ی شما به سرور MASQUE می‌رسد یا نه.
* مصرف رم تقریباً مثل WireGuard است، ولی MASQUE برای هر بایت ۱٫۵ تا ۱٫۹ برابر CPU می‌خواهد (بخش «سرعت و CPU» را ببینید). باینری به‌خاطر کتابخانه‌ی QUIC حدود ۱٫۷ مگابایت بزرگ‌تر شده است.

## امنیت

* **پروکسی باز ناخواسته ممنوع.** اگر یک پورت پروکسی (`listen`، `pool.socks`، `pool.http`) بدون `auth`، یا API (`api.listen`) بدون `api.token`، از سیستم‌های دیگر در دسترس باشد، LightWarp اجرا نمی‌شود. روی 127.0.0.1 گوش بدهید، رمز بگذارید، یا فقط برای پورت‌هایی که فایروال از آن‌ها محافظت می‌کند `allow_open_proxy: true` را فعال کنید. `lightwarp config check` این را قبل از ری‌استارت به شما می‌گوید.
* **محدودیت هر کلاینت.** یک آدرس عمومی (کلاینت IPv6 به ازای هر /64 حساب می‌شود) حداکثر `proxy.max_conns_per_ip` اتصال دارد، پس نمی‌تواند با handshakeهای نیمه‌کاره کل `proxy.max_conns` را پر کند.
* **بن بعد از رمز اشتباه.** بعد از `auth.max_failures` (۱۰) رمز اشتباه پشت‌سرهم، آن آدرس برای `auth.ban_time` (۱۰ دقیقه) رد می‌شود؛ همین برای توکن اشتباه API هم هست. درخواست بدون رمز (اولین درخواست معمول HTTP) حساب نمی‌شود.
* آدرس‌های loopback، خصوصی (RFC 1918 و ULA)، link-local و CGNAT/Tailscale از محدودیت هر آدرس و از بن معاف‌اند: پشت publish پورت داکر یا NAT، همه‌ی کلاینت‌های محلی یک آدرس دارند.
* هدر درخواست HTTP حداکثر ۶۴ کیلوبایت است (بیشتر از آن جواب 431 می‌گیرد) و این قبل از چک رمز انجام می‌شود؛ هدر پاسخ سرور مقصد هم حداکثر ۲۵۶ کیلوبایت.
* panic موقع سرویس‌دادن به یک کلاینت یا در یک کار پس‌زمینه ثبت می‌شود و فقط همان کلاینت یا کار را تمام می‌کند.
* ورودی‌های خراب `accounts.json` (مثلاً `null` یا کلید ناقص) به‌جای خواباندن سرویس، با هشدار رد می‌شوند.

## شبکه‌های فیلترشده (مثلاً ایران)

1. دستور `lightwarp doctor` را اجرا کنید. ساعت اشتباه، جواب‌های جعلی DNS (`10.10.34.x`)، رد شدن یا نشدن handshake وایرگارد و QUIC، و در دسترس بودن API وارپ را نشان می‌دهد.
2. دستور `lightwarp scan --top 10 -o endpoints.txt` را اجرا کنید. اگر هیچ endpointی جواب نداد، `--noise 5` و/یا `-6` را اضافه کنید.
3. نتیجه را زیر `tunnel.endpoints` بگذارید، یا `tunnel.scan_on_start: true` را فعال کنید.
4. مقدار `tunnel.noise.count` را بین ۵ تا ۱۰ امتحان کنید.
5. اگر WireGuard همچنان بسته است ولی QUIC کار می‌کند، `tunnel.transport: masque` را بگذارید.
6. اگر API ثبت‌نام مسدود است، اکانت‌هایی را که جای دیگری ساخته‌اید با `lightwarp import` وارد کنید. همین که یک تونل کار کند، ثبت‌نام‌ها و ثبت کلید MASQUE خودکار از داخل همان تونل انجام می‌شوند.

## API

آدرس `api.listen` به‌طور پیش‌فرض `127.0.0.1:9090` است و توکن `api.token` اختیاری است.

<div dir="ltr">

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

</div>

با `api.tls: true` این API روی HTTPS با گواهی self-signed اجرا می‌شود (`api-cert.pem` در پوشه‌ی داده)؛ `lightwarp link` اثر انگشت آن را چاپ می‌کند. دستورهای `status`، `test` و `export` هم به همین شکل به آن اعتماد می‌کنند.

## نحوه‌ی کار

<div dir="ltr">

```
client ──SOCKS5/HTTP──► LightWarp (one process)
                         ├─ slot 1: gVisor TCP/IP ─► wireguard-go ─► batch-1 UDP ─► WARP edge ─► Internet
                         ├─ slot 2: gVisor TCP/IP ─► CONNECT-IP over HTTP/3 (QUIC, UDP 443) ─► WARP MASQUE edge
                         ├─ slot 3: …
                         └─ rotating port → picks a healthy slot per connection
```

</div>

هر اسلات یک اکانت، یک دیوایس WireGuard در فضای کاربر یا یک اتصال MASQUE، و یک پشته‌ی شبکه‌ی gVisor دارد. پروکسی‌ها مستقیم داخل همین پشته dial می‌کنند، پس بسته‌ها هیچ‌وقت به جدول routing سیستم نمی‌رسند.

## توسعه

<div dir="ltr">

```bash
make test                                   # تست‌های واحد و end-to-end (بدون نیاز به کلادفلر)
go run ./tools/fakewarp -n 12 -dir /tmp/b   # سرور جعلی WARP و کانفیگ (‎-masque: سرور MASQUE)
go run ./cmd/lightwarp run -c /tmp/b/config.yaml
go build -o /tmp/lightwarp ./cmd/lightwarp
go run ./tools/bench -bin /tmp/lightwarp    # بنچمارک سرعت، CPU و رم: WireGuard در برابر MASQUE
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

اپ انتشارهای جداگانه‌ی خودش را دارد (تگ‌های `app-vX.Y.Z`، از *Actions → App release*) و هر کدام از همان commitِ موتورِ داخلش ساخته می‌شود. بقیه‌ی این بخش درباره‌ی موتور است.

نسخه‌ها از [نسخه‌بندی معنایی](https://semver.org) پیروی می‌کنند و به شکل تگ git هستند (`v1.2.3`). هر انتشار همه‌ی باینری‌ها، فایل `sha256sums.txt` و ایمیج Docker را دارد. ایمیج هم با نام تگ git و هم بدون `v` منتشر می‌شود: `ghcr.io/iprodev/lightwarp:v1.2.3` و `:1.2.3`، به‌علاوه‌ی `:1.2` و `:latest`. (نسخه‌ی v0.1.1 فقط با `:v0.1.1`، `:0.1` و `:latest` منتشر شد.) شماره‌ی نسخه داخل باینری ثبت می‌شود (`lightwarp version`).

* **از مرورگر یا گوشی:** به *Actions → Release → Run workflow* بروید. یکی از `patch` (v0.1.0 → v0.1.1)، `minor` (→ v0.2.0) یا `major` (→ v1.0.0) را انتخاب کنید، یا نسخه‌ی دقیق مثل `v1.0.0-beta.1` را بنویسید. workflow خودش تگ را می‌سازد، باینری‌ها را build می‌کند و release را منتشر می‌کند.
* **با git:** `git tag v0.2.0 && git push origin v0.2.0`

نسخه‌هایی که پسوند دارند (مثل `-beta.1`) به‌صورت pre-release منتشر می‌شوند و تگ `latest` داکر را تغییر نمی‌دهند. نصب‌کننده با `--version vX.Y.Z` نسخه‌ی مشخصی نصب می‌کند. بعد از اولین انتشار Docker، اگر می‌خواهید دیگران بدون لاگین ایمیج را بگیرند، پکیج `lightwarp` را در بخش *Packages* عمومی (public) کنید.

## مجوز و قدردانی

MIT © 2026 Hemin Chawroka Yekshava

این پروژه [wireguard-go](https://git.zx2c4.com/wireguard-go) را (با مجوز MIT و ثابت‌های کم‌حافظه) در خود دارد و از netstack پروژه‌ی [gVisor](https://gvisor.dev) (Apache-2.0) و [uTLS](https://github.com/refraction-networking/utls) (BSD-3-Clause) استفاده می‌کند. برای MASQUE از [quic-go](https://github.com/quic-go/quic-go) و [qpack](https://github.com/quic-go/qpack) (MIT) استفاده می‌شود. کلاینت API وارپ بر اساس پیاده‌سازی [wgcf](https://github.com/ViRb3/wgcf) (MIT) نوشته شده است، و جزئیات پروتکل MASQUE کلادفلر را پروژه‌ی [usque](https://github.com/Diniboy1123/usque) (MIT) مستند کرده است.

LightWarp هیچ ارتباطی با Cloudflare ندارد. WARP سرویس کلادفلر است؛ شرایط استفاده‌ی آن را رعایت کنید.

</div>
