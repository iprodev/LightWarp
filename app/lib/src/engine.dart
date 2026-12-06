// The LightWarp engine on this device: the Go binary shipped with the app.
// Desktop apps run it as a child process; on Android a foreground service
// runs it so it keeps working in the background.
//
// "Connect" sends this device's traffic through the engine: on Android a
// VPN whose packets the engine relays through its WARP tunnels, on desktops
// the system proxy pointed at the engine's rotating HTTP port.
import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:math';

import 'package:crypto/crypto.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:path_provider/path_provider.dart';

import 'api.dart';
import 'servers.dart';

class EngineException implements Exception {
  EngineException(this.message);
  final String message;
  @override
  String toString() => message;
}

/// The user turned down Android's VPN request.
class VpnDenied implements Exception {}

enum VpnState { off, connecting, on }

VpnState _vpnState(Object? s) => VpnState.values.firstWhere((v) => v.name == s, orElse: () => VpnState.off);

abstract class LocalEngine {
  /// The engine for this platform, or null where the app can only manage
  /// remote servers.
  static LocalEngine? forPlatform() {
    if (Platform.isAndroid) return AndroidEngine();
    if (Platform.isLinux || Platform.isWindows || Platform.isMacOS) {
      return DesktopEngine();
    }
    return null;
  }

  /// Called when the engine stops on its own (crash, killed).
  void Function()? onExit;

  /// Called when the device's connection changes on its own (Android: the
  /// VPN came up, failed or was taken over by another VPN).
  void Function(VpnState state, String error)? onVpn;

  /// Whether 'vpn' is Android's VPN (the engine and the VPN start together
  /// in a service) rather than the desktop TUN device.
  bool get wholeDevice;

  /// The ways [connect] can work here, the default first: 'vpn' (the whole
  /// device), 'system' (the desktop's system proxy), 'proxy' (only the
  /// proxies, nothing else changes).
  List<String> get modes;

  /// Sends this device's traffic through the engine. 'system' needs the
  /// engine running first; 'vpn' starts the engine itself (on desktops with
  /// administrator rights).
  Future<void> connect(String mode);

  /// Undoes [connect] ('vpn' also stops the engine on desktops).
  Future<void> disconnect(String mode);

  /// Whether this device is connected right now (also after the app was
  /// closed and opened again): Android's VPN, or a system proxy LightWarp
  /// set and did not restore.
  Future<VpnState> vpnState();

  Future<String> binary();

  /// Starts the engine with this config file.
  @protected
  Future<void> launch(String config);
  Future<void> stop({int? pid});
  Future<bool> isRunning();

  /// The last lines the engine wrote before it stopped.
  Future<String> lastError();

  Future<Directory> dir() async {
    final base = await getApplicationSupportDirectory();
    final d = Directory('${base.path}${Platform.pathSeparator}engine');
    await d.create(recursive: true);
    return d;
  }

  Future<String> configPath() async => '${(await dir()).path}${Platform.pathSeparator}config.yaml';

  Future<ProcessResult> _run(List<String> args) async {
    final r = await Process.run(await binary(), args, stdoutEncoding: utf8, stderrEncoding: utf8);
    if (r.exitCode != 0) {
      throw EngineException('${(r.stderr as String).trim()} (exit ${r.exitCode})');
    }
    return r;
  }

  Future<String> _get(String config, String key) async =>
      ((await _run(['config', 'get', '-c', config, key])).stdout as String).trim();

  /// Writes the engine's config on first use (the commented sample with a
  /// data directory, a free API port on loopback and a random token) and
  /// returns how to reach its API. A personal VPN gets two tunnels (one
  /// spare) and the sticky strategy: everything this device sends comes
  /// from one address, so it keeps one exit IP, like a normal VPN, and
  /// moves to the spare when that tunnel fails.
  Future<Server> prepare() async {
    final config = await configPath();
    final file = File(config);
    if (!await file.exists()) {
      final sample = (await _run(['config'])).stdout as String;
      await file.writeAsString(sample, flush: true);
      final d = await dir();
      await _run([
        'config',
        'set',
        '-c',
        config,
        'data_dir=${d.path}${Platform.pathSeparator}data',
        'api.listen=127.0.0.1:${await _freePort()}',
        'api.token=${_randomToken()}',
        'count=2',
        'pool.strategy=sticky',
      ]);
    }
    final listen = await _get(config, 'api.listen');
    final token = await _get(config, 'api.token');
    final tls = await _get(config, 'api.tls') == 'true';
    final i = listen.lastIndexOf(':');
    if (i < 0) throw EngineException('api.listen is empty in $config');
    var host = listen.substring(0, i).replaceAll('[', '').replaceAll(']', '');
    if (host.isEmpty || host == '0.0.0.0') host = '127.0.0.1';
    if (host == '::') host = '::1';
    var fp = '';
    if (tls) {
      final data = await _get(config, 'data_dir');
      fp = await _certFingerprint('$data${Platform.pathSeparator}api-cert.pem');
    }
    return Server(
      id: Server.localId,
      name: '',
      host: host,
      port: int.parse(listen.substring(i + 1)),
      tls: tls,
      token: token,
      fingerprint: fp,
      local: true,
    );
  }

  Future<void> start() async => launch(await configPath());

  /// Runs the network checks with the engine binary itself, for when the
  /// engine is not running (or cannot start) and its API is not there.
  Future<List<DoctorResult>> doctor() async {
    final r = await Process.run(
      await binary(),
      ['doctor', '--json', '-c', await configPath()],
      stdoutEncoding: utf8,
      stderrEncoding: utf8,
    ).timeout(const Duration(seconds: 120));
    final out = (r.stdout as String).trim();
    // Exit code 1 only means a check failed; the JSON is still there.
    if (!out.startsWith('[')) {
      throw EngineException('${(r.stderr as String).trim()} (exit ${r.exitCode})');
    }
    return [for (final j in jsonDecode(out) as List) DoctorResult.fromJson(j as Map)];
  }

  /// Handles an account or settings request with the engine binary while
  /// the engine is off (`lightwarp manage`): the same JSON its API answers,
  /// and its errors as [ApiException]s with the API's status.
  Future<dynamic> manage(List<String> args, {String? input}) async {
    final p = await Process.start(await binary(), ['manage', '-c', await configPath(), ...args]);
    final out = p.stdout.transform(utf8.decoder).join();
    final err = p.stderr.transform(utf8.decoder).join();
    try {
      if (input != null) p.stdin.add(utf8.encode(input));
      await p.stdin.close();
    } on Exception {
      // It did not read stdin; the answer says what happened.
    }
    // Registering waits for Cloudflare, a few seconds per account.
    final code = await p.exitCode.timeout(
      const Duration(minutes: 10),
      onTimeout: () {
        p.kill();
        return -1;
      },
    );
    final text = (await out).trim();
    dynamic data;
    try {
      data = text.isEmpty ? null : jsonDecode(text);
    } on FormatException {
      data = null;
    }
    if (code == 0 && data != null) return data;
    if (data is Map && data['error'] is String) {
      throw ApiException(data['error'] as String, status: (data['status'] as num?)?.toInt() ?? 409);
    }
    final msg = (await err).trim();
    throw ApiException(
      msg.isEmpty ? 'lightwarp manage ${args.firstOrNull ?? ''} failed (exit $code)' : msg,
      status: 500,
    );
  }

  static Future<int> _freePort() async {
    final s = await ServerSocket.bind(InternetAddress.loopbackIPv4, 0);
    final port = s.port;
    await s.close();
    return port;
  }

  static String _randomToken() {
    final r = Random.secure();
    return List.generate(32, (_) => r.nextInt(16).toRadixString(16)).join();
  }

  static Future<String> _certFingerprint(String path) async {
    try {
      final pem = await File(path).readAsString();
      final b64 = pem.split('\n').where((l) => l.isNotEmpty && !l.startsWith('-----')).join();
      return sha256.convert(base64.decode(b64)).toString();
    } on Exception {
      return '';
    }
  }
}

class DesktopEngine extends LocalEngine {
  Process? _proc;
  final List<String> _tail = [];

  /// An engine started with administrator rights for the VPN. The app
  /// cannot signal it, so it is watched and stopped through its API, and
  /// it stops by itself when the app exits (--parent-pid).
  bool _elevated = false;
  DateTime _elevatedAt = DateTime(0);
  Server? _local;

  @override
  Future<String> binary() async {
    final name = Platform.isWindows ? 'lightwarp.exe' : 'lightwarp';
    final exeDir = File(Platform.resolvedExecutable).parent.path;
    final sep = Platform.pathSeparator;
    final candidates = [
      ?Platform.environment['LIGHTWARP_ENGINE'],
      '$exeDir${sep}engine$sep$name',
      if (Platform.isMacOS) '$exeDir/../Resources/engine/$name',
    ];
    for (final c in candidates) {
      if (await File(c).exists()) return c;
    }
    // Development: a lightwarp binary on PATH.
    final which = await Process.run(Platform.isWindows ? 'where' : 'which', [name]);
    if (which.exitCode == 0) {
      return (which.stdout as String).split('\n').first.trim();
    }
    throw EngineException('The LightWarp engine ($name) is missing from the app folder');
  }

  @override
  Future<Server> prepare() async => _local = await super.prepare();

  @override
  Future<void> launch(String config) async {
    if (_proc != null) return;
    _tail.clear();
    final p = await Process.start(
      await binary(),
      ['run', '-c', config],
      environment: {'LIGHTWARP_SUPERVISOR': 'app'},
      workingDirectory: (await dir()).path,
    );
    _watch(p);
  }

  void _watch(Process p) {
    _proc = p;
    // The log must be read, or the engine blocks once the pipe is full.
    p.stdout.drain<void>();
    p.stderr.transform(utf8.decoder).transform(const LineSplitter()).listen((l) {
      _tail.add(l);
      if (_tail.length > 30) _tail.removeAt(0);
    });
    unawaited(
      p.exitCode.then((_) {
        if (identical(_proc, p)) {
          _proc = null;
          _elevated = false;
          onExit?.call();
        }
      }),
    );
  }

  @override
  Future<void> stop({int? pid}) async {
    if (_elevated) {
      _elevated = false;
      final p = _proc;
      _proc = null;
      await _shutdownViaApi();
      if (p != null) await p.exitCode.timeout(const Duration(seconds: 5), onTimeout: () => -1);
      return;
    }
    final p = _proc;
    if (p == null) {
      // Started by an earlier run of the app.
      if (pid != null && pid > 0) Process.killPid(pid);
      return;
    }
    _proc = null;
    p.kill();
    try {
      await p.exitCode.timeout(const Duration(seconds: 5));
    } on TimeoutException {
      p.kill(ProcessSignal.sigkill);
    }
  }

  Future<bool> _apiAnswers() async {
    final local = _local;
    if (local == null) return false;
    final c = ApiClient(local.endpoint);
    try {
      await c.status();
      return true;
    } on ApiException {
      return false;
    } finally {
      c.close();
    }
  }

  Future<void> _shutdownViaApi() async {
    final local = _local;
    if (local == null) return;
    final c = ApiClient(local.endpoint);
    try {
      await c.shutdown();
      // The VPN is taken down before the API stops answering.
      for (var i = 0; i < 40 && await _apiAnswers(); i++) {
        await Future<void>.delayed(const Duration(milliseconds: 250));
      }
    } on ApiException {
      // Already gone.
    } finally {
      c.close();
    }
  }

  @override
  Future<bool> isRunning() async {
    if (!_elevated) return _proc != null;
    if (_proc != null) return true; // pkexec runs the engine in place
    if (await _logSaysStopped()) {
      _elevated = false;
      return false;
    }
    // Starting takes a while after the password prompt.
    if (DateTime.now().difference(_elevatedAt) < const Duration(seconds: 90)) return true;
    return _apiAnswers();
  }

  Future<String> _logPath() async => '${(await dir()).path}${Platform.pathSeparator}engine.log';

  Future<List<String>> _logTail() async {
    try {
      final lines = await File(await _logPath()).readAsLines();
      return lines.length > 30 ? lines.sublist(lines.length - 30) : lines;
    } on Exception {
      return [];
    }
  }

  Future<bool> _logSaysStopped() async => (await _logTail()).any((l) => l.contains('msg="LightWarp stopped"'));

  @override
  Future<String> lastError() async {
    if (_tail.isNotEmpty) return _tail.join('\n');
    final log = await _logTail();
    final errors = log.where((l) => l.contains('level=ERROR')).toList();
    return (errors.isNotEmpty ? errors : log).join('\n');
  }

  @override
  bool get wholeDevice => false;

  @override
  List<String> get modes => const ['vpn', 'system', 'proxy'];

  /// The pool's address as this machine reaches it (0.0.0.0 -> 127.0.0.1).
  static String _reachable(String listen) {
    final i = listen.lastIndexOf(':');
    if (i < 0) return '';
    var host = listen.substring(0, i);
    final port = listen.substring(i + 1);
    if (host.isEmpty || host == '0.0.0.0') host = '127.0.0.1';
    if (host == '[::]' || host == '::') host = '[::1]';
    return '$host:$port';
  }

  @override
  Future<void> connect(String mode) async {
    if (mode == 'vpn') return _startVpn();
    final config = await configPath();
    final http = _reachable(await _get(config, 'pool.http'));
    if (http.isEmpty) {
      throw EngineException('pool.http is turned off in the settings; the system proxy needs it');
    }
    final socks = _reachable(await _get(config, 'pool.socks'));
    await _run([
      'sysproxy',
      'on',
      '--http',
      http,
      if (socks.isNotEmpty) ...['--socks', socks],
    ]);
  }

  @override
  Future<void> disconnect(String mode) async {
    if (mode == 'vpn') return stop();
    await _run(['sysproxy', 'off']);
  }

  @override
  Future<VpnState> vpnState() async {
    try {
      final r = await _run(['sysproxy', 'status']);
      final st = jsonDecode(r.stdout as String) as Map<String, dynamic>;
      return st['ours'] == true ? VpnState.on : VpnState.off;
    } on Exception {
      return VpnState.off;
    }
  }

  /// Starts the engine with --tun, asking for administrator rights.
  Future<void> _startVpn() async {
    if (_proc != null || _elevated) await stop();
    _tail.clear();
    final bin = await binary();
    final config = await configPath();
    final log = await _logPath();
    try {
      await File(log).delete();
    } on FileSystemException {
      // No log yet.
    }
    final args = ['run', '-c', config, '--tun', '--parent-pid', '$pid', '--log-file', log];
    _elevatedAt = DateTime.now();
    if (Platform.isLinux) {
      if (await _isRoot()) {
        final p = await Process.start(bin, args, environment: {'LIGHTWARP_SUPERVISOR': 'app'});
        _elevated = true;
        _watch(p);
        return;
      }
      final p = await Process.start('pkexec', [bin, ...args]);
      _elevated = true;
      _watch(p);
      // pkexec answers 126/127 when the password prompt is dismissed.
      final code = await p.exitCode.timeout(const Duration(seconds: 2), onTimeout: () => 0);
      if (code == 126 || code == 127) throw VpnDenied();
      return;
    }
    if (Platform.isMacOS) {
      final cmd = '${[bin, ...args].map(_sh).join(' ')} >/dev/null 2>&1 &';
      final script =
          'do shell script "${cmd.replaceAll('\\', '\\\\').replaceAll('"', '\\"')}" with administrator privileges';
      final r = await Process.run('osascript', ['-e', script]);
      if (r.exitCode != 0) {
        if ('${r.stderr}'.contains('-128')) throw VpnDenied(); // canceled
        throw EngineException('${r.stderr}'.trim());
      }
      _elevated = true;
      return;
    }
    if (Platform.isWindows) {
      final argList = args.map((a) => '"${a.replaceAll('"', '\\"')}"').join(' ');
      final command =
          "Start-Process -FilePath ${_ps(bin)} -ArgumentList ${_ps(argList)} -Verb RunAs -WindowStyle Hidden";
      final r = await Process.run('powershell', ['-NoProfile', '-NonInteractive', '-Command', command]);
      if (r.exitCode != 0) {
        if ('${r.stderr}'.toLowerCase().contains('canceled')) throw VpnDenied();
        throw EngineException('${r.stderr}'.trim());
      }
      _elevated = true;
      return;
    }
    throw EngineException('The VPN is not supported on this system');
  }

  static Future<bool> _isRoot() async {
    try {
      final r = await Process.run('id', ['-u']);
      return '${r.stdout}'.trim() == '0';
    } on Exception {
      return false;
    }
  }

  /// Quotes for sh.
  static String _sh(String s) => "'${s.replaceAll("'", "'\\''")}'";

  /// Quotes for PowerShell.
  static String _ps(String s) => "'${s.replaceAll("'", "''")}'";
}

class AndroidEngine extends LocalEngine {
  AndroidEngine() {
    _channel.setMethodCallHandler((call) async {
      switch (call.method) {
        case 'exited':
          onExit?.call();
        case 'vpn':
          onVpn?.call(_vpnState(call.arguments), '');
        case 'vpnError':
          onVpn?.call(VpnState.off, '${call.arguments}');
      }
    });
  }

  static const _channel = MethodChannel('lightwarp/engine');

  @override
  Future<String> binary() async => await _channel.invokeMethod<String>('binaryPath') ?? '';

  @override
  Future<void> launch(String config) async {
    try {
      await _channel.invokeMethod('start', {'config': config});
    } on PlatformException catch (e) {
      throw EngineException(e.message ?? e.code);
    }
  }

  @override
  Future<void> stop({int? pid}) async => _channel.invokeMethod('stop');

  @override
  Future<bool> isRunning() async => await _channel.invokeMethod<bool>('isRunning') ?? false;

  @override
  Future<String> lastError() async => await _channel.invokeMethod<String>('lastError') ?? '';

  @override
  bool get wholeDevice => true;

  @override
  List<String> get modes => const ['vpn', 'proxy'];

  @override
  Future<void> connect(String mode) async {
    if (await _channel.invokeMethod<bool>('vpnPrepare') != true) throw VpnDenied();
    try {
      await _channel.invokeMethod('connect', {'config': await configPath()});
    } on PlatformException catch (e) {
      throw EngineException(e.message ?? e.code);
    }
  }

  @override
  Future<void> disconnect(String mode) async => _channel.invokeMethod('disconnect');

  @override
  Future<VpnState> vpnState() async => _vpnState(await _channel.invokeMethod<String>('vpnState'));
}
