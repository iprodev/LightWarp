<div dir="rtl">

# LightWarp

[![CI](https://github.com/iprodev/LightWarp/actions/workflows/ci.yml/badge.svg)](https://github.com/iprodev/LightWarp/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/iprodev/LightWarp?sort=semver)](https://github.com/iprodev/LightWarp/releases/latest) [![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

[English](README.md) · [فارسی](README.fa.md) · **کوردی** · [中文](README.zh-CN.md) · [Русский](README.ru.md)

**پوولێکی پرۆکسی SOCKS5/HTTP ی زۆر سووک لەسەر Cloudflare WARP، بە WireGuard لە بۆشایی بەکارهێنەردا (userspace) یان MASQUE (HTTP/3).**

LightWarp ژمارەی N ئەکاونتی بێبەرامبەر (یان WARP+) ی Cloudflare WARP دەگۆڕێت بۆ N پرۆکسی SOCKS5/HTTP. هەر پرۆکسییەک لە تونێلی WARP ی خۆیەوە دەردەچێت. پۆرتێکی خولاوەش (rotating) هەیە کە پەیوەندییەکان بەسەر هەموو تونێلە تەندروستەکاندا دابەش دەکات. هەموو تونێلەکان لەناو **یەک باینەری بچووک و ستاتیکی Go** دا کار دەکەن. پێویستی بە root، `/dev/net/tun`، WireGuard ی کێرنێڵ، network namespace یان Docker نییە (تەنها شێوازی VPN ی ئەپەکە کارتی TUN بەکاردێنێت). تونێلەکان بە WireGuard کار دەکەن، یان بە **MASQUE**، پرۆتۆکۆڵی HTTP/3 ی کڵاینتی فەرمی کە لەسەر UDP 443 وەک HTTPS ی ئاسایی دەردەکەوێت و لەو شوێنانەی WireGuard داخراوە بەکەڵک دێت.

هەر ئەکاونتێکی WARP پۆرتی تایبەتی خۆی هەیە، بە شێوەی بنەڕەتی هەموو شتێک تەنها لەسەر 127.0.0.1 گوێ دەگرێت، و دامەزرێنەرێکی یەک‌هێڵی وەک خزمەتگوزاری systemd لەگەڵ فەرمانەکانی `status` و `test` و `export` ڕێکی دەخات. لە جیاتی یەک پرۆسە بۆ هەر پرۆکسییەک، هەموو تونێلەکان لە یەک پرۆسەدا کار دەکەن کە بۆ کەمترین بەکارهێنانی RAM ڕێکخراوە.

## بەکارهێنانی RAM

ئەم ژمارانە بە خودی باینەرییەکە و بەرامبەر سێرڤەرێکی ساختەی WARP لەسەر هەمان سیستەم (`tools/fakewarp`، و `-masque` بۆ سێرڤەری MASQUE) لەسەر Linux amd64 پێوراون. «لەژێر بار» واتە چوار داگرتنی هاوکاتی ٢ مێگابایتی بۆ هەر تونێلێک.

<div dir="ltr">

| تونێل | گواستنەوە | RSS لە کاتی بێکاری | زۆرترین RSS لەژێر بار | بیرگەی anon لە کاتی بێکاری |
|------:|------|------:|------:|------:|
| 1  | WireGuard | 17 MB | 19 MB | 3.4 MB |
| 12 | WireGuard | 21 MB | 40 MB | 7.1 MB |
| 50 | WireGuard | 30 MB | 95 MB | 16 MB  |
| 1  | MASQUE    | 18 MB | 20 MB | 3.4 MB |
| 12 | MASQUE    | 23 MB | 34 MB | 7.6 MB |
| 50 | MASQUE    | 32 MB | 92 MB | 17 MB  |

</div>

نزیکەی ١٣ مێگابایت لەو RSS ە پەڕەکانی کۆدی خودی باینەرییەکەن. ئەم پەڕانە پشتیان بە فایل بەستووە، هاوبەشن و تەنها جارێک حیساب دەکرێن، بۆیە هەر تونێلێکی بێکاری زیادە تەنها نزیکەی **٠٫٣ مێگابایت** تێدەچێت. دوای تەقینەوەیەکی ترافیک، پاککەرەوەی بیرگە بیرگەی ئازادکراو دەگەڕێنێتەوە بۆ سیستەم، و لەگەڵ داخرانی پەیوەندییەکان RSS بەرەو ئاستی بێکاری دەگەڕێتەوە. ئەم ژمارانە لەسەر ئامێرێکی مەجازیی ٢ ناوکی وەرگیراون. `tunnel.workers` (بنەڕەت ٢) ژمارەی goroutine ەکانی شفرەکردنی هەر تونێلێک سنووردار دەکات، بۆیە لەسەر سێرڤەرە فرە-ناوکەکانیش تێچووی هەر تونێلێک وەک خۆی دەمێنێتەوە.

بۆچی ئەوەندە سووکە:

* **یەک پرۆسە.** یەک runtime، یەک نەخشەی باینەری و یەک API، هەر ژمارەیەک تونێل هەبێت.
* **bind ی UDP بە batch ی یەک.** bind ی بنەڕەتی wireguard-go بۆ هەر سۆکێتێک پێشوەختە ١٢٨ بافەری ٦٤ کیلۆبایتی دادەنێت. bind ی خودی LightWarp تەنها یەکێک ڕادەگرێت.
* **نەگۆڕەکانی کەم‌بیرگە بۆ wireguard-go**، هەمان بیرۆکەی وەشانی iOS ی WireGuard: بافەری ٢ کیلۆبایتی لە جیاتی ٦٤ کیلۆبایتی، و بۆ هەر تونێلێک زۆرترین ٢٥٦ بافەر. وردەکاری لە [`third_party/wireguard-go/LIGHTWARP.md`](third_party/wireguard-go/LIGHTWARP.md) دایە.
* **ستاکی gVisor ی ڕێکخراو.** بافەرەکانی TCP لە ١٢٨ کیلۆبایتەوە دەست پێدەکەن و بە خۆکاری تا سنووری `tcp_buffer_max` گەورە دەبن. بافەرەکانی ١٦ کیلۆبایتی relay ـیش لە pool ێکەوە دووبارە بەکاردەهێنرێنەوە.
* **ڕێکخستنی GC و پاککەرەوەیەکی بیرگە** کە دوای تەقینەوەی ترافیک، بیرگەی ئازادکراو دەگەڕێنێتەوە بۆ سیستەمی کارپێکردن (`gc_percent`، `memory_trim` و `memory_limit`).

## خێرایی و CPU: بەراوردی WireGuard و MASQUE

ئەم ژمارانە بە [`tools/bench`](tools/bench) و بەرامبەر سێرڤەرە ساختەکانی WARP لەسەر هەمان سیستەم پێوراون: ٤ تونێل، و ترافیک لە ڕێگەی پۆرتی SOCKS5 ی هەر تونێلێکەوە. LightWarp لەسەر یەک ناوکی ئامێرێکی مەجازیی ٢ ناوکی (Intel Xeon ی ٢٫١ گیگاهێرتز، Linux amd64) چەسپێنراوە، و سێرڤەرە ساختەکە و کڵاینتەکە ناوکەکەی تر بەکاردەهێنن. هەر تاقیکردنەوەیەک ٥١٢ مێگابایت دەگوازێتەوە (تاقیکردنەوەی هاوتەریب ١٦ × ١٢٨ مێگابایت). خشتەکە ناوەندی (median) ی ٤ جار بۆ هەر جۆرێکی گواستنەوە نیشان دەدات؛ جارەکان بە نۆرە کراون تا گۆڕانی خێرایی ئامێرە مەجازییەکە بە یەکسانی کار لە هەردووکیان بکات، و هەر جارێکی تاک زۆرترین ١٧٪ لە ناوەندەکە جیاواز بوو.

<div dir="ltr">

| | WireGuard | MASQUE |
|---|---:|---:|
| داگرتن، ١ پەیوەندی | 835 Mbit/s | 444 Mbit/s |
| بارکردن (upload)، ١ پەیوەندی | 750 Mbit/s | 357 Mbit/s |
| داگرتن، ٤ تونێل × ٤ پەیوەندی | 836 Mbit/s | 567 Mbit/s |
| کاتی CPU بۆ هەر GiB، داگرتن | 8.3 s | 15.4 s |
| کاتی CPU بۆ هەر GiB، بارکردن | 10.6 s | 20.0 s |
| کاتی CPU بۆ هەر GiB، داگرتنی ٤ × ٤ | 9.0 s | 13.5 s |
| CPU لە داگرتنی بەردەوامی ١٠٠ مێگابیت لە چرکەیەکدا | 12 % | 21 % |
| زۆرترین RSS لە ماوەی تاقیکردنەوەکاندا | 32 MB | 35 MB |
| CPU لە کاتی بێکاری | 0.02 % | 0.00 % |
| RSS لە کاتی بێکاری | 17.7 MB | 19.2 MB |

</div>

ژمارەکانی CPU هی خودی LightWarp ن، بە ڕێژەی سەدی لە یەک ناوک.

* **WireGuard خێراترە و CPU ی کەمتری دەوێت.** MASQUE بۆ هەر بایتێک ١٫٥ تا ١٫٩ هێندە CPU بەکاردەهێنێت. QUIC لە بۆشایی بەکارهێنەردا بۆ هەر پاکەتێک کاری زیاتر لە WireGuard دەکات (پشتڕاستکردنەوەی گەیشتن، دۆزینەوەی پاکەتی ونبوو، ڕێکخستنی ڕیتمی ناردن و کۆپییەکی زیادەی هەر datagram ێک)، و کۆنترۆڵی قەرەباڵغییەکەی لەسەر TCP ی ناو تونێلەکە کار دەکات.
* **تونێلە بێکارەکان نزیکەی هیچ CPU یەک بەکارناهێنن**، و RAM ی کاتی بێکاری لە هەردوو جۆری گواستنەوەدا نزیکەی وەک یەکە. لەژێر بار، زۆربەی RSS ئەو داتایەیە کە چاوەڕێی لایەنە خاوترەکە دەکات، کە لێرەدا کڵاینتەکەیە (بۆ هەر پەیوەندییەک زۆرترین `tcp_buffer_max`)، و دوای کۆتایی گواستنەوەکە دادەبەزێتەوە.
* کاتی CPU بۆ هەر GiB تێچووی خودی LightWarp ە: یەک ناوکی بە تەواوی سەرقاڵ بەسە بۆ نزیکەی ١٠٤٠ مێگابیت لە چرکەیەکدا داگرتن بە WireGuard یان ٥٦٠ مێگابیت بە MASQUE. خێراییەکانی خشتەکە لەوە کەمترن، چونکە ناوکەکەی LightWarp هەمیشە خاڵی تەنگەبەر (bottleneck) نەبوو: لە تاقیکردنەوەکانی داگرتندا ناوکەکەی تر (سێرڤەرە ساختەکە و کڵاینتەکە) لانیکەم هێندە سەرقاڵ بوو.
* لەسەر ئینتەرنێت، زۆربەی جار پەیوەندییەکەی خۆت و Cloudflare خێرایی دیاری دەکەن. لە هەر شوێنێک WireGuard کار دەکات بەکاری بهێنە، و MASQUE بۆ ئەو شوێنانە دابنێ کە UDP یان WireGuard تێیدا داخراوە یان خاو کراوە.

بۆ جێبەجێکردنی ئەم بەنچمارکە (لینوکس لەگەڵ `taskset` و لانیکەم ٢ ناوک):

<div dir="ltr">

```bash
go build -o /tmp/lightwarp ./cmd/lightwarp
go run ./tools/bench -bin /tmp/lightwarp -transports wireguard,masque,masque,wireguard -rounds 2
```

</div>

### بافەرەکانی UDP

بافەری بنەڕەتیی UDP لە کێرنێڵدا (نزیکەی ٢٠٨ کیلۆبایت) کاتێک چەند پەیوەندییەکی TCP پێکەوە پاکەتی یەک لە دوای یەک بە یەک تونێلدا دەنێرن پڕ دەبێت، و هەر پاکەتێک فڕێ بدرێت TCP خاو دەکاتەوە. LightWarp داوای بافەری ٢ مێگابایتی دەکات. بەبێ root، لینوکس ئەم بڕە بە `net.core.rmem_max` و `wmem_max` سنووردار دەکات؛ بۆیە دامەزرێنەر هەردووکیان دەگەیەنێتە ٤ مێگابایت (`--no-sysctl` ئەمە ناکات) و `lightwarp doctor` ئەگەر کەمتر بن ئاگادارت دەکاتەوە. لەگەڵ Docker یان دامەزراندنی دەستی، ئەم فەرمانە لەسەر خودی سێرڤەرەکە (host) جێبەجێ بکە:

<div dir="ltr">

```bash
sudo sysctl -w net.core.rmem_max=4194304 net.core.wmem_max=4194304
```

</div>

لەگەڵ ٥٠ تونێلی WireGuard و ٤ داگرتنی هاوتەریبی ٢ مێگابایتی لەسەر هەر یەکێکیان، بە بافەری بنەڕەتی نزیکەی ١٣٬٧٠٠ پاکەت فڕێ درا و داگرتنەکان ٣٣ چرکەیان خایاند؛ بە بافەری ٢ مێگابایتی هیچ پاکەتێک فڕێ نەدرا و ١١ چرکەیان خایاند.

## تایبەتمەندییەکان

* N تونێلی WARP بۆ N پۆرتی SOCKS5 (`40001…`)، پۆرتی HTTP ی ئارەزوومەندانە بۆ هەر تونێلێک، و **پۆرتی خولاوەی SOCKS5 (`40000`) و HTTP (`41000`)**. ستراتیژییەکان: `round_robin`، `random`، `least_conn` و `sticky` (هەمان IP ی کڵاینت هەمیشە دەچێتە هەمان تونێل).
* SOCKS5 بە `CONNECT` و **`UDP ASSOCIATE`**، و HTTP بە `CONNECT` و داواکاری ئاسایی و keep-alive. ناسینەوە بە ناوی بەکارهێنەر و وشەی نهێنی ئارەزوومەندانەیە. DNS لەناو تونێلەکەدا چارەسەر دەکرێت (`socks5h`).
* **تۆمارکردنی خۆکاری ئەکاونت** بە پەنجەمۆری TLS ی ئەپی ئەندرۆید. سنووری نزیکەی ٦ تۆمارکردنی یەک لە دوای یەکی کلاودفلێر ڕەچاو دەکرێت (چاوەڕوانی دوای HTTP 429). دەتوانێت لە ڕێگەی تونێلێکی کارا تۆمار بکات و کلیلی WARP+ ـیش جێبەجێ دەکات.
* **هاوردەکردن (import)** ی فایلی `.conf` ی WireGuard (دەرهاویشتەی wgcf، warp-plus و Hiddify، لەگەڵ هێڵی `Reserved =`)، فایلی `wgcf-account.toml`، فایلی `config.json` ی کڵاینتێکی MASQUE یان `accounts.json` ی LightWarp ێکی تر (تۆمارە تێکچووەکان پشتگوێ دەخرێن و ڕاپۆرت دەکرێن).
* **پشکنینی تەندروستی** بە `/cdn-cgi/trace` کە IP ی دەرچوون، داتاسێنتەر، وڵات و دواکەوتن تۆمار دەکات. تونێلی تێکچوو سەرەتا لە خولانەوە دەردەهێنرێت، پاشان endpoint ەکەی لە شوێنی خۆیدا دەگۆڕدرێت، و لە کۆتاییدا ئەکاونتە بێبەرامبەرەکەی جێگۆڕکێ دەکرێت. ئەکاونتە هاوردەکراوەکان و WARP+ هەرگیز بە خۆکاری فڕێ نادرێن.
* **دوو جۆر گواستنەوە**: WireGuard (بنەڕەت) یان **MASQUE** (`tunnel.transport: masque`): پاکەتەکانی IP لەناو datagram ەکانی HTTP/3 لەسەر QUIC بۆ UDP 443، وەک دۆخە نوێیەکەی کڵاینتی فەرمی. ئەکاونتەکان بە خۆکاری بۆی تۆمار (enroll) دەکرێن.
* **Failover لەسەر پۆرتە خولاوەکان**: ئەگەر تونێلی هەڵبژێردراو مردوو بێت، پەیوەندییەکە لەسەر تونێلێکی تر دووبارە تاقی دەکرێتەوە، و هەڵە یەک لە دوای یەکەکان لە جیاتی چاوەڕوانی خولی داهاتوو، دەستبەجێ پشکنینی تەندروستی دەست پێدەکەن.
* **سەلامەت بە شێوەی بنەڕەتی**: پرۆکسیی کراوەی بێ وشەی نهێنی دەست پێناکات، ژمارەی پەیوەندیی هەر کڵاینتێک سنووردارە، دوای چەند وشەی نهێنیی هەڵە IP قەدەغە (ban) دەکرێت، قەبارەی سەردێڕی HTTP سنووردارە، و کێشەی یەک کڵاینت هەرگیز تونێلەکانی تر لە کار ناخات. بەشی [ئاسایش](#ئاسایش) ببینە.
* **سنوورەکان**: پەیوەندییە بێکارەکان، نیوە-داخراوەکانیش، دوای `proxy.idle_timeout` (١٠ خولەک) دادەخرێن، `proxy.max_conns` (٤٠٩٦) سنووری کڵاینتە هاوکاتەکانە و `proxy.max_conns_per_ip` (٢٥٦) سنووری یەک ناونیشانی گشتی.
* **Reload بەبێ دووبارە دەستپێکردنەوە**: `systemctl reload lightwarp`، `kill -HUP` یان `lightwarp reload` گۆڕانکارییەکانی فایلی ڕێکخستن لە شوێنی خۆیدا جێبەجێ دەکات.
* **`lightwarp doctor`** کاتژمێر، DNS (لەگەڵ وەڵامە ساختەکان)، UDP/WireGuard، QUIC/MASQUE، سنووری بافەرەکانی UDP، API ی WARP و خزمەتگوزارییە کاراکە دەپشکنێت و دەڵێت چی بگۆڕیت.
* **IP ی دەرچوونی تاک** (`unique_ip.enabled`، بە شێوەی بنەڕەتی کوژاوە): ئەگەر دوو تونێلی تەندروست هەمان IP ی دەرچوونیان هەبێت، ئەو تونێلەی زووتر ئەو IP ـەی وەرگرتووە دەیهێڵێتەوە و ئەوی تر دەگۆڕدرێت: سەرەتا بە endpoint ێکی نوێ، و بۆ ئەکاونتە بێبەرامبەرەکان دواتر بە ئەکاونتێکی یەدەگ یان تازە تۆمارکراو. ئەکاونتە کۆنەکە هێشتا کار دەکات و وەک یەدەگ دەپارێزرێت، و بۆ ئەم کارە لە هەموو پوولەکەدا زۆرترین `unique_ip.new_accounts_per_hour` (٢) ئەکاونت لە کاتژمێرێکدا تۆمار دەکرێت. دوای `unique_ip.attempts` (٤) جار گۆڕین، تونێلەکە IP ە دووبارەکە دەهێڵێتەوە و دوای ٣٠ خولەک، پاشان ١ کاتژمێر، ٢ کاتژمێر... تا ١٢ کاتژمێر دووبارە هەوڵ دەداتەوە. WARP زۆرجار IPv4 ی دەرچوون لە نێوان ئەکاونتەکاندا هاوبەش دەکات، بۆیە ئەمە گەرەنتی نییە. بەراوردەکە لەسەر هەمان جۆری ناونیشان دەکرێت کە پشکنینی تەندروستی بەکاری دەهێنێت (IPv4، یان IPv6 لەگەڵ `ip_preference: ipv6`). `lightwarp status` دووبارەکان بە `(dup)` نیشان دەدات.
* **پشکنەری endpoint** کە handshake ێکی ڕاستەقینەی WireGuard بۆ IP و پۆرتی هەڕەمەکی لە مەودای WARP دەنێرێت و ئەنجامەکان بەپێی RTT ڕیز دەکات. دەتوانێت لە کاتی دەستپێکردنیشدا بە خۆکاری کار بکات (`scan_on_start`).
* **هەڵبژاردنەکانی دژە DPI**: بایتەکانی `reserved` ی کلاودفلێر، پاکەتی «noise» ی ئارەزوومەندانە پێش هەر handshake ێک، و endpoint و پۆرتی دڵخواز.
* هەڵبژاردنی IPv4 یان IPv6 لەناو تونێلدا (`ip_preference: ipv6` بۆ دەرچوون بە IPv6 ی WARP). لەسەر سێرڤەرە تەنها-IPv6 ەکان، endpoint ە IPv6 ەکانی WARP بە خۆکاری بەکاردەهێنرێن.
* REST API، مەتریکی Prometheus لەسەر `/metrics` و فەرمانەکانی `status`، `test`، `export`، `rotate`، `replace`، `reload` و `doctor`.
* باینەری ستاتیک بۆ لینوکس (amd64، arm64، armv6/7، 386، mips/mipsle softfloat بۆ OpenWrt، mips64، riscv64 و loong64)، ئەندرۆید/Termux، macOS، ویندۆز و FreeBSD، لەگەڵ وێنەی Docker ی فرە-ئارکیتێکچەر.

## ئەپ

ئەپی LightWarp بۆ **ئەندرۆید، ویندۆز، ماک و لینوکس** هەمان بزوێنەر لە پشت یەک دوگمەی «پەیوەندی» دادەنێت. لە [بڵاوکراوەکانی ئەپ](https://github.com/iprodev/LightWarp/releases?q=app-v&expanded=true) دایبەزێنە (تاگەکانی `app-v…`؛ بزوێنەرەکە بڵاوکراوەکانی `v…` ی خۆی هەیە).

«پەیوەندی» سێ شێوازی هەیە:

* **هەموو ئامێرەکە (VPN)**، شێوازی بنەڕەتی. لە ئەندرۆید VPN ـێکە: هەموو بەرنامەکان و DNS بە تونێلەکانی WARP دا تێدەپەڕن، و لە ئەندرۆیدی ١٣ و سەرووتر تۆڕی ناوخۆیی ڕاستەوخۆ دەمێنێتەوە. لە ویندۆز، ماک و لینوکس بزوێنەرەکە کارتێکی تۆڕی TUN دروست دەکات (لە ویندۆز Wintun) و ڕێڕەوی بنەڕەتی وەردەگرێت؛ بۆیە کاتی پەیوەستبوون ڕێگەپێدانی بەڕێوەبەر داوا دەکات: UAC، پەنجەرەی وشەی نهێنیی ماک یان `pkexec`. هاتووچۆی خودی LightWarp بۆ Cloudflare لەسەر کارتی تۆڕی ڕاستەقینە دەمێنێتەوە و LAN کار دەکات. DNS بە تونێلەکاندا دەچێت بۆ 1.1.1.1 (لە لینوکس بە `resolvectl`). ئەگەر ئەپەکە دابخرێت یان تێکبچێت، بزوێنەرەکە خۆی دەوەستێت و ڕێڕەوەکان و گۆڕانکارییەکانی DNS دەگەڕێنێتەوە.
* **پرۆکسیی سیستەم** (دێسکتۆپ): پرۆکسیی سیستەم دەخاتە سەر پۆرتی خولاوەی HTTP و لە کاتی پچڕاندندا ڕێکخستنە پێشووەکان دەگەڕێنێتەوە. پێویستی بە ڕێگەپێدانی بەڕێوەبەر نییە و ئەو وێبگەڕ و بەرنامانە دەگرێتەوە کە پرۆکسیی سیستەم بەکاردێنن (ویندۆز، ماک، GNOME).
* **تەنها پرۆکسی**: تەنها پۆرتەکانی SOCKS5/HTTP دەکاتەوە و هیچی تر ناگۆڕێت.

تونێلەکان (پشکنین، endpoint ی نوێ، ئەکاونتی نوێ)، ئەکاونتەکان (تۆمارکردن، هێنانی فایل، کلیلی WARP+)، ڕێکخستنەکان، `doctor` و لۆگەکانیش لە ئەپەکەدان. زمانەکان: English، فارسی، کوردی، 中文 و Русский. دوگمەکە کاتێک «پەیوەستە» پیشان دەدات کە لانیکەم یەک تونێل کار بکات.

**بەڕێوەبردنی سێرڤەر لە مۆبایلەوە.** سێرڤەرەکە بە `--app` دابمەزرێنە:

<div dir="ltr">

```bash
curl -fsSL https://raw.githubusercontent.com/iprodev/LightWarp/main/install.sh | sudo bash -s -- --app
```

</div>

ئەمە API ی بەڕێوەبردن لەسەر پۆرتی TCP 9090 دەکاتەوە (بە `--app-port N` دەگۆڕدرێت) لەگەڵ HTTPS، بڕوانامەیەکی self-signed و تۆکنێکی هەڕەمەکی، و بەستەرێک چاپ دەکات (`lightwarp://HOST:9090?token=…&tls=1&fp=…`). لە ئەپەکەدا، لیستی سێرڤەر لە سەرەوەی پەڕەکە بکەرەوە، «زیادکردنی سێرڤەر» هەڵبژێرە و بەستەرەکە بلکێنە. ئەپەکە تەنها متمانە بەو بڕوانامەیە دەکات کە پەنجەمۆرەکەی لە بەستەرەکەدایە. بەستەرەکە بە نهێنی بهێڵەرەوە، چونکە کۆنترۆڵی تەواوی سێرڤەرەکە دەدات. پۆرتەکە لە فایەروۆڵدا بکەرەوە (`ufw allow 9090/tcp`). `sudo lightwarp link` بەستەرەکە دووبارە چاپ دەکاتەوە.

دروستکردنی ئەپ: `app/tool/build_engine.sh android|linux|windows|macos` و پاشان `flutter build …` لە بوخچەی `app/` (Flutter 3.50). [`app/README.md`](app/README.md) ببینە.

## دامەزراندن

### سێرڤەری لینوکس (systemd)

<div dir="ltr">

```bash
curl -fsSL https://raw.githubusercontent.com/iprodev/LightWarp/main/install.sh | sudo bash
```

</div>

هەڵبژاردنەکان: `--count 12`، `--listen 0.0.0.0`، `--user U --pass P`، `--open`، `--port 40001`، `--version v0.3.0`، `--no-sysctl`، `--app [--app-port N]` (بەشی «ئەپ» ببینە) و `--uninstall [--purge]`. خزمەتگوزارییەکە بە بەکارهێنەری بێ‌دەسەڵاتی `lightwarp` و لەگەڵ سنووردارکردنەکانی ئاسایشی systemd کار دەکات. ڕێکخستنەکان لە `/etc/lightwarp/config.yaml` و ئەکاونتەکان لە `/var/lib/lightwarp` پاشەکەوت دەکرێن.

بە `--listen 0.0.0.0` و بەبێ `--user/--pass`، دامەزرێنەر وشەیەکی نهێنی دروست دەکات و نیشانی دەدات (`--open` ئەمە ناکات، بۆ ئەو پۆرتانەی فایەروۆڵ دەیانپارێزێت). لە کاتی نوێکردنەوەدا، سەرەتا ڕێکخستنی ئێستا بە وەشانە نوێیەکە دەپشکنێت و ئەگەر وەشانە نوێیەکە پێی دەست پێنەکات، بەبێ هیچ گۆڕانکارییەک دەوەستێت. دامەزرێنەر سنووری بافەرەکانی UDP ی کێرنێڵیش دەگەیەنێتە ٤ مێگابایت (بەشی «بافەرەکانی UDP» ببینە؛ `--no-sysctl` ئەمە ناکات).

فەرمانەکانی ئەکاونت (`sudo lightwarp register`، `import`، `license` و `remove`) کاتێک خزمەتگوزارییەکە کار دەکات سەلامەتن: فایلی ئەکاونتەکان لە کاتی گۆڕانکاریدا قفڵ دەکرێت و خاوەنەکەی دەپارێزرێت، و خزمەتگوزارییەکە ئەکاونتە نوێیەکان وەک یەدەگ وەردەگرێت.

### Docker

<div dir="ltr">

```bash
docker run -d --name lightwarp --restart unless-stopped \
  -v lightwarp-data:/data \
  -p 127.0.0.1:40000-40004:40000-40004 -p 127.0.0.1:41000:41000 -p 127.0.0.1:9090:9090 \
  ghcr.io/iprodev/lightwarp:latest
```

</div>

یان [`docker-compose.yml`](docker-compose.yml) بەکاربهێنە.

وێنەکە `HEALTHCHECK` ێکی ناوخۆیی هەیە (`lightwarp status -q`)، بۆیە کاتێک تونێلێک تێکدەچێت، `docker ps` کۆنتەینەرەکە بە unhealthy نیشان دەدات.

ڕێکخستنی کۆنتەینەرەکە `allow_open_proxy: true` ی تێدایە: لەناو کۆنتەینەردا پۆرتەکان تەنها لەو شوێنە بەردەستن کە publish یان دەکەیت، و نموونەکان لەسەر 127.0.0.1 publish دەکەن. ئەگەر لەسەر ناونیشانێکی گشتی publish دەکەیت، ڕێکخستنێک لەگەڵ `auth.username`/`auth.password` و `api.token` mount بکە. فەرمانی `docker kill -s HUP lightwarp` ڕێکخستنەکە reload دەکات. بۆ خێرایی تەواو، سنووری بافەرەکانی UDP لەسەر خودی سێرڤەرەکە (host) بەرز بکەرەوە (بەشی «بافەرەکانی UDP» ببینە).

### باینەری تاک و ئەندرۆید/Termux

باینەرییەکە لە [Releases](https://github.com/iprodev/LightWarp/releases) دابگرە و پاشان:

<div dir="ltr">

```bash
chmod +x lightwarp-linux-amd64
./lightwarp-linux-amd64 run -n 4       # data goes to ./data
```

</div>

لە Termux فایلی `lightwarp-android-arm64` بە هەمان شێوە کار پێبکە. root پێویست نییە.

## بەکارهێنانی پرۆکسییەکان

<div dir="ltr">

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

</div>

ئەگەر IP ی دەرچوونی جێگیرت دەوێت (session affinity)، پۆرتی تایبەتی هەر تونێلێک بەکاربهێنە. بۆ دابەشکردنی بار، پۆرتی خولاوە گونجاوە.

## فەرمانەکان

<div dir="ltr">

```
lightwarp run [-c config.yaml] [-n N]    start the pool
lightwarp status [-q] [--min-healthy N] tunnels, exit IPs, latency, traffic, RAM
lightwarp test [-q] [--min-healthy N]   health-check every tunnel now
lightwarp export [list|json] [--host IP] proxy URLs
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

</div>

## ڕێکخستن

هەموو کلیلەکان ئارەزوومەندانەن. `lightwarp config` هەموویان لەگەڵ بەهای بنەڕەتی و ڕوونکردنەوە چاپ دەکات؛ سەیری [`config.example.yaml`](config.example.yaml) ـیش بکە. ئەو کلیلانەی زیاتر دەگۆڕدرێن:

<div dir="ltr">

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
memory_limit: 64MiB          # RAM cap for small VPSes/routers
```

</div>

## Reload بەبێ دووبارە دەستپێکردنەوە

فایلی ڕێکخستن دەستکاری بکە، پاشان یەکێک لەمانە جێبەجێ بکە:

<div dir="ltr">

```bash
sudo systemctl reload lightwarp      # systemd (sends SIGHUP)
kill -HUP $(pidof lightwarp)         # anywhere
lightwarp reload                     # through the API, also on Windows
```

</div>

ناوی بەکارهێنەر و وشەی نهێنی، سنوورەکان، قەدەغەکردنەکان، ستراتیژیی پوول، ڕێکخستنەکانی health، `unique_ip`، `warp` و بیرگە، `log_level` و `api.token` دەستبەجێ بۆ پەیوەندییە نوێیەکان جێبەجێ دەبن. گۆڕینی ڕێکخستنەکانی `tunnel` (جۆری گواستنەوە، MTU، DNS، endpoint ەکان...) تونێلەکان یەک لە دوای یەک لە نوێوە دروست دەکاتەوە تا پوولەکە لەو ماوەیەدا کار بکات. `data_dir`، `count`، ناونیشان و پۆرتەکانی listen و `api.listen` پێویستیان بە دووبارە دەستپێکردنەوە هەیە؛ reload ئەمە ڕادەگەیەنێت و بەهای ئێستایان دەپارێزێت. فایلێک کە هەڵەی تێدایە، یان پرۆکسی بەبێ وشەی نهێنی کراوە دەهێڵێتەوە، ڕەت دەکرێتەوە و هیچ ناگۆڕێت.

## MASQUE (HTTP/3)

<div dir="ltr">

```yaml
tunnel:
  transport: masque
```

</div>

MASQUE پاکەتەکانی IP ی تونێل لەناو datagram ەکانی HTTP/3 (CONNECT-IP، RFC 9484) لەسەر QUIC دەنێرێت؛ هەمان پرۆتۆکۆڵ کە کڵاینتی فەرمیی WARP جگە لە WireGuard هەیەتی. لەسەر تۆڕ وەک هەر پەیوەندییەکی HTTP/3 ی تر بۆ UDP 443 دەردەکەوێت، و لەو تۆڕانەی WireGuard دادەخەن یان خاوی دەکەن یارمەتی دەدات.

* ئەو ئەکاونتانەی LightWarp تۆماری کردوون (یان لەگەڵ تۆکنی API هاوردە کراون) بە خۆکاری بۆ MASQUE تۆمار دەکرێن: کلیلێکی نوێی ECDSA بۆ API ی WARP دەنێردرێت و لە `accounts.json` پاشەکەوت دەکرێت. کلاودفلێر بۆ هەر ئامێرێک تەنها یەک کلیل ڕادەگرێت، بۆیە گەڕانەوە بۆ `wireguard` کلیلی WireGuard دووبارە تۆمار دەکاتەوە. ئەکاونتەکانی فایلی `.conf` ی WireGuard تۆکنیان نییە و لەسەر WireGuard دەمێننەوە.
* endpoint ەکان: ئەو ناونیشانەی API دەیگەڕێنێتەوە (`162.159.198.1` و بۆ IPv6 `2606:4700:103::1`) لەسەر UDP 443، پاشان پۆرتەکانی 500، 1701، 4500، 4443، 8443 و 8095. بە `tunnel.masque.endpoints` دەتوانیت بیانگۆڕیت. خولانەوە و چاککردنەوە وەک WireGuard کار دەکەن و پەیوەندیی QUIC ی پچڕاو خۆی دووبارە دەبەسترێتەوە.
* بڕوانامەی TLS ی سێرڤەر بە کلیلەکەی API پین (pin) دەکرێت.
* پشکنەرەکە و `scan_on_start` تایبەتن بە WireGuard؛ `lightwarp doctor` نیشان دەدات ئایا QUIC لە تۆڕەکەتەوە دەگاتە سێرڤەری MASQUE یان نا.
* بەکارهێنانی RAM نزیکەی وەک WireGuard ە، بەڵام MASQUE بۆ هەر بایتێک ١٫٥ تا ١٫٩ هێندە CPU ی دەوێت (بەشی «خێرایی و CPU» ببینە). باینەرییەکە بەهۆی کتێبخانەی QUIC نزیکەی ١٫٧ مێگابایت گەورەتر بووە.

## ئاسایش

* **پرۆکسیی کراوەی بێ‌ئاگا قەدەغەیە.** ئەگەر پۆرتێکی پرۆکسی (`listen`، `pool.socks`، `pool.http`) بەبێ `auth`، یان API (`api.listen`) بەبێ `api.token`، لە سیستەمەکانی ترەوە بەردەست بێت، LightWarp دەست پێناکات. لەسەر 127.0.0.1 گوێ بگرە، وشەی نهێنی دابنێ، یان تەنها بۆ ئەو پۆرتانەی فایەروۆڵ دەیانپارێزێت `allow_open_proxy: true` چالاک بکە. `lightwarp config check` ئەمە پێش دووبارە دەستپێکردنەوە پێت دەڵێت.
* **سنووری هەر کڵاینتێک.** یەک ناونیشانی گشتی (کڵاینتی IPv6 بۆ هەر /64 ێک حیساب دەکرێت) زۆرترین `proxy.max_conns_per_ip` پەیوەندیی هەیە، بۆیە ناتوانێت بە handshake ی نیوەچڵ هەموو `proxy.max_conns` پڕ بکاتەوە.
* **قەدەغەکردن دوای وشەی نهێنیی هەڵە.** دوای `auth.max_failures` (١٠) وشەی نهێنیی هەڵەی یەک لە دوای یەک، ئەو ناونیشانە بۆ ماوەی `auth.ban_time` (١٠ خولەک) ڕەت دەکرێتەوە؛ هەمان شت بۆ تۆکنی هەڵەی API ـیش. داواکاری بەبێ وشەی نهێنی (یەکەم داواکاریی ئاسایی HTTP) حیساب ناکرێت.
* ناونیشانەکانی loopback، تایبەت (RFC 1918 و ULA)، link-local و CGNAT/Tailscale لە سنووری هەر ناونیشانێک و لە قەدەغەکردن بەخشراون: لە پشت publish ی پۆرتی Docker یان NAT، هەموو کڵاینتە ناوخۆییەکان یەک ناونیشانیان هەیە.
* سەردێڕی داواکاریی HTTP زۆرترین ٦٤ کیلۆبایتە (زیاتر لەوە وەڵامی 431 وەردەگرێت) و ئەمە پێش پشکنینی وشەی نهێنی دەکرێت؛ سەردێڕی وەڵامی سێرڤەری مەبەستیش زۆرترین ٢٥٦ کیلۆبایت.
* panic لە کاتی خزمەتکردنی کڵاینتێک یان لە کارێکی پشتەوەدا تۆمار دەکرێت و تەنها ئەو کڵاینت یان کارە کۆتایی پێدەهێنێت.
* تۆمارە تێکچووەکانی `accounts.json` (بۆ نموونە `null` یان کلیلی ناتەواو) لە جیاتی وەستاندنی خزمەتگوزارییەکە، بە ئاگادارکردنەوە پشتگوێ دەخرێن.

## تۆڕە فلتەرکراوەکان (بۆ نموونە ئێران)

1. فەرمانی `lightwarp doctor` جێبەجێ بکە. کاتژمێری هەڵە، وەڵامە ساختەکانی DNS (`10.10.34.x`)، تێپەڕبوون یان نەبوونی handshake ی WireGuard و QUIC، و بەردەستبوونی API ی WARP نیشان دەدات.
2. فەرمانی `lightwarp scan --top 10 -o endpoints.txt` جێبەجێ بکە. ئەگەر هیچ endpoint ێک وەڵامی نەدایەوە، `--noise 5` و/یان `-6` زیاد بکە.
3. ئەنجامەکان لەژێر `tunnel.endpoints` دابنێ، یان `tunnel.scan_on_start: true` چالاک بکە.
4. بەهای `tunnel.noise.count` لە نێوان ٥ تا ١٠ تاقی بکەرەوە.
5. ئەگەر WireGuard هێشتا داخراوە بەڵام QUIC کار دەکات، `tunnel.transport: masque` دابنێ.
6. ئەگەر API ی تۆمارکردن داخراوە، ئەو ئەکاونتانەی لە شوێنێکی تر دروستت کردوون بە `lightwarp import` هاوردە بکە. هەر کە یەک تونێل کار بکات، تۆمارکردنەکان و تۆمارکردنی کلیلی MASQUE بە خۆکاری لە ڕێگەی ئەو تونێلەوە دەکرێن.

## API

ناونیشانی `api.listen` بە شێوەی بنەڕەتی `127.0.0.1:9090` ە و تۆکنی `api.token` ئارەزوومەندانەیە.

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

بە `api.tls: true` ئەم API یە بە HTTPS و بڕوانامەیەکی self-signed کار دەکات (`api-cert.pem` لە بوخچەی داتادا)؛ `lightwarp link` پەنجەمۆرەکەی چاپ دەکات. فەرمانەکانی `status` و `test` و `export` ـیش بە هەمان شێوە متمانەی پێ دەکەن.

## چۆن کار دەکات

<div dir="ltr">

```
client ──SOCKS5/HTTP──► LightWarp (one process)
                         ├─ slot 1: gVisor TCP/IP ─► wireguard-go ─► batch-1 UDP ─► WARP edge ─► Internet
                         ├─ slot 2: gVisor TCP/IP ─► CONNECT-IP over HTTP/3 (QUIC, UDP 443) ─► WARP MASQUE edge
                         ├─ slot 3: …
                         └─ rotating port → picks a healthy slot per connection
```

</div>

هەر سلۆتێک ئەکاونتێک، ئامێرێکی WireGuard لە بۆشایی بەکارهێنەردا یان پەیوەندییەکی MASQUE، و ستاکێکی تۆڕی gVisor ی هەیە. پرۆکسییەکان ڕاستەوخۆ لەناو ئەو ستاکەدا پەیوەندی دەکەن، بۆیە پاکەتەکان هەرگیز ناگەنە خشتەی routing ی سیستەم.

## پشکنینی تەندروستی و کۆدی دەرچوون

`lightwarp status` و `lightwarp test` کاتێک هەموو تونێلەکان تەندروستن بە کۆدی **٠** دەردەچن، و ئەگەر تەنانەت یەکێکیش تەندروست نەبێت (یان API بەردەست نەبێت) بە کۆدی **١**. `test` سەرەتا هەموو تونێلەکان دەپشکنێت؛ `status` دوایین ئەنجامەکان بەکاردەهێنێت، بۆیە ئەوەندە سووکە کە دەکرێت هەر چەند چرکەیەک جارێک کار پێبکرێت.

<div dir="ltr">

```bash
lightwarp status -q                  # silent unless unhealthy: Docker, cron, monitoring
lightwarp status -q --min-healthy 8  # tolerate broken tunnels as long as 8 work
```

</div>

Docker کۆدی دەرچوونی ١ بە «unhealthy» دادەنێت (٢ پارێزراوە)، و ئەم فەرمانانە ڕێک ئەوە دەگەڕێننەوە. لە ڕێگەی HTTP ـیشەوە `GET /healthz?min=all` (یان `?min=8`) بە هەمان شێوە ٢٠٠ یان ٥٠٣ دەگەڕێنێتەوە.

## بڵاوکردنەوە و وەشانبەندی

ئەپەکە بڵاوکراوەی جیای خۆی هەیە (تاگەکانی `app-vX.Y.Z`، لە *Actions → App release*)، و هەر یەکێکیان لە هەمان commit ی بزوێنەرەکەی ناوی دروست دەکرێت. ئەوەی لەم بەشەدا ماوە دەربارەی بزوێنەرەکەیە.

وەشانەکان پەیڕەوی [وەشانبەندی واتایی](https://semver.org) دەکەن و بە شێوەی تاگی git ن (`v1.2.3`). هەر بڵاوکراوەیەک هەموو باینەرییەکان، فایلی `sha256sums.txt` و وێنەی Docker ی تێدایە. وێنەکە هەم بە ناوی تاگی git و هەم بەبێ `v` بڵاو دەکرێتەوە: `ghcr.io/iprodev/lightwarp:v1.2.3` و `:1.2.3`، لەگەڵ `:1.2` و `:latest`. (وەشانی v0.1.1 تەنها بە `:v0.1.1`، `:0.1` و `:latest` بڵاوکرایەوە.) ژمارەی وەشان لەناو باینەرییەکەدا تۆمار دەکرێت (`lightwarp version`).

* **لە وێبگەڕ یان مۆبایل:** بڕۆ بۆ *Actions → Release → Run workflow*. یەکێک لە `patch` (v0.1.0 → v0.1.1)، `minor` (→ v0.2.0) یان `major` (→ v1.0.0) هەڵبژێرە، یان وەشانی ورد وەک `v1.0.0-beta.1` بنووسە. workflow ەکە خۆی تاگەکە دروست دەکات، باینەرییەکان build دەکات و بڵاوکراوەکە بڵاو دەکاتەوە.
* **بە git:** `git tag v0.2.0 && git push origin v0.2.0`

وەشانە پاشگردارەکان (وەک `-beta.1`) وەک pre-release بڵاو دەکرێنەوە و تاگی `latest` ی Docker ناگۆڕن. دامەزرێنەر بە `--version vX.Y.Z` وەشانێکی دیاریکراو دادەمەزرێنێت. دوای یەکەم بڵاوکردنەوەی Docker، ئەگەر دەتەوێت کەسانی تر بەبێ چوونەژوورەوە وێنەکە وەربگرن، پاکێجی `lightwarp` لە بەشی *Packages* بکە بە گشتی (public).

## گەشەپێدان

<div dir="ltr">

```bash
make test                                   # unit + end-to-end tests (no Cloudflare needed)
go run ./tools/fakewarp -n 12 -dir /tmp/b   # local fake WARP edge + config (-masque: MASQUE edge)
go run ./cmd/lightwarp run -c /tmp/b/config.yaml
go build -o /tmp/lightwarp ./cmd/lightwarp
go run ./tools/bench -bin /tmp/lightwarp    # speed, CPU and RAM: WireGuard vs MASQUE
scripts/build-release.sh v0.1.0             # all release binaries into ./dist
```

</div>

## مۆڵەت و سوپاس

MIT © 2026 Hemin Chawroka Yekshava

ئەم پرۆژەیە [wireguard-go](https://git.zx2c4.com/wireguard-go) لەخۆ دەگرێت (MIT، لەگەڵ نەگۆڕە کەم‌بیرگەکان)، و netstack ی [gVisor](https://gvisor.dev) (Apache-2.0) و [uTLS](https://github.com/refraction-networking/utls) (BSD-3-Clause) بەکاردەهێنێت. بۆ MASQUE [quic-go](https://github.com/quic-go/quic-go) و [qpack](https://github.com/quic-go/qpack) (MIT) بەکاردەهێنێت. کڵاینتی API ی WARP لەسەر بنەمای جێبەجێکردنی [wgcf](https://github.com/ViRb3/wgcf) (MIT) نووسراوە، و وردەکارییەکانی پرۆتۆکۆڵی MASQUE ی کلاودفلێر پرۆژەی [usque](https://github.com/Diniboy1123/usque) (MIT) بەڵگەنامەی کردوون.

LightWarp هیچ پەیوەندییەکی بە Cloudflare ەوە نییە. WARP خزمەتگوزارییەکی Cloudflare ە؛ مەرجەکانی بەکارهێنانی ڕەچاو بکە.

</div>
