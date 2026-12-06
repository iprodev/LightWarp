// ignore: unused_import
import 'package:intl/intl.dart' as intl;

import 'app_localizations.dart';

// ignore_for_file: type=lint

/// The translations for Chinese (`zh`).
class LZh extends L {
  LZh([String locale = 'zh']) : super(locale);

  @override
  String get tabHome => '首页';

  @override
  String get tabTunnels => '隧道';

  @override
  String get tabAccounts => '账户';

  @override
  String get tabSettings => '设置';

  @override
  String get thisDevice => '本设备';

  @override
  String get thisDeviceHint => 'LightWarp 在本应用内运行';

  @override
  String get retry => '重试';

  @override
  String get copy => '复制';

  @override
  String get copied => '已复制';

  @override
  String get cancel => '取消';

  @override
  String get save => '保存';

  @override
  String get apply => '应用';

  @override
  String get remove => '删除';

  @override
  String get edit => '编辑';

  @override
  String get paste => '粘贴';

  @override
  String get done => '完成';

  @override
  String get start => '启动';

  @override
  String get stop => '停止';

  @override
  String get connect => '连接';

  @override
  String get connecting => '正在连接…';

  @override
  String cannotReach(String error) {
    return '无法连接 LightWarp：$error';
  }

  @override
  String get wrongToken => '服务器拒绝了令牌。请重新获取链接：sudo lightwarp link';

  @override
  String get engineRunning => 'LightWarp 正在运行';

  @override
  String get engineStopped => 'LightWarp 已停止';

  @override
  String get engineStarting => '正在启动…';

  @override
  String get engineStopping => '正在停止…';

  @override
  String get allTunnelsWorking => '所有隧道工作正常';

  @override
  String tunnelsWorking(int healthy, int count) {
    return '$count 条隧道中 $healthy 条正常';
  }

  @override
  String get yourProxy => '你的代理';

  @override
  String get rotatingSocks => 'SOCKS5（轮换）';

  @override
  String get rotatingHttp => 'HTTP（轮换）';

  @override
  String get perTunnelPorts => '每条隧道一个端口';

  @override
  String perTunnelPortsHint(String ports) {
    return '端口 $ports 的出口 IP 固定；链接见“隧道”页';
  }

  @override
  String get proxyOnlyOnServer => '这些端口只接受服务器本机的连接。要在这里使用，请在设置中打开“允许其他设备”。';

  @override
  String get androidProxyHint => '可在支持 SOCKS5 或 HTTP 代理的应用中使用，例如 Telegram 或 Firefox。';

  @override
  String get copyAllLinks => '复制所有代理链接';

  @override
  String get statDownloaded => '下载';

  @override
  String get statUploaded => '上传';

  @override
  String get statClients => '客户端';

  @override
  String get statMemory => '内存';

  @override
  String get statExitIPs => '出口 IP';

  @override
  String tunnelsSummary(int healthy, int count, int unique) {
    return '$healthy/$count 正常 · $unique 个出口 IP';
  }

  @override
  String get checkAll => '全部检测';

  @override
  String get duplicateIP => '与另一条隧道的出口 IP 相同';

  @override
  String get stateUp => '运行中';

  @override
  String get stateStarting => '启动中';

  @override
  String get statePending => '等待账户';

  @override
  String get stateDown => '不可用';

  @override
  String tunnelN(int n) {
    return '隧道 $n';
  }

  @override
  String get exitIP => '出口 IP';

  @override
  String get endpoint => '端点';

  @override
  String get account => '账户';

  @override
  String get connections => '连接（活动/总计）';

  @override
  String get lastError => '最近错误';

  @override
  String get checkNow => '立即检测';

  @override
  String get checkNowHint => '测试隧道及其出口 IP';

  @override
  String get newEndpoint => '更换端点';

  @override
  String get newEndpointHint => '同一账户换一个 Cloudflare 地址，通常会得到新的出口 IP';

  @override
  String get newAccount => '更换账户';

  @override
  String get newAccountHint => '将此隧道换到备用或新账户';

  @override
  String get newAccountTitle => '使用新账户？';

  @override
  String get newAccountMessage => '隧道将使用备用账户重启，或注册新账户。现有连接会中断。';

  @override
  String get addAccounts => '添加';

  @override
  String get noAccounts => '还没有账户。注册一个或导入文件。';

  @override
  String get registerNew => '注册新账户';

  @override
  String get registerNewHint => '来自 Cloudflare 的免费 WARP 账户';

  @override
  String get howMany => '数量';

  @override
  String get warpPlusKeyOptional => 'WARP+ 密钥（可选）';

  @override
  String get registerRateHint => 'Cloudflare 只允许连续注册少量账户；LightWarp 会在两次注册之间等待。';

  @override
  String get register => '注册';

  @override
  String registered(int n) {
    return '已注册账户：$n。';
  }

  @override
  String get importFile => '导入文件';

  @override
  String get importFileHint => 'WireGuard .conf、wgcf-account.toml、MASQUE config.json 或 accounts.json';

  @override
  String get pasteConfig => '粘贴配置';

  @override
  String get pasteConfigHint => '[Interface]\nPrivateKey = …';

  @override
  String get import => '导入';

  @override
  String imported(int n) {
    return '已导入账户：$n。';
  }

  @override
  String skippedEntries(int n) {
    return '已跳过损坏条目：$n。';
  }

  @override
  String get warpPlusKey => 'WARP+ 密钥';

  @override
  String get warpPlusKeyHint => '来自 1.1.1.1 应用的密钥（账户 → 密钥）';

  @override
  String licenseApplied(String type) {
    return '密钥已应用；账户类型：$type';
  }

  @override
  String get applyWarpPlus => '应用 WARP+ 密钥';

  @override
  String get copyId => '复制 ID';

  @override
  String removeAccountTitle(String id) {
    return '删除账户 $id？';
  }

  @override
  String get removeAccountMessage => '它将从此 LightWarp 中删除。';

  @override
  String removeAccountInUse(int slot) {
    return '隧道 $slot 正在使用它，将换到另一个账户。';
  }

  @override
  String get alsoDeleteAtCloudflare => '同时在 Cloudflare 删除';

  @override
  String get free => '免费';

  @override
  String get spare => '备用';

  @override
  String inTunnel(int slot) {
    return '用于隧道 $slot';
  }

  @override
  String get accountBroken => '已损坏';

  @override
  String get accountDisabled => '已停用';

  @override
  String get sectionProxy => '代理';

  @override
  String get sectionConnection => '与 Cloudflare 的连接';

  @override
  String get sectionTools => '工具';

  @override
  String get sectionApp => '应用';

  @override
  String get readOnlyDefaults => 'LightWarp 使用内置默认值运行（没有配置文件），因此无法在此更改设置。';

  @override
  String readOnlyConfig(String path) {
    return 'LightWarp 无法写入 $path，设置为只读。';
  }

  @override
  String get tunnelCount => '隧道数量';

  @override
  String get tunnelCountHint => '每条一个 WARP 账户和一个端口';

  @override
  String get shareLocal => '允许其他设备';

  @override
  String get shareRemote => '允许其他设备';

  @override
  String get shareHint => '代理端口监听所有地址，而不只是本机。需要用户名和密码。';

  @override
  String get username => '用户名';

  @override
  String get password => '密码';

  @override
  String get passwordHint => '用于代理端口；留空表示无需登录';

  @override
  String get sharedNeedsPassword => '允许其他设备前，请先设置用户名和密码。';

  @override
  String get rotation => '轮换方式';

  @override
  String get rotationRoundRobin => '依次';

  @override
  String get rotationRandom => '随机';

  @override
  String get rotationLeastConn => '最空闲';

  @override
  String get rotationSticky => '每个客户端固定隧道';

  @override
  String get transportHint => 'WireGuard 更快更省资源；MASQUE（UDP 443 上的 HTTP/3）适用于 WireGuard 被封锁的网络。';

  @override
  String get ipVersion => '出口 IP 版本';

  @override
  String get ipAuto => '自动';

  @override
  String get ipv6First => '优先 IPv6';

  @override
  String get ipv6Only => '仅 IPv6';

  @override
  String get uniqueIPs => '不同的出口 IP';

  @override
  String get uniqueIPsHint => '更换出口 IP 相同的隧道（尽力而为）';

  @override
  String get antiFilter => '抗封锁噪声';

  @override
  String get antiFilterHint => '在每次 WireGuard 握手前发送干扰包';

  @override
  String get endpoints => '自定义端点';

  @override
  String get endpointsHint => '每行一个；留空为自动';

  @override
  String get settingsSaved => '已保存并生效';

  @override
  String get settingsSavedOffline => '已保存。LightWarp 下次启动时生效。';

  @override
  String get restartNeeded => '需要重启';

  @override
  String restartNeededMessage(String keys) {
    return '已保存。以下设置需重启后生效：$keys。现在重启 LightWarp？';
  }

  @override
  String get restartNow => '重启';

  @override
  String get restarted => 'LightWarp 已重启';

  @override
  String get restartLightWarp => '重启 LightWarp';

  @override
  String get restartMessage => '已打开的连接会中断几秒钟。';

  @override
  String get doctor => '诊断';

  @override
  String get doctorHint => '检查此网络中阻碍 WARP 的因素';

  @override
  String get doctorRunning => '正在检查时钟、DNS、UDP、QUIC 和 WARP API…';

  @override
  String get doctorAllGood => '未发现问题';

  @override
  String doctorWarnings(int warns) {
    return '警告：$warns';
  }

  @override
  String doctorProblems(int fails, int warns) {
    return '问题：$fails，警告：$warns';
  }

  @override
  String get runAgain => '重新运行';

  @override
  String get logs => '日志';

  @override
  String get followLogs => '跟随新日志';

  @override
  String get editConfig => '编辑配置文件';

  @override
  String get editConfigHint => '以 YAML 编辑全部设置，保存前会检查';

  @override
  String get discardChanges => '放弃更改？';

  @override
  String get discard => '放弃';

  @override
  String get servers => '服务器';

  @override
  String get addServer => '添加服务器';

  @override
  String get editServer => '编辑服务器';

  @override
  String get addServerHelp => '要管理 LightWarp 服务器，请用 --app 安装（或在服务器上运行“sudo lightwarp link”），然后把链接粘贴到这里。';

  @override
  String removeServerTitle(String name) {
    return '从应用中移除 $name？';
  }

  @override
  String get pasteLinkHelp => '粘贴服务器上“sudo lightwarp link”输出的链接。';

  @override
  String get serverLink => '服务器链接';

  @override
  String get enterManually => '手动填写';

  @override
  String get serverName => '名称';

  @override
  String get host => '地址';

  @override
  String get port => 'API 端口';

  @override
  String get apiToken => 'API 令牌';

  @override
  String get fingerprint => '证书指纹（SHA-256）';

  @override
  String get hostPortRequired => '请输入地址和 API 端口。';

  @override
  String get fingerprintRequired => 'TLS 需要 64 个字符的证书指纹。';

  @override
  String get welcome => '欢迎使用 LightWarp';

  @override
  String get welcomeRemote => '添加一台 LightWarp 服务器，即可在此管理。';

  @override
  String get language => '语言';

  @override
  String get languageSystem => '跟随系统';

  @override
  String get theme => '主题';

  @override
  String get themeSystem => '跟随系统';

  @override
  String get themeLight => '浅色';

  @override
  String get themeDark => '深色';

  @override
  String get autostart => '打开应用时自动连接';

  @override
  String get about => '关于';

  @override
  String get aboutText => '基于 Cloudflare WARP 的轻量 SOCKS5/HTTP 代理池。';

  @override
  String get appVersion => '应用版本';

  @override
  String get engineVersion => 'LightWarp 版本';

  @override
  String get engineSystem => '系统';

  @override
  String get configFile => '配置文件';

  @override
  String get disconnect => '断开';

  @override
  String get stateOff => '未连接';

  @override
  String get stateOn => '已连接';

  @override
  String get connectionMode => '连接方式';

  @override
  String get modeVpn => '整台设备（VPN）';

  @override
  String get modeSystemProxy => '系统代理';

  @override
  String get modeProxyOnly => '仅代理';

  @override
  String get onVpn => '本设备上的所有应用都通过 WARP 上网。';

  @override
  String get onSystemProxy => '浏览器和遵循系统代理的应用通过 WARP 上网。';

  @override
  String get onProxyOnly => '只有设置为使用下方代理的应用通过 WARP 上网。';

  @override
  String get offHint => '点击即可通过 Cloudflare WARP 连接。';

  @override
  String get vpnDenied => 'Android 未允许 VPN。请点击“连接”并接受请求。';

  @override
  String connectFailed(String error) {
    return '无法连接：$error';
  }

  @override
  String vpnTraffic(String down, String up) {
    return '本设备：↓ $down ↑ $up';
  }

  @override
  String get useThisDevice => '在本设备上使用 WARP';

  @override
  String get adminDenied => '未获得管理员权限，VPN 未启动。“系统代理”无需管理员权限即可连接。';

  @override
  String get vpnNeedsAdmin => '连接时会请求管理员权限。';

  @override
  String accountsSummary(int count, int plus) {
    return '$count 个账户 · $plus 个 WARP+';
  }

  @override
  String get haveWarpPlusKey => '有 WARP+ 密钥吗？';

  @override
  String warpPlusPromo(int n) {
    return '用在账户 #$n 上，速度更快、隧道更稳定。';
  }

  @override
  String get settingsHint => '点击“保存”后生效';

  @override
  String get engineOffTitle => 'LightWarp 未运行';

  @override
  String get engineOffHint => '隧道和实时日志只在 LightWarp 运行时存在。启动它即可查看；在你点击“连接”之前 VPN 保持关闭。';

  @override
  String get startLightWarp => '启动 LightWarp';

  @override
  String get engineOutput => 'LightWarp 最后的输出';
}
