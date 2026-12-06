// ignore: unused_import
import 'package:intl/intl.dart' as intl;

import 'app_localizations.dart';

// ignore_for_file: type=lint

/// The translations for Russian (`ru`).
class LRu extends L {
  LRu([String locale = 'ru']) : super(locale);

  @override
  String get tabHome => 'Главная';

  @override
  String get tabTunnels => 'Туннели';

  @override
  String get tabAccounts => 'Аккаунты';

  @override
  String get tabSettings => 'Настройки';

  @override
  String get thisDevice => 'Это устройство';

  @override
  String get thisDeviceHint => 'LightWarp работает внутри приложения';

  @override
  String get retry => 'Повторить';

  @override
  String get copy => 'Копировать';

  @override
  String get copied => 'Скопировано';

  @override
  String get cancel => 'Отмена';

  @override
  String get save => 'Сохранить';

  @override
  String get apply => 'Применить';

  @override
  String get remove => 'Удалить';

  @override
  String get edit => 'Изменить';

  @override
  String get paste => 'Вставить';

  @override
  String get done => 'Готово';

  @override
  String get start => 'Запустить';

  @override
  String get stop => 'Остановить';

  @override
  String get connect => 'Подключить';

  @override
  String get connecting => 'Подключение…';

  @override
  String cannotReach(String error) {
    return 'Нет связи с LightWarp: $error';
  }

  @override
  String get wrongToken => 'Сервер отклонил токен. Получите ссылку заново: sudo lightwarp link';

  @override
  String get engineRunning => 'LightWarp работает';

  @override
  String get engineStopped => 'LightWarp остановлен';

  @override
  String get engineStarting => 'Запуск…';

  @override
  String get engineStopping => 'Остановка…';

  @override
  String get allTunnelsWorking => 'Все туннели работают';

  @override
  String tunnelsWorking(int healthy, int count) {
    return 'Работают туннели: $healthy из $count';
  }

  @override
  String get yourProxy => 'Ваш прокси';

  @override
  String get rotatingSocks => 'SOCKS5 (с ротацией)';

  @override
  String get rotatingHttp => 'HTTP (с ротацией)';

  @override
  String get perTunnelPorts => 'Отдельный порт на туннель';

  @override
  String perTunnelPortsHint(String ports) {
    return 'Порты $ports сохраняют выходной IP; ссылки — на вкладке «Туннели»';
  }

  @override
  String get proxyOnlyOnServer =>
      'Эти порты принимают подключения только на самом сервере. Чтобы пользоваться ими отсюда, включите «Разрешить другим устройствам» в настройках.';

  @override
  String get androidProxyHint =>
      'Используйте его в приложениях с поддержкой SOCKS5 или HTTP-прокси, например в Telegram или Firefox.';

  @override
  String get copyAllLinks => 'Скопировать все ссылки';

  @override
  String get statDownloaded => 'Скачано';

  @override
  String get statUploaded => 'Отправлено';

  @override
  String get statClients => 'Клиенты';

  @override
  String get statMemory => 'Память';

  @override
  String get statExitIPs => 'Выходные IP';

  @override
  String tunnelsSummary(int healthy, int count, int unique) {
    return '$healthy/$count работают · выходных IP: $unique';
  }

  @override
  String get checkAll => 'Проверить все';

  @override
  String get duplicateIP => 'Тот же выходной IP, что у другого туннеля';

  @override
  String get stateUp => 'Работает';

  @override
  String get stateStarting => 'Запускается';

  @override
  String get statePending => 'Ждёт аккаунт';

  @override
  String get stateDown => 'Не работает';

  @override
  String tunnelN(int n) {
    return 'Туннель $n';
  }

  @override
  String get exitIP => 'Выходной IP';

  @override
  String get endpoint => 'Эндпоинт';

  @override
  String get account => 'Аккаунт';

  @override
  String get connections => 'Подключения (активные / всего)';

  @override
  String get lastError => 'Последняя ошибка';

  @override
  String get checkNow => 'Проверить сейчас';

  @override
  String get checkNowHint => 'Проверить туннель и его выходной IP';

  @override
  String get newEndpoint => 'Новый эндпоинт';

  @override
  String get newEndpointHint => 'Тот же аккаунт, другой адрес Cloudflare; часто новый выходной IP';

  @override
  String get newAccount => 'Новый аккаунт';

  @override
  String get newAccountHint => 'Перевести туннель на запасной или новый аккаунт';

  @override
  String get newAccountTitle => 'Использовать новый аккаунт?';

  @override
  String get newAccountMessage =>
      'Туннель перезапустится с запасным аккаунтом или зарегистрирует новый. Его подключения прервутся.';

  @override
  String get addAccounts => 'Добавить';

  @override
  String get noAccounts => 'Аккаунтов пока нет. Зарегистрируйте новый или импортируйте файл.';

  @override
  String get registerNew => 'Зарегистрировать новые';

  @override
  String get registerNewHint => 'Бесплатные аккаунты WARP от Cloudflare';

  @override
  String get howMany => 'Сколько';

  @override
  String get warpPlusKeyOptional => 'Ключ WARP+ (необязательно)';

  @override
  String get registerRateHint =>
      'Cloudflare разрешает лишь несколько регистраций подряд; LightWarp делает паузы между ними.';

  @override
  String get register => 'Зарегистрировать';

  @override
  String registered(int n) {
    return 'Зарегистрировано аккаунтов: $n.';
  }

  @override
  String get importFile => 'Импорт из файла';

  @override
  String get importFileHint => 'WireGuard .conf, wgcf-account.toml, config.json MASQUE или accounts.json';

  @override
  String get pasteConfig => 'Вставить конфиг';

  @override
  String get pasteConfigHint => '[Interface]\nPrivateKey = …';

  @override
  String get import => 'Импортировать';

  @override
  String imported(int n) {
    return 'Импортировано аккаунтов: $n.';
  }

  @override
  String skippedEntries(int n) {
    return 'Пропущено битых записей: $n.';
  }

  @override
  String get warpPlusKey => 'Ключ WARP+';

  @override
  String get warpPlusKeyHint => 'Ключ из приложения 1.1.1.1 (Аккаунт → Ключ)';

  @override
  String licenseApplied(String type) {
    return 'Ключ применён; тип аккаунта: $type';
  }

  @override
  String get applyWarpPlus => 'Применить ключ WARP+';

  @override
  String get copyId => 'Скопировать ID';

  @override
  String removeAccountTitle(String id) {
    return 'Удалить аккаунт $id?';
  }

  @override
  String get removeAccountMessage => 'Он будет удалён из этого LightWarp.';

  @override
  String removeAccountInUse(int slot) {
    return 'Его использует туннель $slot; туннель перейдёт на другой аккаунт.';
  }

  @override
  String get alsoDeleteAtCloudflare => 'Удалить и в Cloudflare';

  @override
  String get free => 'Бесплатный';

  @override
  String get spare => 'запасной';

  @override
  String inTunnel(int slot) {
    return 'в туннеле $slot';
  }

  @override
  String get accountBroken => 'повреждён';

  @override
  String get accountDisabled => 'отключён';

  @override
  String get sectionProxy => 'Прокси';

  @override
  String get sectionConnection => 'Подключение к Cloudflare';

  @override
  String get sectionTools => 'Инструменты';

  @override
  String get sectionApp => 'Приложение';

  @override
  String get readOnlyDefaults =>
      'LightWarp работает на встроенных настройках (без файла конфигурации), поэтому изменить их здесь нельзя.';

  @override
  String readOnlyConfig(String path) {
    return 'LightWarp не может записать $path; настройки только для чтения.';
  }

  @override
  String get tunnelCount => 'Туннели';

  @override
  String get tunnelCountHint => 'По аккаунту WARP и порту на каждый';

  @override
  String get shareLocal => 'Разрешить другим устройствам';

  @override
  String get shareRemote => 'Разрешить другим устройствам';

  @override
  String get shareHint => 'Порты прокси слушают все адреса, а не только эту машину. Нужны имя пользователя и пароль.';

  @override
  String get username => 'Имя пользователя';

  @override
  String get password => 'Пароль';

  @override
  String get passwordHint => 'Для портов прокси; пусто = без входа';

  @override
  String get sharedNeedsPassword => 'Перед тем как разрешить другим устройствам, задайте имя пользователя и пароль.';

  @override
  String get rotation => 'Ротация';

  @override
  String get rotationRoundRobin => 'По очереди';

  @override
  String get rotationRandom => 'Случайно';

  @override
  String get rotationLeastConn => 'Наименее занятый';

  @override
  String get rotationSticky => 'Один туннель на клиента';

  @override
  String get transportHint =>
      'WireGuard быстрее и легче; MASQUE (HTTP/3 на UDP 443) помогает там, где WireGuard заблокирован.';

  @override
  String get ipVersion => 'Версия выходного IP';

  @override
  String get ipAuto => 'Автоматически';

  @override
  String get ipv6First => 'Сначала IPv6';

  @override
  String get ipv6Only => 'Только IPv6';

  @override
  String get uniqueIPs => 'Разные выходные IP';

  @override
  String get uniqueIPsHint => 'Менять туннели с одинаковым выходным IP (по возможности)';

  @override
  String get antiFilter => 'Шум против блокировок';

  @override
  String get antiFilterHint => 'Отправлять мусорные пакеты перед каждым handshake WireGuard';

  @override
  String get endpoints => 'Свои эндпоинты';

  @override
  String get endpointsHint => 'По одному на строку; пусто = автоматически';

  @override
  String get settingsSaved => 'Сохранено и применено';

  @override
  String get settingsSavedOffline => 'Сохранено. LightWarp применит это при следующем запуске.';

  @override
  String get restartNeeded => 'Нужен перезапуск';

  @override
  String restartNeededMessage(String keys) {
    return 'Сохранено. Эти настройки вступят в силу после перезапуска: $keys. Перезапустить LightWarp сейчас?';
  }

  @override
  String get restartNow => 'Перезапустить';

  @override
  String get restarted => 'LightWarp перезапущен';

  @override
  String get restartLightWarp => 'Перезапустить LightWarp';

  @override
  String get restartMessage => 'Открытые подключения прервутся на несколько секунд.';

  @override
  String get doctor => 'Диагностика';

  @override
  String get doctorHint => 'Что мешает WARP в этой сети';

  @override
  String get doctorRunning => 'Проверка часов, DNS, UDP, QUIC и API WARP…';

  @override
  String get doctorAllGood => 'Проблем не найдено';

  @override
  String doctorWarnings(int warns) {
    return 'Предупреждений: $warns';
  }

  @override
  String doctorProblems(int fails, int warns) {
    return 'Проблем: $fails, предупреждений: $warns';
  }

  @override
  String get runAgain => 'Запустить снова';

  @override
  String get logs => 'Журнал';

  @override
  String get followLogs => 'Следить за новыми строками';

  @override
  String get editConfig => 'Редактировать конфиг';

  @override
  String get editConfigHint => 'Все настройки в YAML; проверяются перед сохранением';

  @override
  String get discardChanges => 'Отменить изменения?';

  @override
  String get discard => 'Отменить';

  @override
  String get servers => 'Серверы';

  @override
  String get addServer => 'Добавить сервер';

  @override
  String get editServer => 'Изменить сервер';

  @override
  String get addServerHelp =>
      'Чтобы управлять сервером LightWarp, установите его с --app (или выполните на нём «sudo lightwarp link») и вставьте ссылку сюда.';

  @override
  String removeServerTitle(String name) {
    return 'Убрать $name из приложения?';
  }

  @override
  String get pasteLinkHelp => 'Вставьте ссылку, которую вывела команда «sudo lightwarp link» на сервере.';

  @override
  String get serverLink => 'Ссылка на сервер';

  @override
  String get enterManually => 'Ввести вручную';

  @override
  String get serverName => 'Название';

  @override
  String get host => 'Адрес';

  @override
  String get port => 'Порт API';

  @override
  String get apiToken => 'Токен API';

  @override
  String get fingerprint => 'Отпечаток сертификата (SHA-256)';

  @override
  String get hostPortRequired => 'Укажите адрес и порт API.';

  @override
  String get fingerprintRequired => 'Для TLS нужен 64-символьный отпечаток сертификата.';

  @override
  String get welcome => 'Добро пожаловать в LightWarp';

  @override
  String get welcomeRemote => 'Добавьте сервер LightWarp, чтобы управлять им отсюда.';

  @override
  String get language => 'Язык';

  @override
  String get languageSystem => 'Как в системе';

  @override
  String get theme => 'Тема';

  @override
  String get themeSystem => 'Как в системе';

  @override
  String get themeLight => 'Светлая';

  @override
  String get themeDark => 'Тёмная';

  @override
  String get autostart => 'Подключаться при открытии приложения';

  @override
  String get about => 'О приложении';

  @override
  String get aboutText => 'Лёгкий пул SOCKS5- и HTTP-прокси на Cloudflare WARP.';

  @override
  String get appVersion => 'Версия приложения';

  @override
  String get engineVersion => 'Версия LightWarp';

  @override
  String get engineSystem => 'Система';

  @override
  String get configFile => 'Файл конфигурации';

  @override
  String get disconnect => 'Отключить';

  @override
  String get stateOff => 'Не подключено';

  @override
  String get stateOn => 'Подключено';

  @override
  String get connectionMode => 'Режим подключения';

  @override
  String get modeVpn => 'Всё устройство (VPN)';

  @override
  String get modeSystemProxy => 'Системный прокси';

  @override
  String get modeProxyOnly => 'Только прокси';

  @override
  String get onVpn => 'Все приложения на устройстве идут через WARP.';

  @override
  String get onSystemProxy => 'Браузеры и приложения, использующие системный прокси, идут через WARP.';

  @override
  String get onProxyOnly => 'Через WARP идут только приложения, настроенные на прокси ниже.';

  @override
  String get offHint => 'Нажмите, чтобы подключиться через Cloudflare WARP.';

  @override
  String get vpnDenied => 'Android не разрешил VPN. Нажмите «Подключить» и подтвердите запрос.';

  @override
  String connectFailed(String error) {
    return 'Не удалось подключиться: $error';
  }

  @override
  String vpnTraffic(String down, String up) {
    return 'Это устройство: ↓ $down ↑ $up';
  }

  @override
  String get useThisDevice => 'Использовать WARP на этом устройстве';

  @override
  String get adminDenied => 'Права администратора не получены, VPN не запущен. «Системный прокси» работает без них.';

  @override
  String get vpnNeedsAdmin => 'При подключении запросит права администратора.';

  @override
  String accountsSummary(int count, int plus) {
    return 'Аккаунтов: $count · WARP+: $plus';
  }

  @override
  String get haveWarpPlusKey => 'Есть ключ WARP+?';

  @override
  String warpPlusPromo(int n) {
    return 'Примените его к аккаунту #$n: больше скорости и стабильности.';
  }

  @override
  String get settingsHint => 'Изменения применяются по кнопке «Сохранить»';

  @override
  String get engineOffTitle => 'LightWarp выключен';

  @override
  String get engineOffHint =>
      'Туннели и живой журнал есть только пока LightWarp работает. Запустите его, чтобы их увидеть; VPN не включится, пока вы не нажмёте «Подключить».';

  @override
  String get startLightWarp => 'Запустить LightWarp';

  @override
  String get engineOutput => 'Последний вывод LightWarp';
}
