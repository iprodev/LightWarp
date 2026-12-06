// ignore: unused_import
import 'package:intl/intl.dart' as intl;

import 'app_localizations.dart';

// ignore_for_file: type=lint

/// The translations for Central Kurdish (`ckb`).
class LCkb extends L {
  LCkb([String locale = 'ckb']) : super(locale);

  @override
  String get tabHome => 'سەرەکی';

  @override
  String get tabTunnels => 'تونێلەکان';

  @override
  String get tabAccounts => 'هەژمارەکان';

  @override
  String get tabSettings => 'ڕێکخستنەکان';

  @override
  String get thisDevice => 'ئەم ئامێرە';

  @override
  String get thisDeviceHint => 'LightWarp لەناو ئەم بەرنامەیەدا کار دەکات';

  @override
  String get retry => 'دووبارە هەوڵ بدەرەوە';

  @override
  String get copy => 'کۆپی';

  @override
  String get copied => 'کۆپی کرا';

  @override
  String get cancel => 'پاشگەزبوونەوە';

  @override
  String get save => 'پاشەکەوت';

  @override
  String get apply => 'جێبەجێکردن';

  @override
  String get remove => 'سڕینەوە';

  @override
  String get edit => 'دەستکاری';

  @override
  String get paste => 'لکاندن';

  @override
  String get done => 'ئەنجام درا';

  @override
  String get start => 'دەستپێکردن';

  @override
  String get stop => 'ڕاگرتن';

  @override
  String get connect => 'پەیوەندی';

  @override
  String get connecting => 'پەیوەندی دەکرێت…';

  @override
  String cannotReach(String error) {
    return 'ناتوانرێت بگەیتە LightWarp: $error';
  }

  @override
  String get wrongToken => 'سێرڤەرەکە تۆکنەکەی ڕەتکردەوە. بەستەرەکە دووبارە وەربگرەوە: sudo lightwarp link';

  @override
  String get engineRunning => 'LightWarp کار دەکات';

  @override
  String get engineStopped => 'LightWarp ڕاگیراوە';

  @override
  String get engineStarting => 'دەست پێدەکات…';

  @override
  String get engineStopping => 'ڕادەگیرێت…';

  @override
  String get allTunnelsWorking => 'هەموو تونێلەکان کار دەکەن';

  @override
  String tunnelsWorking(int healthy, int count) {
    return '$healthy لە $count تونێل کار دەکەن';
  }

  @override
  String get yourProxy => 'پرۆکسییەکەت';

  @override
  String get rotatingSocks => 'SOCKS5 (گۆڕاو)';

  @override
  String get rotatingHttp => 'HTTP (گۆڕاو)';

  @override
  String get perTunnelPorts => 'یەک پۆرت بۆ هەر تونێلێک';

  @override
  String perTunnelPortsHint(String ports) {
    return 'پۆرتەکانی $ports IP ی دەرچوونی جێگیریان هەیە؛ بەستەرەکان لە بەشی تونێلەکاندان';
  }

  @override
  String get proxyOnlyOnServer =>
      'ئەم پۆرتانە تەنها لەسەر خودی سێرڤەرەکە پەیوەندی وەردەگرن. بۆ بەکارهێنانیان لێرەوە، «ڕێگەدان بە ئامێرەکانی تر» لە ڕێکخستنەکان چالاک بکە.';

  @override
  String get androidProxyHint =>
      'لە ئەو بەرنامانەدا بەکاری بهێنە کە پرۆکسی SOCKS5 یان HTTP یان هەیە، وەک تێلێگرام یان فایەرفۆکس.';

  @override
  String get copyAllLinks => 'کۆپیکردنی هەموو بەستەرەکانی پرۆکسی';

  @override
  String get statDownloaded => 'داگیراو';

  @override
  String get statUploaded => 'بارکراو';

  @override
  String get statClients => 'کڵاینتەکان';

  @override
  String get statMemory => 'بیرگە';

  @override
  String get statExitIPs => 'IP یە دەرچووەکان';

  @override
  String tunnelsSummary(int healthy, int count, int unique) {
    return '$healthy/$count کارا · $unique IP ی دەرچوون';
  }

  @override
  String get checkAll => 'پشکنینی هەموو';

  @override
  String get duplicateIP => 'هەمان IP ی دەرچوونی تونێلێکی ترە';

  @override
  String get stateUp => 'کارا';

  @override
  String get stateStarting => 'دەست پێدەکات';

  @override
  String get statePending => 'چاوەڕێی هەژمار';

  @override
  String get stateDown => 'کار ناکات';

  @override
  String tunnelN(int n) {
    return 'تونێلی $n';
  }

  @override
  String get exitIP => 'IP ی دەرچوون';

  @override
  String get endpoint => 'خاڵی پەیوەندی (endpoint)';

  @override
  String get account => 'هەژمار';

  @override
  String get connections => 'پەیوەندییەکان (چالاک / گشتی)';

  @override
  String get lastError => 'دوایین هەڵە';

  @override
  String get checkNow => 'ئێستا بپشکنە';

  @override
  String get checkNowHint => 'تونێلەکە و IP ی دەرچوونەکەی تاقی بکەرەوە';

  @override
  String get newEndpoint => 'خاڵی پەیوەندیی نوێ';

  @override
  String get newEndpointHint => 'هەمان هەژمار بە ناونیشانێکی تری Cloudflare؛ زۆرجار IP ی دەرچوونی نوێ';

  @override
  String get newAccount => 'هەژماری نوێ';

  @override
  String get newAccountHint => 'ئەم تونێلە بگوازەوە بۆ هەژمارێکی یەدەگ یان نوێ';

  @override
  String get newAccountTitle => 'هەژمارێکی نوێ بەکاربهێنرێت؟';

  @override
  String get newAccountMessage =>
      'تونێلەکە بە هەژمارێکی یەدەگ دەست پێدەکاتەوە یان هەژمارێکی نوێ تۆمار دەکات. پەیوەندییەکانی دەپچڕێن.';

  @override
  String get addAccounts => 'زیادکردن';

  @override
  String get noAccounts => 'هێشتا هیچ ئەکاونتێک نییە. یەکێک تۆمار بکە یان فایلێک هاوردە بکە.';

  @override
  String get registerNew => 'تۆمارکردنی هەژماری نوێ';

  @override
  String get registerNewHint => 'هەژماری بێبەرامبەری WARP لە Cloudflare ەوە';

  @override
  String get howMany => 'چەند دانە';

  @override
  String get warpPlusKeyOptional => 'کلیلی WARP+ (ئارەزوومەندانە)';

  @override
  String get registerRateHint =>
      'Cloudflare تەنها چەند تۆمارکردنێکی یەک لە دوای یەک ڕێگە پێدەدات؛ LightWarp لە نێوانیاندا چاوەڕێ دەکات.';

  @override
  String get register => 'تۆمارکردن';

  @override
  String registered(int n) {
    return 'هەژمارە تۆمارکراوەکان: $n.';
  }

  @override
  String get importFile => 'هاوردەکردنی فایل';

  @override
  String get importFileHint => 'فایلی WireGuard ‏.conf، ‏wgcf-account.toml، ‏config.json ی MASQUE یان accounts.json';

  @override
  String get pasteConfig => 'لکاندنی ڕێکخستن';

  @override
  String get pasteConfigHint => '[Interface]\nPrivateKey = …';

  @override
  String get import => 'هاوردەکردن';

  @override
  String imported(int n) {
    return 'هەژمارە هاوردەکراوەکان: $n.';
  }

  @override
  String skippedEntries(int n) {
    return 'تۆمارە تێکچووەکانی پشتگوێخراو: $n.';
  }

  @override
  String get warpPlusKey => 'کلیلی WARP+';

  @override
  String get warpPlusKeyHint => 'کلیلێک لە بەرنامەی 1.1.1.1 (Account ← Key)';

  @override
  String licenseApplied(String type) {
    return 'کلیلەکە جێبەجێ کرا؛ جۆری هەژمار: $type';
  }

  @override
  String get applyWarpPlus => 'جێبەجێکردنی کلیلی WARP+';

  @override
  String get copyId => 'کۆپیکردنی ناسنامە';

  @override
  String removeAccountTitle(String id) {
    return 'هەژماری $id بسڕدرێتەوە؟';
  }

  @override
  String get removeAccountMessage => 'لەم LightWarp ە دەسڕدرێتەوە.';

  @override
  String removeAccountInUse(int slot) {
    return 'تونێلی $slot بەکاری دەهێنێت و دەگوازرێتەوە بۆ هەژمارێکی تر.';
  }

  @override
  String get alsoDeleteAtCloudflare => 'لە Cloudflare یش بسڕدرێتەوە';

  @override
  String get free => 'بێبەرامبەر';

  @override
  String get spare => 'یەدەگ';

  @override
  String inTunnel(int slot) {
    return 'لە تونێلی $slot';
  }

  @override
  String get accountBroken => 'تێکچوو';

  @override
  String get accountDisabled => 'ناچالاک';

  @override
  String get sectionProxy => 'پرۆکسی';

  @override
  String get sectionConnection => 'پەیوەندی بە Cloudflare ەوە';

  @override
  String get sectionTools => 'ئامرازەکان';

  @override
  String get sectionApp => 'بەرنامە';

  @override
  String get readOnlyDefaults =>
      'LightWarp بە ڕێکخستنە بنەڕەتییەکان و بەبێ فایلی ڕێکخستن کار دەکات، بۆیە لێرە ناتوانرێت بگۆڕدرێن.';

  @override
  String readOnlyConfig(String path) {
    return 'LightWarp ناتوانێت لە $path بنووسێت؛ ڕێکخستنەکان تەنها بۆ خوێندنەوەن.';
  }

  @override
  String get tunnelCount => 'ژمارەی تونێل';

  @override
  String get tunnelCountHint => 'هەر یەکەیان یەک هەژماری WARP و یەک پۆرت';

  @override
  String get shareLocal => 'ڕێگەدان بە ئامێرەکانی تر';

  @override
  String get shareRemote => 'ڕێگەدان بە ئامێرەکانی تر';

  @override
  String get shareHint =>
      'پۆرتەکانی پرۆکسی لەسەر هەموو ناونیشانەکان گوێ دەگرن، نەک تەنها لەسەر ئەم ئامێرە. ناوی بەکارهێنەر و وشەی نهێنی پێویستە.';

  @override
  String get username => 'ناوی بەکارهێنەر';

  @override
  String get password => 'وشەی نهێنی';

  @override
  String get passwordHint => 'بۆ پۆرتەکانی پرۆکسی؛ بەتاڵ واتە بەبێ چوونەژوورەوە';

  @override
  String get sharedNeedsPassword => 'پێش ڕێگەدان بە ئامێرەکانی تر، ناوی بەکارهێنەر و وشەی نهێنی دابنێ.';

  @override
  String get rotation => 'گۆڕان';

  @override
  String get rotationRoundRobin => 'بە نۆرە';

  @override
  String get rotationRandom => 'هەڕەمەکی';

  @override
  String get rotationLeastConn => 'کەمترین بار';

  @override
  String get rotationSticky => 'تونێلی جێگیر بۆ هەر کڵاینتێک';

  @override
  String get transportHint =>
      'WireGuard خێراتر و سووکترە؛ MASQUE (‏HTTP/3 لەسەر UDP 443) لەو شوێنانە یارمەتی دەدات کە WireGuard داخراوە.';

  @override
  String get ipVersion => 'وەشانی IP ی دەرچوون';

  @override
  String get ipAuto => 'خۆکار';

  @override
  String get ipv6First => 'سەرەتا IPv6';

  @override
  String get ipv6Only => 'تەنها IPv6';

  @override
  String get uniqueIPs => 'IP ی دەرچوونی جیاواز';

  @override
  String get uniqueIPsHint => 'ئەو تونێلانە بگۆڕدرێن کە IP ی دەرچوونی هاوبەشیان هەیە (تا ئەو جێیەی دەکرێت)';

  @override
  String get antiFilter => 'دەنگی دژە فلتەر';

  @override
  String get antiFilterHint => 'پێش هەر هاندشەیکێکی WireGuard پاکەتی بێمانا بنێرە';

  @override
  String get endpoints => 'خاڵی پەیوەندیی دڵخواز';

  @override
  String get endpointsHint => 'هەر یەکەیان لە هێڵێکدا؛ بەتاڵ واتە خۆکار';

  @override
  String get settingsSaved => 'پاشەکەوت و جێبەجێ کرا';

  @override
  String get settingsSavedOffline => 'پاشەکەوت کرا. LightWarp لە دەستپێکردنی داهاتوودا بەکاری دەهێنێت.';

  @override
  String get restartNeeded => 'پێویستی بە دەستپێکردنەوە هەیە';

  @override
  String restartNeededMessage(String keys) {
    return 'پاشەکەوت کرا. ئەم ڕێکخستنانە دوای دەستپێکردنەوە جێبەجێ دەبن: $keys. ئێستا LightWarp دەست پێبکاتەوە؟';
  }

  @override
  String get restartNow => 'دەستپێکردنەوە';

  @override
  String get restarted => 'LightWarp دەستی پێکردەوە';

  @override
  String get restartLightWarp => 'دەستپێکردنەوەی LightWarp';

  @override
  String get restartMessage => 'پەیوەندییە کراوەکان بۆ چەند چرکەیەک دەپچڕێن.';

  @override
  String get doctor => 'دۆزینەوەی کێشە';

  @override
  String get doctorHint => 'چی ڕێگری لە WARP دەکات لەم تۆڕەدا';

  @override
  String get doctorRunning => 'پشکنینی کاتژمێر، DNS، ‏UDP، ‏QUIC و API ی WARP…';

  @override
  String get doctorAllGood => 'هیچ کێشەیەک نەدۆزرایەوە';

  @override
  String doctorWarnings(int warns) {
    return 'ئاگادارکردنەوەکان: $warns';
  }

  @override
  String doctorProblems(int fails, int warns) {
    return 'کێشەکان: $fails، ئاگادارکردنەوەکان: $warns';
  }

  @override
  String get runAgain => 'دووبارە جێبەجێکردنەوە';

  @override
  String get logs => 'تۆمارەکان';

  @override
  String get followLogs => 'شوێنکەوتنی هێڵە نوێیەکان';

  @override
  String get editConfig => 'دەستکاریکردنی فایلی ڕێکخستن';

  @override
  String get editConfigHint => 'هەموو ڕێکخستنەکان وەک YAML؛ پێش پاشەکەوتکردن دەپشکنرێن';

  @override
  String get discardChanges => 'گۆڕانکارییەکان فڕێ بدرێن؟';

  @override
  String get discard => 'فڕێدان';

  @override
  String get servers => 'سێرڤەرەکان';

  @override
  String get addServer => 'زیادکردنی سێرڤەر';

  @override
  String get editServer => 'دەستکاریکردنی سێرڤەر';

  @override
  String get addServerHelp =>
      'بۆ بەڕێوەبردنی سێرڤەرێکی LightWarp، بە ‎--app دایبمەزرێنە (یان لەسەری «sudo lightwarp link» جێبەجێ بکە) و بەستەرەکە لێرە بلکێنە.';

  @override
  String removeServerTitle(String name) {
    return '$name لە بەرنامەکە بسڕدرێتەوە؟';
  }

  @override
  String get pasteLinkHelp => 'ئەو بەستەرە بلکێنە کە «sudo lightwarp link» لەسەر سێرڤەرەکە چاپی کرد.';

  @override
  String get serverLink => 'بەستەری سێرڤەر';

  @override
  String get enterManually => 'نووسینی وردەکارییەکان بە دەست';

  @override
  String get serverName => 'ناو';

  @override
  String get host => 'ناونیشان';

  @override
  String get port => 'پۆرتی API';

  @override
  String get apiToken => 'تۆکنی API';

  @override
  String get fingerprint => 'پەنجەمۆری بڕوانامە (SHA-256)';

  @override
  String get hostPortRequired => 'ناونیشان و پۆرتی API بنووسە.';

  @override
  String get fingerprintRequired => 'TLS پێویستی بە پەنجەمۆری ٦٤ پیتیی بڕوانامە هەیە.';

  @override
  String get welcome => 'بەخێربێیت بۆ LightWarp';

  @override
  String get welcomeRemote => 'سێرڤەرێکی LightWarp زیاد بکە بۆ ئەوەی لێرەوە بەڕێوەی ببەیت.';

  @override
  String get language => 'زمان';

  @override
  String get languageSystem => 'زمانی سیستەم';

  @override
  String get theme => 'ڕووکار';

  @override
  String get themeSystem => 'وەک سیستەم';

  @override
  String get themeLight => 'ڕووناک';

  @override
  String get themeDark => 'تاریک';

  @override
  String get autostart => 'پەیوەستبوونی خۆکار کاتێک بەرنامەکە دەکرێتەوە';

  @override
  String get about => 'دەربارە';

  @override
  String get aboutText => 'کۆمەڵەیەکی سووک لە پرۆکسییەکانی SOCKS5 و HTTP لەسەر Cloudflare WARP.';

  @override
  String get appVersion => 'وەشانی بەرنامە';

  @override
  String get engineVersion => 'وەشانی LightWarp';

  @override
  String get engineSystem => 'سیستەم';

  @override
  String get configFile => 'فایلی ڕێکخستن';

  @override
  String get disconnect => 'پچڕاندن';

  @override
  String get stateOff => 'پەیوەست نییە';

  @override
  String get stateOn => 'پەیوەستە';

  @override
  String get connectionMode => 'شێوازی پەیوەندی';

  @override
  String get modeVpn => 'هەموو ئامێرەکە (VPN)';

  @override
  String get modeSystemProxy => 'پرۆکسیی سیستەم';

  @override
  String get modeProxyOnly => 'تەنها پرۆکسی';

  @override
  String get onVpn => 'هەموو بەرنامەکانی ئەم ئامێرە بە WARP دا تێدەپەڕن.';

  @override
  String get onSystemProxy => 'وێبگەڕەکان و ئەو بەرنامانەی پرۆکسیی سیستەم بەکاردێنن بە WARP دا تێدەپەڕن.';

  @override
  String get onProxyOnly => 'تەنها ئەو بەرنامانەی لەسەر پرۆکسیی خوارەوە ڕێکیان دەخەیت بە WARP دا تێدەپەڕن.';

  @override
  String get offHint => 'بۆ پەیوەستبوون لە ڕێگەی Cloudflare WARP لێی بدە.';

  @override
  String get vpnDenied => 'ئەندرۆید ڕێگەی بە VPN نەدا. «پەیوەندی» لێبدە و داواکارییەکە پەسەند بکە.';

  @override
  String connectFailed(String error) {
    return 'پەیوەندی نەکرا: $error';
  }

  @override
  String vpnTraffic(String down, String up) {
    return 'ئەم ئامێرە: ↓ $down ↑ $up';
  }

  @override
  String get useThisDevice => 'بەکارهێنانی WARP لەسەر ئەم ئامێرە';

  @override
  String get adminDenied => 'ڕێگەپێدانی بەڕێوەبەر نەدرا و VPN دەستی پێنەکرد. «پرۆکسیی سیستەم» بەبێ ئەوە پەیوەست دەبێت.';

  @override
  String get vpnNeedsAdmin => 'کاتی پەیوەستبوون ڕێگەپێدانی بەڕێوەبەر داوا دەکات.';

  @override
  String accountsSummary(int count, int plus) {
    return '$count ئەکاونت · $plus WARP+';
  }

  @override
  String get haveWarpPlusKey => 'کلیلی WARP+ ت هەیە؟';

  @override
  String warpPlusPromo(int n) {
    return 'بیخە سەر ئەکاونتی #$n بۆ خێرایی و جێگیریی زیاتر.';
  }

  @override
  String get settingsHint => 'گۆڕانکارییەکان بە «پاشەکەوت» جێبەجێ دەبن';

  @override
  String get engineOffTitle => 'LightWarp ڕاگیراوە';

  @override
  String get engineOffHint =>
      'تونێلەکان و تۆماری ڕاستەوخۆ تەنها کاتێک هەن کە LightWarp کار دەکات. بۆ بینینیان دەستی پێبکە؛ VPN کوژاوە دەمێنێت تا «پەیوەندی» لێنەدەیت.';

  @override
  String get startLightWarp => 'دەستپێکردنی LightWarp';

  @override
  String get engineOutput => 'دوایین دەرچوونی LightWarp';
}
