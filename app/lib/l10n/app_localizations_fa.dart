// ignore: unused_import
import 'package:intl/intl.dart' as intl;

import 'app_localizations.dart';

// ignore_for_file: type=lint

/// The translations for Persian (`fa`).
class LFa extends L {
  LFa([String locale = 'fa']) : super(locale);

  @override
  String get tabHome => 'خانه';

  @override
  String get tabTunnels => 'تونل‌ها';

  @override
  String get tabAccounts => 'اکانت‌ها';

  @override
  String get tabSettings => 'تنظیمات';

  @override
  String get thisDevice => 'همین دستگاه';

  @override
  String get thisDeviceHint => 'LightWarp داخل همین برنامه اجرا می‌شود';

  @override
  String get retry => 'تلاش دوباره';

  @override
  String get copy => 'کپی';

  @override
  String get copied => 'کپی شد';

  @override
  String get cancel => 'انصراف';

  @override
  String get save => 'ذخیره';

  @override
  String get apply => 'اعمال';

  @override
  String get remove => 'حذف';

  @override
  String get edit => 'ویرایش';

  @override
  String get paste => 'چسباندن';

  @override
  String get done => 'انجام شد';

  @override
  String get start => 'شروع';

  @override
  String get stop => 'توقف';

  @override
  String get connect => 'اتصال';

  @override
  String get connecting => 'در حال اتصال…';

  @override
  String cannotReach(String error) {
    return 'دسترسی به LightWarp ممکن نیست: $error';
  }

  @override
  String get wrongToken => 'سرور توکن را نپذیرفت. لینک را دوباره بگیرید: sudo lightwarp link';

  @override
  String get engineRunning => 'LightWarp در حال اجراست';

  @override
  String get engineStopped => 'LightWarp متوقف است';

  @override
  String get engineStarting => 'در حال شروع…';

  @override
  String get engineStopping => 'در حال توقف…';

  @override
  String get allTunnelsWorking => 'همه‌ی تونل‌ها کار می‌کنند';

  @override
  String tunnelsWorking(int healthy, int count) {
    return '$healthy از $count تونل کار می‌کند';
  }

  @override
  String get yourProxy => 'پروکسی شما';

  @override
  String get rotatingSocks => 'SOCKS5 (چرخشی)';

  @override
  String get rotatingHttp => 'HTTP (چرخشی)';

  @override
  String get perTunnelPorts => 'یک پورت برای هر تونل';

  @override
  String perTunnelPortsHint(String ports) {
    return 'پورت‌های $ports آی‌پی خروجی ثابت دارند؛ لینک‌ها در بخش تونل‌ها هستند';
  }

  @override
  String get proxyOnlyOnServer =>
      'این پورت‌ها فقط روی خود سرور اتصال می‌پذیرند. برای استفاده از این‌جا، «اجازه به دستگاه‌های دیگر» را در تنظیمات روشن کنید.';

  @override
  String get androidProxyHint =>
      'در برنامه‌هایی که پروکسی SOCKS5 یا HTTP دارند، مثل تلگرام یا فایرفاکس، از آن استفاده کنید.';

  @override
  String get copyAllLinks => 'کپی همه‌ی لینک‌های پروکسی';

  @override
  String get statDownloaded => 'دانلود';

  @override
  String get statUploaded => 'آپلود';

  @override
  String get statClients => 'کلاینت‌ها';

  @override
  String get statMemory => 'رم';

  @override
  String get statExitIPs => 'آی‌پی‌های خروجی';

  @override
  String tunnelsSummary(int healthy, int count, int unique) {
    return '$healthy/$count فعال · $unique آی‌پی خروجی';
  }

  @override
  String get checkAll => 'بررسی همه';

  @override
  String get duplicateIP => 'آی‌پی خروجی مثل یک تونل دیگر است';

  @override
  String get stateUp => 'فعال';

  @override
  String get stateStarting => 'در حال شروع';

  @override
  String get statePending => 'در انتظار اکانت';

  @override
  String get stateDown => 'کار نمی‌کند';

  @override
  String tunnelN(int n) {
    return 'تونل $n';
  }

  @override
  String get exitIP => 'آی‌پی خروجی';

  @override
  String get endpoint => 'اندپوینت';

  @override
  String get account => 'اکانت';

  @override
  String get connections => 'اتصال‌ها (فعال / کل)';

  @override
  String get lastError => 'آخرین خطا';

  @override
  String get checkNow => 'بررسی الان';

  @override
  String get checkNowHint => 'تونل و آی‌پی خروجی‌اش را تست کن';

  @override
  String get newEndpoint => 'اندپوینت جدید';

  @override
  String get newEndpointHint => 'همان اکانت با آدرس دیگری از کلادفلر؛ اغلب آی‌پی خروجی تازه';

  @override
  String get newAccount => 'اکانت جدید';

  @override
  String get newAccountHint => 'این تونل را به یک اکانت یدکی یا جدید ببر';

  @override
  String get newAccountTitle => 'از اکانت جدید استفاده شود؟';

  @override
  String get newAccountMessage =>
      'تونل با یک اکانت یدکی دوباره شروع می‌شود یا اکانت جدیدی ثبت می‌کند. اتصال‌هایش قطع می‌شوند.';

  @override
  String get addAccounts => 'افزودن';

  @override
  String get noAccounts => 'هنوز اکانتی نیست. یکی ثبت کنید یا فایلی ایمپورت کنید.';

  @override
  String get registerNew => 'ثبت اکانت جدید';

  @override
  String get registerNewHint => 'اکانت رایگان WARP از کلادفلر';

  @override
  String get howMany => 'تعداد';

  @override
  String get warpPlusKeyOptional => 'کلید WARP+ (اختیاری)';

  @override
  String get registerRateHint => 'کلادفلر فقط چند ثبت پشت‌سرهم را می‌پذیرد؛ LightWarp بینشان صبر می‌کند.';

  @override
  String get register => 'ثبت';

  @override
  String registered(int n) {
    return 'اکانت‌های ثبت‌شده: $n.';
  }

  @override
  String get importFile => 'وارد کردن فایل';

  @override
  String get importFileHint => 'فایل WireGuard ‏.conf، ‏wgcf-account.toml، ‏config.json مَسک یا accounts.json';

  @override
  String get pasteConfig => 'چسباندن کانفیگ';

  @override
  String get pasteConfigHint => '[Interface]\nPrivateKey = …';

  @override
  String get import => 'وارد کردن';

  @override
  String imported(int n) {
    return 'اکانت‌های واردشده: $n.';
  }

  @override
  String skippedEntries(int n) {
    return 'موارد خراب ردشده: $n.';
  }

  @override
  String get warpPlusKey => 'کلید WARP+';

  @override
  String get warpPlusKeyHint => 'کلیدی از برنامه‌ی 1.1.1.1 (Account ← Key)';

  @override
  String licenseApplied(String type) {
    return 'کلید اعمال شد؛ نوع اکانت: $type';
  }

  @override
  String get applyWarpPlus => 'اعمال کلید WARP+';

  @override
  String get copyId => 'کپی شناسه';

  @override
  String removeAccountTitle(String id) {
    return 'اکانت $id حذف شود؟';
  }

  @override
  String get removeAccountMessage => 'از این LightWarp حذف می‌شود.';

  @override
  String removeAccountInUse(int slot) {
    return 'تونل $slot از آن استفاده می‌کند و به اکانت دیگری منتقل می‌شود.';
  }

  @override
  String get alsoDeleteAtCloudflare => 'در کلادفلر هم حذف شود';

  @override
  String get free => 'رایگان';

  @override
  String get spare => 'یدکی';

  @override
  String inTunnel(int slot) {
    return 'در تونل $slot';
  }

  @override
  String get accountBroken => 'خراب';

  @override
  String get accountDisabled => 'غیرفعال';

  @override
  String get sectionProxy => 'پروکسی';

  @override
  String get sectionConnection => 'اتصال به کلادفلر';

  @override
  String get sectionTools => 'ابزارها';

  @override
  String get sectionApp => 'برنامه';

  @override
  String get readOnlyDefaults =>
      'LightWarp با تنظیمات پیش‌فرض و بدون فایل کانفیگ اجرا می‌شود، پس این‌جا نمی‌توان تنظیمات را تغییر داد.';

  @override
  String readOnlyConfig(String path) {
    return 'LightWarp نمی‌تواند در $path بنویسد؛ تنظیمات فقط‌خواندنی هستند.';
  }

  @override
  String get tunnelCount => 'تعداد تونل';

  @override
  String get tunnelCountHint => 'برای هر کدام یک اکانت WARP و یک پورت';

  @override
  String get shareLocal => 'اجازه به دستگاه‌های دیگر';

  @override
  String get shareRemote => 'اجازه به دستگاه‌های دیگر';

  @override
  String get shareHint =>
      'پورت‌های پروکسی روی همه‌ی آدرس‌ها گوش می‌دهند، نه فقط روی همین سیستم. نام کاربری و رمز لازم است.';

  @override
  String get username => 'نام کاربری';

  @override
  String get password => 'رمز عبور';

  @override
  String get passwordHint => 'برای پورت‌های پروکسی؛ خالی یعنی بدون ورود';

  @override
  String get sharedNeedsPassword => 'قبل از اجازه به دستگاه‌های دیگر، نام کاربری و رمز بگذارید.';

  @override
  String get rotation => 'چرخش';

  @override
  String get rotationRoundRobin => 'به نوبت';

  @override
  String get rotationRandom => 'تصادفی';

  @override
  String get rotationLeastConn => 'کم‌بارترین';

  @override
  String get rotationSticky => 'تونل ثابت برای هر کلاینت';

  @override
  String get transportHint =>
      'WireGuard سریع‌تر و سبک‌تر است؛ MASQUE (‏HTTP/3 روی UDP 443) جایی کمک می‌کند که WireGuard بسته است.';

  @override
  String get ipVersion => 'نسخه‌ی آی‌پی خروجی';

  @override
  String get ipAuto => 'خودکار';

  @override
  String get ipv6First => 'اول IPv6';

  @override
  String get ipv6Only => 'فقط IPv6';

  @override
  String get uniqueIPs => 'آی‌پی خروجی متفاوت';

  @override
  String get uniqueIPsHint => 'تونل‌هایی که آی‌پی خروجی مشترک دارند عوض شوند (در حد امکان)';

  @override
  String get antiFilter => 'نویز ضد فیلتر';

  @override
  String get antiFilterHint => 'قبل از هر هندشیک WireGuard بسته‌های بی‌معنی بفرست';

  @override
  String get endpoints => 'اندپوینت‌های دلخواه';

  @override
  String get endpointsHint => 'هر کدام در یک خط؛ خالی یعنی خودکار';

  @override
  String get settingsSaved => 'ذخیره و اعمال شد';

  @override
  String get settingsSavedOffline => 'ذخیره شد. LightWarp از شروع بعدی از آن استفاده می‌کند.';

  @override
  String get restartNeeded => 'نیاز به راه‌اندازی مجدد';

  @override
  String restartNeededMessage(String keys) {
    return 'ذخیره شد. این تنظیمات بعد از راه‌اندازی مجدد اعمال می‌شوند: $keys. الان LightWarp دوباره راه‌اندازی شود؟';
  }

  @override
  String get restartNow => 'راه‌اندازی مجدد';

  @override
  String get restarted => 'LightWarp دوباره راه‌اندازی شد';

  @override
  String get restartLightWarp => 'راه‌اندازی مجدد LightWarp';

  @override
  String get restartMessage => 'اتصال‌های باز برای چند ثانیه قطع می‌شوند.';

  @override
  String get doctor => 'عیب‌یابی';

  @override
  String get doctorHint => 'چه چیزی جلوی WARP را در این شبکه گرفته';

  @override
  String get doctorRunning => 'بررسی ساعت، DNS، ‏UDP، ‏QUIC و API وارپ…';

  @override
  String get doctorAllGood => 'مشکلی پیدا نشد';

  @override
  String doctorWarnings(int warns) {
    return 'هشدارها: $warns';
  }

  @override
  String doctorProblems(int fails, int warns) {
    return 'مشکل‌ها: $fails، هشدارها: $warns';
  }

  @override
  String get runAgain => 'اجرای دوباره';

  @override
  String get logs => 'لاگ‌ها';

  @override
  String get followLogs => 'دنبال کردن خطوط جدید';

  @override
  String get editConfig => 'ویرایش فایل کانفیگ';

  @override
  String get editConfigHint => 'همه‌ی تنظیمات به‌صورت YAML؛ قبل از ذخیره بررسی می‌شود';

  @override
  String get discardChanges => 'تغییرات دور ریخته شوند؟';

  @override
  String get discard => 'دور ریختن';

  @override
  String get servers => 'سرورها';

  @override
  String get addServer => 'افزودن سرور';

  @override
  String get editServer => 'ویرایش سرور';

  @override
  String get addServerHelp =>
      'برای مدیریت یک سرور LightWarp، آن را با ‎--app نصب کنید (یا روی آن «sudo lightwarp link» را اجرا کنید) و لینک را این‌جا بچسبانید.';

  @override
  String removeServerTitle(String name) {
    return '$name از برنامه حذف شود؟';
  }

  @override
  String get pasteLinkHelp => 'لینکی را که «sudo lightwarp link» روی سرور چاپ کرد بچسبانید.';

  @override
  String get serverLink => 'لینک سرور';

  @override
  String get enterManually => 'وارد کردن دستی جزئیات';

  @override
  String get serverName => 'نام';

  @override
  String get host => 'آدرس';

  @override
  String get port => 'پورت API';

  @override
  String get apiToken => 'توکن API';

  @override
  String get fingerprint => 'اثر انگشت گواهی (SHA-256)';

  @override
  String get hostPortRequired => 'آدرس و پورت API را وارد کنید.';

  @override
  String get fingerprintRequired => 'برای TLS اثر انگشت ۶۴ کاراکتری گواهی لازم است.';

  @override
  String get welcome => 'به LightWarp خوش آمدید';

  @override
  String get welcomeRemote => 'یک سرور LightWarp اضافه کنید تا از این‌جا مدیریتش کنید.';

  @override
  String get language => 'زبان';

  @override
  String get languageSystem => 'زبان سیستم';

  @override
  String get theme => 'پوسته';

  @override
  String get themeSystem => 'مثل سیستم';

  @override
  String get themeLight => 'روشن';

  @override
  String get themeDark => 'تیره';

  @override
  String get autostart => 'اتصال خودکار با باز شدن برنامه';

  @override
  String get about => 'درباره';

  @override
  String get aboutText => 'مجموعه‌ای سبک از پروکسی‌های SOCKS5 و HTTP روی Cloudflare WARP.';

  @override
  String get appVersion => 'نسخه‌ی برنامه';

  @override
  String get engineVersion => 'نسخه‌ی LightWarp';

  @override
  String get engineSystem => 'سیستم';

  @override
  String get configFile => 'فایل کانفیگ';

  @override
  String get disconnect => 'قطع اتصال';

  @override
  String get stateOff => 'متصل نیست';

  @override
  String get stateOn => 'متصل';

  @override
  String get connectionMode => 'حالت اتصال';

  @override
  String get modeVpn => 'کل دستگاه (VPN)';

  @override
  String get modeSystemProxy => 'پروکسی سیستم';

  @override
  String get modeProxyOnly => 'فقط پروکسی';

  @override
  String get onVpn => 'همه‌ی برنامه‌های این دستگاه از WARP عبور می‌کنند.';

  @override
  String get onSystemProxy => 'مرورگرها و برنامه‌هایی که از پروکسی سیستم پیروی می‌کنند از WARP عبور می‌کنند.';

  @override
  String get onProxyOnly => 'فقط برنامه‌هایی که روی پروکسی زیر تنظیم کنید از WARP عبور می‌کنند.';

  @override
  String get offHint => 'برای اتصال از طریق Cloudflare WARP بزنید.';

  @override
  String get vpnDenied => 'اندروید اجازه‌ی VPN را نداد. «اتصال» را بزنید و درخواست را تأیید کنید.';

  @override
  String connectFailed(String error) {
    return 'اتصال برقرار نشد: $error';
  }

  @override
  String vpnTraffic(String down, String up) {
    return 'این دستگاه: ↓ $down ↑ $up';
  }

  @override
  String get useThisDevice => 'استفاده از WARP روی همین دستگاه';

  @override
  String get adminDenied => 'دسترسی ادمین داده نشد و VPN شروع نشد. «پروکسی سیستم» بدون آن وصل می‌شود.';

  @override
  String get vpnNeedsAdmin => 'هنگام اتصال، دسترسی ادمین می‌خواهد.';

  @override
  String accountsSummary(int count, int plus) {
    return '$count اکانت · $plus اکانت WARP+';
  }

  @override
  String get haveWarpPlusKey => 'کلید WARP+ دارید؟';

  @override
  String warpPlusPromo(int n) {
    return 'آن را روی اکانت #$n بگذارید تا سرعت و پایداری بیشتری بگیرید.';
  }

  @override
  String get settingsHint => 'تغییرها با «ذخیره» اعمال می‌شوند';

  @override
  String get engineOffTitle => 'LightWarp خاموش است';

  @override
  String get engineOffHint =>
      'تونل‌ها و گزارش زنده فقط وقتی LightWarp روشن است وجود دارند. برای دیدنشان آن را روشن کنید؛ VPN تا وقتی «اتصال» را نزنید خاموش می‌ماند.';

  @override
  String get startLightWarp => 'روشن کردن LightWarp';

  @override
  String get engineOutput => 'آخرین خروجی LightWarp';
}
