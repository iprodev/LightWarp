# LightWarp

**Сверхлёгкий пул SOCKS5/HTTP-прокси на Cloudflare WARP: WireGuard в пространстве пользователя или MASQUE (HTTP/3).**

[![CI](https://github.com/iprodev/LightWarp/actions/workflows/ci.yml/badge.svg)](https://github.com/iprodev/LightWarp/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/iprodev/LightWarp?sort=semver)](https://github.com/iprodev/LightWarp/releases/latest) [![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

[English](README.md) · [فارسی](README.fa.md) · [کوردی](README.ckb.md) · [中文](README.zh-CN.md) · **Русский**

LightWarp превращает N бесплатных (или WARP+) аккаунтов Cloudflare WARP в N
SOCKS5/HTTP-прокси: каждый выходит в интернет через собственный туннель WARP.
Есть и общий порт с ротацией, который распределяет подключения по всем рабочим
туннелям. Все туннели работают внутри **одного небольшого статического
бинарника на Go**. Не нужны ни root, ни `/dev/net/tun`, ни WireGuard в ядре, ни
сетевые пространства имён, ни Docker (TUN-устройство нужно только
необязательному режиму VPN в приложении). Туннели работают через WireGuard или
через **MASQUE** — HTTP/3-транспорт официального клиента, который на UDP 443
выглядит как обычный HTTPS и выручает там, где WireGuard заблокирован.

У каждого аккаунта WARP свой порт, по умолчанию всё слушает только 127.0.0.1,
а установщик в одну строку настраивает systemd-сервис с командами
`status`/`test`/`export`. Вместо отдельного процесса на каждый прокси все
туннели живут в одном процессе, настроенном на малое потребление памяти.

## Память

Измерено на настоящем бинарнике против локального фейкового сервера WARP
(`tools/fakewarp`, с `-masque` — сервер MASQUE), Linux amd64. Нагрузка — по 4
параллельные загрузки по 2 МиБ на каждый туннель одновременно.

| Туннели | Транспорт | RSS в простое | Пиковый RSS под нагрузкой | Анонимная память в простое |
|--------:|-----------|---------:|--------------------:|---------------------------:|
| 1       | WireGuard | 17 MB    | 19 MB               | 3.4 MB                     |
| 12      | WireGuard | 21 MB    | 40 MB               | 7.1 MB                     |
| 50      | WireGuard | 30 MB    | 95 MB               | 16 MB                      |
| 1       | MASQUE    | 18 MB    | 20 MB               | 3.4 MB                     |
| 12      | MASQUE    | 23 MB    | 34 MB               | 7.6 MB                     |
| 50      | MASQUE    | 32 MB    | 92 MB               | 17 MB                      |

Около 13 МБ этого RSS — страницы кода самого бинарника. Они отображены из
файла, разделяются между процессами и учитываются один раз, поэтому каждый
дополнительный туннель в простое стоит примерно **0,3 МБ**. После всплеска
трафика «уборщик памяти» возвращает освобождённую память ОС, и по мере
закрытия подключений RSS опускается к уровню простоя. Цифры получены на ВМ с
2 vCPU. `tunnel.workers` (по умолчанию 2) ограничивает число криптографических
горутин на туннель, так что на многоядерных серверах туннель стоит столько же.

Почему так мало:

* **Один процесс.** Один рантайм Go, одно отображение бинарника и один API при
  любом числе туннелей.
* **UDP-bind без пакетной обработки (batch = 1).** Стандартный bind wireguard-go
  заранее выделяет 128 буферов по 64 КиБ на каждый сокет. Собственный bind
  LightWarp держит один.
* **Константы wireguard-go для малой памяти** — та же идея, что в iOS-сборке
  WireGuard: буферы пакетов по 2 КиБ вместо 64 КиБ и не более 256 на туннель.
  Подробнее — в [`third_party/wireguard-go/LIGHTWARP.md`](third_party/wireguard-go/LIGHTWARP.md).
* **Настроенный стек gVisor.** TCP-буферы начинаются со 128 КиБ и сами растут
  до настраиваемого предела (`tcp_buffer_max`), а 16-КиБ буферы пересылки
  берутся из пула и переиспользуются.
* **Настройка GC и «уборщик памяти»**, который после всплесков трафика
  возвращает освобождённую память ОС (`gc_percent`, `memory_trim`,
  `memory_limit`).

## Скорость и CPU: WireGuard и MASQUE

Измерено с помощью [`tools/bench`](tools/bench) против локальных фейковых
серверов WARP: 4 туннеля, трафик через SOCKS5-порты отдельных туннелей.
LightWarp закреплён на одном ядре ВМ с 2 vCPU (Intel Xeon 2,1 ГГц,
Linux amd64), а фейковый сервер и клиент делят второе ядро. Каждый тест
передаёт 512 МиБ (параллельный — 16 × 128 МиБ). В таблице — медиана
4 запусков на транспорт; запуски шли поочерёдно, чтобы колебания скорости ВМ
одинаково влияли на оба транспорта, а отдельные запуски отличались от медианы
не больше чем на 17%.

| | WireGuard | MASQUE |
|---|---:|---:|
| Скачивание, 1 подключение | 835 Mbit/s | 444 Mbit/s |
| Отправка (upload), 1 подключение | 750 Mbit/s | 357 Mbit/s |
| Скачивание, 4 туннеля × 4 подключения | 836 Mbit/s | 567 Mbit/s |
| Время CPU на 1 ГиБ, скачивание | 8.3 s | 15.4 s |
| Время CPU на 1 ГиБ, отправка | 10.6 s | 20.0 s |
| Время CPU на 1 ГиБ, скачивание 4 × 4 | 9.0 s | 13.5 s |
| CPU при постоянном скачивании 100 Мбит/с | 12 % | 21 % |
| Пиковый RSS во время тестов | 32 MB | 35 MB |
| CPU в простое | 0.02 % | 0.00 % |
| RSS в простое | 17.7 MB | 19.2 MB |

Цифры CPU относятся к самому LightWarp, в процентах от одного ядра.

* **WireGuard быстрее и экономнее.** MASQUE тратит на байт в 1,5–1,9 раза
  больше CPU. QUIC делает в пространстве пользователя больше работы на каждый
  пакет, чем WireGuard (подтверждения, обнаружение потерь, равномерная
  отправка и лишнее копирование каждой датаграммы), а его контроль перегрузки
  работает поверх TCP внутри туннеля.
* **Туннели в простое почти не тратят CPU**, а память в простое у обоих
  транспортов почти одинаковая. Под нагрузкой RSS в основном занимают данные,
  которые ждут более медленную сторону, здесь клиента (не больше
  `tcp_buffer_max` на подключение), и после передачи он снова снижается.
* Время CPU на 1 ГиБ — собственная цена LightWarp: одного полностью занятого
  ядра хватает примерно на 1040 Мбит/с скачивания через WireGuard или
  560 Мбит/с через MASQUE. Скорости в таблице ниже, потому что узким
  местом было не всегда ядро LightWarp: в тестах скачивания второе ядро
  (фейковый сервер и клиент) было загружено не меньше.
* В интернете скорость обычно определяют ваше подключение и Cloudflare.
  Используйте WireGuard там, где он работает, а MASQUE — там, где UDP или
  WireGuard заблокирован или замедлен.

Запустить самому (Linux с `taskset` и минимум 2 ядрами):

```bash
go build -o /tmp/lightwarp ./cmd/lightwarp
go run ./tools/bench -bin /tmp/lightwarp -transports wireguard,masque,masque,wireguard -rounds 2
```

### UDP-буферы

Стандартные UDP-буферы ядра (около 208 КиБ) переполняются, когда несколько
TCP-потоков шлют пачки пакетов через один туннель, а каждый потерянный пакет
замедляет TCP. LightWarp запрашивает 2 МиБ. Без root Linux ограничивает это
значение параметрами `net.core.rmem_max`/`wmem_max`, поэтому установщик
поднимает оба до 4 МиБ (`--no-sysctl` это отключает), а `lightwarp doctor`
предупреждает, если они меньше. С Docker или при ручной установке выполните
на хосте:

```bash
sudo sysctl -w net.core.rmem_max=4194304 net.core.wmem_max=4194304
```

С 50 туннелями WireGuard и 4 параллельными загрузками по 2 МиБ на каждом
стандартные буферы потеряли около 13 700 пакетов, и загрузки заняли 33 с;
с буферами по 2 МиБ ничего не потерялось, и они заняли 11 с.

## Возможности

* N туннелей WARP → N портов SOCKS5 (`40001…`), необязательные HTTP-порты для
  каждого туннеля и **общие порты с ротацией: SOCKS5 (`40000`) и HTTP
  (`41000`)**. Стратегии: `round_robin`, `random`, `least_conn` и `sticky`
  (один и тот же IP клиента всегда попадает в один туннель).
* SOCKS5 `CONNECT` и **`UDP ASSOCIATE`**, HTTP `CONNECT` и обычный HTTP с
  keep-alive, необязательная авторизация по логину и паролю. DNS-имена
  разрешаются внутри туннеля (`socks5h`).
* **Автоматическая регистрация аккаунтов** с TLS-отпечатком Android-приложения.
  Соблюдает лимит Cloudflare (около 6 регистраций подряд, пауза после
  HTTP 429), умеет регистрироваться через уже работающий туннель и применять
  ключ WARP+.
* **Импорт** WireGuard-файлов `.conf` (экспорт wgcf, warp-plus и Hiddify,
  включая строку `Reserved =`), `wgcf-account.toml`, `config.json`
  MASQUE-клиента или `accounts.json` другого LightWarp (битые записи
  пропускаются, о них сообщается).
* **Проверки работоспособности** через `/cdn-cgi/trace` записывают выходной IP,
  дата-центр (colo), страну и задержку. Сломанный туннель сначала выходит из
  ротации, затем на месте меняется его эндпоинт, и лишь потом бесплатный
  аккаунт заменяется новым. Импортированные аккаунты и аккаунты WARP+ никогда
  не удаляются автоматически.
* **Два транспорта**: WireGuard (по умолчанию) или **MASQUE**
  (`tunnel.transport: masque`): IP-пакеты в датаграммах HTTP/3 поверх QUIC на
  UDP 443, как в новом режиме официального клиента. Аккаунты регистрируются
  (enroll) для него автоматически.
* **Переключение на портах с ротацией**: если выбранный туннель оказался
  мёртвым, подключение повторяется через другой, а повторные ошибки сразу
  запускают проверку, не дожидаясь следующего круга.
* **Безопасность по умолчанию**: открытый наружу прокси без пароля не
  запустится, есть лимиты подключений на клиента, баны после повторных
  неверных паролей, ограничение HTTP-заголовков, а сбой при обслуживании одного
  клиента никогда не роняет остальные туннели. См. [Безопасность](#безопасность).
* **Лимиты**: неактивные подключения, в том числе полузакрытые, закрываются
  через `proxy.idle_timeout` (10 мин), `proxy.max_conns` (4096) ограничивает
  число одновременных клиентов, а `proxy.max_conns_per_ip` (256) — один
  публичный адрес.
* **Перезагрузка без перезапуска**: `systemctl reload lightwarp`, `kill -HUP`
  или `lightwarp reload` применяют изменённый конфиг на лету.
* **`lightwarp doctor`** проверяет часы, DNS (включая подменённые ответы),
  UDP/WireGuard, QUIC/MASQUE, лимиты UDP-буферов, API WARP и запущенный сервис
  и подсказывает, что исправить.
* **Уникальные выходные IP** (`unique_ip.enabled`, по умолчанию выключено):
  если у двух рабочих туннелей одинаковый выходной IP, туннель, получивший его
  первым, оставляет его себе, а второй меняется — сначала на новый эндпоинт, а
  для бесплатных аккаунтов затем на запасной или только что зарегистрированный
  аккаунт. Прежний аккаунт остаётся рабочим и хранится как запасной; ради этого
  на весь пул регистрируется не больше `unique_ip.new_accounts_per_hour` (2)
  аккаунтов в час. После `unique_ip.attempts` (4) смен туннель оставляет
  дубликат и пробует снова через 30 минут, затем через 1 ч, 2 ч… до 12 ч. WARP
  часто выдаёт один и тот же выходной IPv4 нескольким аккаунтам, поэтому
  гарантии нет. Сравниваются адреса того семейства, которое использует проверка
  (IPv4 или IPv6 при `ip_preference: ipv6`). `lightwarp status` помечает
  дубликаты как `(dup)`.
* **Сканер эндпоинтов**: отправляет настоящий WireGuard-handshake на случайные
  адреса и порты из диапазонов WARP и сортирует их по RTT. Может один раз
  запускаться при старте (`scan_on_start`).
* **Защита от DPI**: байты `reserved` Cloudflare, необязательные «шумовые»
  пакеты перед каждым handshake, свои эндпоинты и порты.
* Выбор IPv4/IPv6 внутри туннеля (`ip_preference: ipv6` — выход через IPv6
  WARP). На серверах только с IPv6 автоматически используются IPv6-эндпоинты
  WARP.
* REST API, метрики Prometheus на `/metrics` и команды
  `status`/`test`/`export`/`rotate`/`replace`/`reload`/`doctor`.
* Статические бинарники для Linux (amd64, arm64, armv6/7, 386, mips/mipsle
  softfloat для OpenWrt, mips64, riscv64, loong64), Android/Termux, macOS,
  Windows и FreeBSD, а также мультиархитектурный Docker-образ.

## Приложение

Приложение LightWarp для **Android, Windows, macOS и Linux** — тот же движок
за одной кнопкой «Подключить». Скачать его можно в
[релизах приложения](https://github.com/iprodev/LightWarp/releases?q=app-v&expanded=true)
(теги `app-v…`; у движка свои релизы `v…`).

У кнопки три режима:

* **Всё устройство (VPN)** — по умолчанию. На Android это VPN: все приложения
  и DNS идут через туннели WARP, а локальная сеть на Android 13+ остаётся
  напрямую. На Windows, macOS и Linux движок создаёт TUN-устройство (на
  Windows — Wintun) и забирает маршрут по умолчанию, поэтому при подключении
  просит права администратора: UAC, запрос пароля macOS или `pkexec`.
  Собственный трафик LightWarp к Cloudflare привязан к настоящему сетевому
  интерфейсу, локальная сеть продолжает работать. DNS идёт через туннели на
  1.1.1.1 (на Linux через `resolvectl`). Если приложение закроется или упадёт,
  движок остановится сам и вернёт маршруты и настройки DNS.
* **Системный прокси** (компьютеры): направляет системный прокси на HTTP-порт
  с ротацией и при отключении возвращает прежние настройки. Права
  администратора не нужны; работает для браузеров и приложений, которые
  следуют системному прокси (Windows, macOS, GNOME).
* **Только прокси**: запускает порты SOCKS5/HTTP и больше ничего не меняет.

В приложении также есть туннели (проверка, новый эндпоинт, новый аккаунт),
аккаунты (регистрация, импорт файлов, ключи WARP+), настройки, `doctor` и
логи. Языки: English, فارسی, کوردی, 中文 и Русский. Кнопка показывает
«Подключено», как только заработает хотя бы один туннель.

**Управление сервером с телефона.** Установите сервер с `--app`:

```bash
curl -fsSL https://raw.githubusercontent.com/iprodev/LightWarp/main/install.sh | sudo bash -s -- --app
```

Так открывается API управления на TCP-порту 9090 (`--app-port N` меняет его)
с HTTPS, самоподписанным сертификатом и случайным токеном, а установщик
печатает ссылку (`lightwarp://HOST:9090?token=…&tls=1&fp=…`). В приложении
откройте меню сервера вверху, выберите «Добавить сервер» и вставьте ссылку.
Приложение доверяет только сертификату с отпечатком из ссылки. Не показывайте
ссылку посторонним: она даёт полный контроль над сервером. Откройте порт в
файрволе (`ufw allow 9090/tcp`); `sudo lightwarp link` напечатает ссылку
снова.

Сборка приложения: `app/tool/build_engine.sh android|linux|windows|macos`,
затем `flutter build …` в `app/` (Flutter 3.50). Подробнее — в
[`app/README.md`](app/README.md).

## Установка

### Linux-сервер (systemd)

```bash
curl -fsSL https://raw.githubusercontent.com/iprodev/LightWarp/main/install.sh | sudo bash
```

Опции: `--count 12`, `--listen 0.0.0.0`, `--user U --pass P`, `--open`,
`--port 40001`, `--version v0.3.0`, `--no-sysctl`, `--app [--app-port N]`
(см. [Приложение](#приложение)), `--uninstall [--purge]`.
Сервис работает от непривилегированного пользователя `lightwarp` в песочнице
systemd. Конфиг лежит в `/etc/lightwarp/config.yaml`, аккаунты — в
`/var/lib/lightwarp`.

С `--listen 0.0.0.0` и без `--user/--pass` установщик генерирует пароль и
выводит его (`--open` этого не делает — для портов, которые защищает
файрвол). При обновлении он сначала проверяет текущий конфиг новой версией и,
если та с ним не запустится, останавливается, ничего не меняя. Ещё он
поднимает лимиты UDP-буферов ядра до 4 МиБ (см. [UDP-буферы](#udp-буферы);
`--no-sysctl` это отключает).

Команды для аккаунтов (`sudo lightwarp register`, `import`, `license`,
`remove`) безопасны и при работающем сервисе: файл аккаунтов блокируется на
время изменений и сохраняет владельца, а сервис подхватывает новые аккаунты
как запасные.

### Docker

```bash
docker run -d --name lightwarp --restart unless-stopped \
  -v lightwarp-data:/data \
  -p 127.0.0.1:40000-40004:40000-40004 -p 127.0.0.1:41000:41000 -p 127.0.0.1:9090:9090 \
  ghcr.io/iprodev/lightwarp:latest
```

Или используйте [`docker-compose.yml`](docker-compose.yml).

В образе есть встроенный `HEALTHCHECK` (`lightwarp status -q`), поэтому
`docker ps` показывает контейнер как unhealthy, когда какой-то туннель не
работает.

В конфиге контейнера стоит `allow_open_proxy: true`: внутри контейнера порты
доступны только там, где вы их публикуете, а примеры публикуют их на
127.0.0.1. Если публикуете на публичном адресе, смонтируйте конфиг с
`auth.username`/`auth.password` и `api.token`. `docker kill -s HUP lightwarp`
перечитывает конфиг. Для полной скорости поднимите лимиты UDP-буферов на хосте
(см. [UDP-буферы](#udp-буферы)).

### Один бинарник, Android/Termux

Скачайте бинарник из [Releases](https://github.com/iprodev/LightWarp/releases),
затем:

```bash
chmod +x lightwarp-linux-amd64
./lightwarp-linux-amd64 run -n 4       # data goes to ./data
```

В Termux запускайте `lightwarp-android-arm64` так же. Root не нужен.

## Использование прокси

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

Порт отдельного туннеля нужен, когда важен постоянный выходной IP (привязка
сессии). Порт с ротацией распределяет нагрузку.

## Команды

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

## Конфигурация

Все ключи необязательны. `lightwarp config` выводит их все со значениями по
умолчанию и комментариями. См. [`config.example.yaml`](config.example.yaml).
Ключи, которые меняют чаще всего:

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

## Перезагрузка без перезапуска

Отредактируйте конфиг и выполните одно из:

```bash
sudo systemctl reload lightwarp      # systemd (sends SIGHUP)
kill -HUP $(pidof lightwarp)         # anywhere
lightwarp reload                     # through the API, also on Windows
```

Учётные данные, лимиты, баны, стратегия пула, настройки проверок,
`unique_ip`, `warp` и памяти, `log_level` и `api.token` сразу применяются к
новым подключениям. Изменённые настройки `tunnel` (транспорт, MTU, DNS,
эндпоинты…) пересоздают туннели по одному, так что пул продолжает работать.
`data_dir`, `count`, адреса и порты прослушивания и `api.listen` требуют
перезапуска: перезагрузка сообщает об этом и оставляет их текущие значения.
Файл с ошибкой или такой, что открыл бы прокси без пароля, отклоняется, и
ничего не меняется.

## MASQUE (HTTP/3)

```yaml
tunnel:
  transport: masque
```

MASQUE передаёт IP-пакеты туннеля в датаграммах HTTP/3 (CONNECT-IP, RFC 9484)
поверх QUIC — это второй протокол официального клиента WARP помимо WireGuard.
В сети он выглядит как любое HTTP/3-подключение к UDP 443, что помогает в
сетях, которые блокируют или замедляют WireGuard.

* Аккаунты, зарегистрированные LightWarp (или импортированные вместе с
  API-токеном), автоматически регистрируются для MASQUE: новый ключ ECDSA
  отправляется в API WARP и сохраняется в `accounts.json`. Cloudflare хранит
  один ключ на устройство, поэтому при возврате на `wireguard` снова
  регистрируется ключ WireGuard. У аккаунтов из WireGuard-файлов `.conf` нет
  токена, и они остаются на WireGuard.
* Эндпоинты: адрес из API (`162.159.198.1`, IPv6 `2606:4700:103::1`) на
  UDP 443, затем 500, 1701, 4500, 4443, 8443 и 8095. Их можно переопределить в
  `tunnel.masque.endpoints`. Ротация и восстановление работают как с
  WireGuard; оборванное QUIC-подключение переподключается само.
* TLS-сертификат эндпоинта закреплён (pinning) за ключом из API.
* Сканер и `scan_on_start` предназначены для WireGuard; `lightwarp doctor`
  показывает, доходит ли QUIC из вашей сети до MASQUE-сервера.
* Памяти нужно примерно столько же, сколько с WireGuard, но CPU на байт — в
  1,5–1,9 раза больше (см. [Скорость и CPU](#скорость-и-cpu-wireguard-и-masque)).
  Бинарник примерно на 1,7 МБ больше из-за библиотеки QUIC.

## Безопасность

* **Никаких случайно открытых прокси.** LightWarp не запустится, если порт
  прокси (`listen`, `pool.socks`, `pool.http`) доступен с других хостов без
  `auth` или API (`api.listen`) — без `api.token`. Слушайте на 127.0.0.1,
  задайте учётные данные или, только для портов за файрволом, установите
  `allow_open_proxy: true`. `lightwarp config check` предупредит об этом до
  перезапуска.
* **Лимиты на клиента.** Один публичный адрес (клиент IPv6 считается по /64)
  может держать не больше `proxy.max_conns_per_ip` подключений и потому не
  исчерпает `proxy.max_conns` полуоткрытыми handshake.
* **Баны после неверных паролей.** После `auth.max_failures` (10) неверных
  паролей подряд адрес отклоняется на `auth.ban_time` (10 мин); то же касается
  неверных API-токенов. Запрос без учётных данных (обычный первый
  HTTP-запрос) не считается.
* Клиентские адреса loopback, частные (RFC 1918/ULA), link-local и
  CGNAT/Tailscale не попадают под лимит на адрес и под баны: за публикацией
  портов Docker или за NAT все локальные клиенты делят один адрес.
* HTTP-заголовки запроса ограничены 64 КиБ (сверх этого — ответ 431), и
  проверка идёт до пароля; заголовки ответа сервера — 256 КиБ.
* Паника при обслуживании клиента или в фоновой задаче записывается в лог и
  завершает только этого клиента или эту задачу.
* Битые записи в `accounts.json` (например, `null` или без ключей)
  пропускаются с предупреждением, а не останавливают сервис.

## Сети с фильтрацией (например, Иран)

1. Запустите `lightwarp doctor`. Он покажет неверное время, подменённые ответы
   DNS (`10.10.34.x`), проходят ли WireGuard-handshake и QUIC и доступен ли
   API WARP.
2. Запустите `lightwarp scan --top 10 -o endpoints.txt`. Если никто не
   отвечает, добавьте `--noise 5` и/или `-6`.
3. Пропишите результаты в `tunnel.endpoints` или включите
   `tunnel.scan_on_start: true`.
4. Попробуйте `tunnel.noise.count: 5`–`10`.
5. Если WireGuard по-прежнему заблокирован, а QUIC проходит, установите
   `tunnel.transport: masque`.
6. Если API регистрации заблокирован, импортируйте аккаунты, созданные в
   другом месте, через `lightwarp import`. Как только заработает хотя бы один
   туннель, новые регистрации и регистрация ключей MASQUE сами пойдут через
   него.

## API

`api.listen` (по умолчанию `127.0.0.1:9090`, необязательный bearer-токен
`api.token`):

| Метод | Путь | |
|---|---|---|
| GET  | `/api/status` | полный статус в JSON |
| GET  | `/api/export?format=list\|json&healthy=1&type=socks\|http` | URL прокси |
| POST | `/api/check` | проверить все туннели прямо сейчас |
| POST | `/api/slots/{n}/check` · `/rotate` · `/replace` | действия с одним туннелем |
| POST | `/api/reload` | перечитать конфиг (как SIGHUP) |
| GET  | `/api/info` | версия, система, путь к конфигу, можно ли перезапустить |
| GET · POST | `/api/accounts` | список · регистрация (`{"count": 2, "license": "…"}`) |
| POST | `/api/accounts/import` | импорт файла аккаунтов (тело запроса — сам файл) |
| POST | `/api/accounts/{n}/license` | применить ключ WARP+ (`{"key": "…"}`) |
| DELETE | `/api/accounts/{n}?unregister=1` | удалить аккаунт |
| GET · PUT · PATCH | `/api/config` | прочитать · заменить файл · изменить ключи (`{"pool.strategy": "sticky"}`), затем перезагрузка |
| GET  | `/api/doctor` | проверки сети |
| GET  | `/api/logs?after=N` | последние строки лога |
| POST | `/api/restart` | перезапуск на месте (не на Windows) |
| POST | `/api/shutdown` | остановить LightWarp |
| GET  | `/metrics` | Prometheus |
| GET  | `/healthz` | 200, если работает хотя бы один туннель |

С `api.tls: true` API работает по HTTPS с самоподписанным сертификатом
(`api-cert.pem` в каталоге данных); `lightwarp link` печатает его отпечаток.
Команды `status`, `test` и `export` доверяют ему так же.

## Как это работает

```
client ──SOCKS5/HTTP──► LightWarp (one process)
                         ├─ slot 1: gVisor TCP/IP ─► wireguard-go ─► batch-1 UDP ─► WARP edge ─► Internet
                         ├─ slot 2: gVisor TCP/IP ─► CONNECT-IP over HTTP/3 (QUIC, UDP 443) ─► WARP MASQUE edge
                         ├─ slot 3: …
                         └─ rotating port → picks a healthy slot per connection
```

У каждого слота есть аккаунт, WireGuard-устройство в пространстве
пользователя или MASQUE-подключение и сетевой стек gVisor. Прокси подключаются
прямо внутрь этого стека, поэтому пакеты никогда не попадают в таблицу
маршрутизации хоста.

## Разработка

```bash
make test                                   # unit + end-to-end tests (no Cloudflare needed)
go run ./tools/fakewarp -n 12 -dir /tmp/b   # local fake WARP edge + config (-masque: MASQUE edge)
go run ./cmd/lightwarp run -c /tmp/b/config.yaml
go build -o /tmp/lightwarp ./cmd/lightwarp
go run ./tools/bench -bin /tmp/lightwarp    # speed, CPU and RAM: WireGuard vs MASQUE
scripts/build-release.sh v0.1.0             # all release binaries into ./dist
```

## Проверки и коды выхода

`lightwarp status` и `lightwarp test` завершаются с кодом **0**, когда все
туннели работают, и с кодом **1**, когда хотя бы один не работает (или API
недоступен). `test` сначала проверяет каждый туннель; `status` берёт последние
результаты, поэтому его можно запускать хоть каждые несколько секунд.

```bash
lightwarp status -q                  # silent unless unhealthy: Docker, cron, monitoring
lightwarp status -q --min-healthy 8  # tolerate broken tunnels as long as 8 work
```

Docker считает код 1 признаком «unhealthy» (2 зарезервирован), и именно его
возвращают эти команды. По HTTP `GET /healthz?min=all` (или `?min=8`) так же
отвечает 200 или 503.

## Релизы и версии

У приложения свои релизы (теги `app-vX.Y.Z`, *Actions → App release*); каждый
собирается из того же коммита, что и движок внутри. Остальная часть раздела —
о движке.

Версии следуют [семантическому версионированию](https://semver.org) и
оформляются git-тегами (`v1.2.3`). Каждый релиз содержит все бинарники,
`sha256sums.txt` и Docker-образ с git-тегом и без `v`:
`ghcr.io/iprodev/lightwarp:v1.2.3` и `:1.2.3`, а также `:1.2` и `:latest`.
(v0.1.1 был опубликован только как `:v0.1.1`, `:0.1` и `:latest`.) Версия
вшивается в бинарник (`lightwarp version`).

* **Из браузера или с телефона:** *Actions → Release → Run workflow*. Выберите
  `patch` (v0.1.0 → v0.1.1), `minor` (→ v0.2.0) или `major` (→ v1.0.0) либо
  введите точную версию, например `v1.0.0-beta.1`. Workflow сам создаёт тег,
  собирает бинарники и публикует релиз.
* **Через git:** `git tag v0.2.0 && git push origin v0.2.0`.

Версии с суффиксом (`-beta.1`) публикуются как pre-release и не двигают
Docker-тег `latest`. Установщик принимает `--version vX.Y.Z`, чтобы поставить
конкретную версию. После первой публикации Docker-образа сделайте пакет
`lightwarp` публичным в разделе *Packages*, если другие должны скачивать его
без входа.

## Авторы и лицензия

MIT © 2026 Hemin Chawroka Yekshava.

Включает [wireguard-go](https://git.zx2c4.com/wireguard-go) (MIT, вложенная
копия с константами для малой памяти) и использует сетевой стек
[gVisor](https://gvisor.dev) (Apache-2.0),
[uTLS](https://github.com/refraction-networking/utls) (BSD-3-Clause), а для
MASQUE — [quic-go](https://github.com/quic-go/quic-go) и
[qpack](https://github.com/quic-go/qpack) (MIT). Клиент API WARP повторяет
реализацию [wgcf](https://github.com/ViRb3/wgcf) (MIT); подробности протокола
MASQUE от Cloudflare описаны в [usque](https://github.com/Diniboy1123/usque)
(MIT).

LightWarp не связан с Cloudflare. WARP — сервис Cloudflare: соблюдайте его
условия использования.
