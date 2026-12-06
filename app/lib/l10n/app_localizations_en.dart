// ignore: unused_import
import 'package:intl/intl.dart' as intl;

import 'app_localizations.dart';

// ignore_for_file: type=lint

/// The translations for English (`en`).
class LEn extends L {
  LEn([String locale = 'en']) : super(locale);

  @override
  String get tabHome => 'Home';

  @override
  String get tabTunnels => 'Tunnels';

  @override
  String get tabAccounts => 'Accounts';

  @override
  String get tabSettings => 'Settings';

  @override
  String get thisDevice => 'This device';

  @override
  String get thisDeviceHint => 'LightWarp runs inside this app';

  @override
  String get retry => 'Try again';

  @override
  String get copy => 'Copy';

  @override
  String get copied => 'Copied';

  @override
  String get cancel => 'Cancel';

  @override
  String get save => 'Save';

  @override
  String get apply => 'Apply';

  @override
  String get remove => 'Remove';

  @override
  String get edit => 'Edit';

  @override
  String get paste => 'Paste';

  @override
  String get done => 'Done';

  @override
  String get start => 'Start';

  @override
  String get stop => 'Stop';

  @override
  String get connect => 'Connect';

  @override
  String get connecting => 'Connecting…';

  @override
  String cannotReach(String error) {
    return 'Cannot reach LightWarp: $error';
  }

  @override
  String get wrongToken => 'The server refused the token. Copy the link again with: sudo lightwarp link';

  @override
  String get engineRunning => 'LightWarp is running';

  @override
  String get engineStopped => 'LightWarp is stopped';

  @override
  String get engineStarting => 'Starting…';

  @override
  String get engineStopping => 'Stopping…';

  @override
  String get allTunnelsWorking => 'All tunnels are working';

  @override
  String tunnelsWorking(int healthy, int count) {
    return '$healthy of $count tunnels working';
  }

  @override
  String get yourProxy => 'Your proxy';

  @override
  String get rotatingSocks => 'SOCKS5 (rotating)';

  @override
  String get rotatingHttp => 'HTTP (rotating)';

  @override
  String get perTunnelPorts => 'One port per tunnel';

  @override
  String perTunnelPortsHint(String ports) {
    return 'Ports $ports keep the same exit IP; see Tunnels for the links';
  }

  @override
  String get proxyOnlyOnServer =>
      'These ports accept connections only on the server itself. Turn on “Allow other devices” in Settings to use them from here.';

  @override
  String get androidProxyHint => 'Use it in apps that support a SOCKS5 or HTTP proxy, such as Telegram or Firefox.';

  @override
  String get copyAllLinks => 'Copy all proxy links';

  @override
  String get statDownloaded => 'Downloaded';

  @override
  String get statUploaded => 'Uploaded';

  @override
  String get statClients => 'Clients';

  @override
  String get statMemory => 'Memory';

  @override
  String get statExitIPs => 'Exit IPs';

  @override
  String tunnelsSummary(int healthy, int count, int unique) {
    return '$healthy/$count working · $unique exit IPs';
  }

  @override
  String get checkAll => 'Check all';

  @override
  String get duplicateIP => 'Same exit IP as another tunnel';

  @override
  String get stateUp => 'Running';

  @override
  String get stateStarting => 'Starting';

  @override
  String get statePending => 'Waiting for an account';

  @override
  String get stateDown => 'Not working';

  @override
  String tunnelN(int n) {
    return 'Tunnel $n';
  }

  @override
  String get exitIP => 'Exit IP';

  @override
  String get endpoint => 'Endpoint';

  @override
  String get account => 'Account';

  @override
  String get connections => 'Connections (active / total)';

  @override
  String get lastError => 'Last error';

  @override
  String get checkNow => 'Check now';

  @override
  String get checkNowHint => 'Test the tunnel and its exit IP';

  @override
  String get newEndpoint => 'New endpoint';

  @override
  String get newEndpointHint => 'Same account, another Cloudflare address; often a new exit IP';

  @override
  String get newAccount => 'New account';

  @override
  String get newAccountHint => 'Move this tunnel to a spare or new account';

  @override
  String get newAccountTitle => 'Use a new account?';

  @override
  String get newAccountMessage =>
      'The tunnel restarts with a spare account, or registers a new one. Its connections are interrupted.';

  @override
  String get addAccounts => 'Add';

  @override
  String get noAccounts => 'No accounts yet. Register one or import a file.';

  @override
  String get registerNew => 'Register new accounts';

  @override
  String get registerNewHint => 'Free WARP accounts from Cloudflare';

  @override
  String get howMany => 'How many';

  @override
  String get warpPlusKeyOptional => 'WARP+ key (optional)';

  @override
  String get registerRateHint => 'Cloudflare allows only a few registrations in a row; LightWarp waits between them.';

  @override
  String get register => 'Register';

  @override
  String registered(int n) {
    return 'Accounts registered: $n.';
  }

  @override
  String get importFile => 'Import a file';

  @override
  String get importFileHint => 'WireGuard .conf, wgcf-account.toml, MASQUE config.json or accounts.json';

  @override
  String get pasteConfig => 'Paste a config';

  @override
  String get pasteConfigHint => '[Interface]\nPrivateKey = …';

  @override
  String get import => 'Import';

  @override
  String imported(int n) {
    return 'Accounts imported: $n.';
  }

  @override
  String skippedEntries(int n) {
    return 'Broken entries skipped: $n.';
  }

  @override
  String get warpPlusKey => 'WARP+ key';

  @override
  String get warpPlusKeyHint => 'A key from the 1.1.1.1 app (Account → Key)';

  @override
  String licenseApplied(String type) {
    return 'Key applied; account type: $type';
  }

  @override
  String get applyWarpPlus => 'Apply a WARP+ key';

  @override
  String get copyId => 'Copy ID';

  @override
  String removeAccountTitle(String id) {
    return 'Remove account $id?';
  }

  @override
  String get removeAccountMessage => 'It is removed from this LightWarp.';

  @override
  String removeAccountInUse(int slot) {
    return 'Tunnel $slot uses it and moves to another account.';
  }

  @override
  String get alsoDeleteAtCloudflare => 'Also delete it at Cloudflare';

  @override
  String get free => 'Free';

  @override
  String get spare => 'spare';

  @override
  String inTunnel(int slot) {
    return 'in tunnel $slot';
  }

  @override
  String get accountBroken => 'broken';

  @override
  String get accountDisabled => 'disabled';

  @override
  String get sectionProxy => 'Proxy';

  @override
  String get sectionConnection => 'Connection to Cloudflare';

  @override
  String get sectionTools => 'Tools';

  @override
  String get sectionApp => 'App';

  @override
  String get readOnlyDefaults =>
      'LightWarp runs on built-in defaults (no config file), so settings cannot be changed here.';

  @override
  String readOnlyConfig(String path) {
    return 'LightWarp cannot write $path; settings are read-only.';
  }

  @override
  String get tunnelCount => 'Tunnels';

  @override
  String get tunnelCountHint => 'One WARP account and one port each';

  @override
  String get shareLocal => 'Allow other devices';

  @override
  String get shareRemote => 'Allow other devices';

  @override
  String get shareHint =>
      'Proxy ports listen on all addresses, not only on this machine. Needs a username and password.';

  @override
  String get username => 'Username';

  @override
  String get password => 'Password';

  @override
  String get passwordHint => 'For the proxy ports; empty = no login';

  @override
  String get sharedNeedsPassword => 'Set a username and password before allowing other devices.';

  @override
  String get rotation => 'Rotation';

  @override
  String get rotationRoundRobin => 'In turn';

  @override
  String get rotationRandom => 'Random';

  @override
  String get rotationLeastConn => 'Least busy';

  @override
  String get rotationSticky => 'Same tunnel per client';

  @override
  String get transportHint =>
      'WireGuard is faster and lighter; MASQUE (HTTP/3 on UDP 443) helps where WireGuard is blocked.';

  @override
  String get ipVersion => 'Exit IP version';

  @override
  String get ipAuto => 'Automatic';

  @override
  String get ipv6First => 'IPv6 first';

  @override
  String get ipv6Only => 'IPv6 only';

  @override
  String get uniqueIPs => 'Different exit IPs';

  @override
  String get uniqueIPsHint => 'Change tunnels that share an exit IP (best effort)';

  @override
  String get antiFilter => 'Anti-filtering noise';

  @override
  String get antiFilterHint => 'Send junk packets before each WireGuard handshake';

  @override
  String get endpoints => 'Custom endpoints';

  @override
  String get endpointsHint => 'One per line; empty = automatic';

  @override
  String get settingsSaved => 'Saved and applied';

  @override
  String get settingsSavedOffline => 'Saved. LightWarp uses it from its next start.';

  @override
  String get restartNeeded => 'Restart needed';

  @override
  String restartNeededMessage(String keys) {
    return 'Saved. These settings apply after a restart: $keys. Restart LightWarp now?';
  }

  @override
  String get restartNow => 'Restart';

  @override
  String get restarted => 'LightWarp restarted';

  @override
  String get restartLightWarp => 'Restart LightWarp';

  @override
  String get restartMessage => 'Open connections are interrupted for a few seconds.';

  @override
  String get doctor => 'Diagnostics';

  @override
  String get doctorHint => 'What blocks WARP on this network';

  @override
  String get doctorRunning => 'Checking clock, DNS, UDP, QUIC and the WARP API…';

  @override
  String get doctorAllGood => 'No problems found';

  @override
  String doctorWarnings(int warns) {
    return 'Warnings: $warns';
  }

  @override
  String doctorProblems(int fails, int warns) {
    return 'Problems: $fails, warnings: $warns';
  }

  @override
  String get runAgain => 'Run again';

  @override
  String get logs => 'Logs';

  @override
  String get followLogs => 'Follow new lines';

  @override
  String get editConfig => 'Edit config file';

  @override
  String get editConfigHint => 'All settings as YAML; checked before saving';

  @override
  String get discardChanges => 'Discard your changes?';

  @override
  String get discard => 'Discard';

  @override
  String get servers => 'Servers';

  @override
  String get addServer => 'Add server';

  @override
  String get editServer => 'Edit server';

  @override
  String get addServerHelp =>
      'To manage a LightWarp server, install it with --app (or run “sudo lightwarp link” on it) and paste the link here.';

  @override
  String removeServerTitle(String name) {
    return 'Remove $name from the app?';
  }

  @override
  String get pasteLinkHelp => 'Paste the link that “sudo lightwarp link” printed on the server.';

  @override
  String get serverLink => 'Server link';

  @override
  String get enterManually => 'Enter the details instead';

  @override
  String get serverName => 'Name';

  @override
  String get host => 'Address';

  @override
  String get port => 'API port';

  @override
  String get apiToken => 'API token';

  @override
  String get fingerprint => 'Certificate fingerprint (SHA-256)';

  @override
  String get hostPortRequired => 'Enter the address and the API port.';

  @override
  String get fingerprintRequired => 'TLS needs the 64-character certificate fingerprint.';

  @override
  String get welcome => 'Welcome to LightWarp';

  @override
  String get welcomeRemote => 'Add a LightWarp server to manage it from here.';

  @override
  String get language => 'Language';

  @override
  String get languageSystem => 'System';

  @override
  String get theme => 'Theme';

  @override
  String get themeSystem => 'System';

  @override
  String get themeLight => 'Light';

  @override
  String get themeDark => 'Dark';

  @override
  String get autostart => 'Connect when the app opens';

  @override
  String get about => 'About';

  @override
  String get aboutText => 'A light pool of SOCKS5 and HTTP proxies over Cloudflare WARP.';

  @override
  String get appVersion => 'App version';

  @override
  String get engineVersion => 'LightWarp version';

  @override
  String get engineSystem => 'System';

  @override
  String get configFile => 'Config file';

  @override
  String get disconnect => 'Disconnect';

  @override
  String get stateOff => 'Not connected';

  @override
  String get stateOn => 'Connected';

  @override
  String get connectionMode => 'Connection mode';

  @override
  String get modeVpn => 'Whole device (VPN)';

  @override
  String get modeSystemProxy => 'System proxy';

  @override
  String get modeProxyOnly => 'Proxy only';

  @override
  String get onVpn => 'All apps on this device go through WARP.';

  @override
  String get onSystemProxy => 'Browsers and apps that follow the system proxy go through WARP.';

  @override
  String get onProxyOnly => 'Only apps you set to use the proxy below go through WARP.';

  @override
  String get offHint => 'Tap to connect through Cloudflare WARP.';

  @override
  String get vpnDenied => 'Android did not allow the VPN. Tap Connect and accept the request.';

  @override
  String connectFailed(String error) {
    return 'Could not connect: $error';
  }

  @override
  String vpnTraffic(String down, String up) {
    return 'This device: ↓ $down ↑ $up';
  }

  @override
  String get useThisDevice => 'Use WARP on this device';

  @override
  String get adminDenied =>
      'Administrator permission was not given, so the VPN did not start. “System proxy” connects without it.';

  @override
  String get vpnNeedsAdmin => 'Asks for administrator permission when you connect.';

  @override
  String accountsSummary(int count, int plus) {
    return '$count accounts · $plus WARP+';
  }

  @override
  String get haveWarpPlusKey => 'Have a WARP+ key?';

  @override
  String warpPlusPromo(int n) {
    return 'Put it on account #$n for more speed and steadier tunnels.';
  }

  @override
  String get settingsHint => 'Changes apply when you tap Save';

  @override
  String get engineOffTitle => 'LightWarp is off';

  @override
  String get engineOffHint =>
      'Tunnels and the live log exist only while LightWarp runs. Start it to see them; the VPN stays off until you tap Connect.';

  @override
  String get startLightWarp => 'Start LightWarp';

  @override
  String get engineOutput => 'LightWarp\'s last output';
}
