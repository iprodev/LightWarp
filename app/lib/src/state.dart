// App-wide state: the servers, the one being managed, its live status and
// the engine on this device.
import 'dart:async';

import 'package:material_ui/material_ui.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'api.dart';
import 'engine.dart';
import 'servers.dart';

enum EngineState { unknown, stopped, starting, running, stopping }

class AppState extends ChangeNotifier {
  AppState({LocalEngine? engine, ServerStore? store, bool noEngine = false, ApiClient Function(Endpoint)? newClient})
    : engine = noEngine ? null : engine ?? LocalEngine.forPlatform(),
      _store = store ?? ServerStore(),
      newClient = newClient ?? ApiClient.new;

  final LocalEngine? engine;

  /// Makes API clients (tests swap in fakes).
  final ApiClient Function(Endpoint) newClient;
  final ServerStore _store;

  List<Server> servers = [];
  Server? current;
  ApiClient? client;

  Status? status;
  Info? info;

  /// Why the last status poll failed ('' = it worked).
  String error = '';
  bool loaded = false;

  EngineState engineState = EngineState.unknown;
  String engineError = '';

  /// Whether this device's traffic goes through the engine (VPN or system
  /// proxy) and why the last attempt failed ('denied' = no VPN permission).
  VpnState vpn = VpnState.off;
  String vpnError = '';

  /// What Connect does: 'vpn' (the whole device), 'system' (the desktop's
  /// system proxy) or 'proxy' (only the proxies).
  String connectMode = 'vpn';

  Locale? locale;
  ThemeMode themeMode = ThemeMode.system;
  bool autostart = false;

  Timer? _timer;
  bool _polling = false;
  bool _disposed = false;

  bool get hasEngine => engine != null;
  bool get isLocal => current?.local ?? false;
  bool get connected => status != null && error.isEmpty;
  Server? get localServer => servers.where((s) => s.local).firstOrNull;

  /// The engine on this device is selected but not running: pages that need
  /// its API offer to start it instead of showing a network error.
  bool get localOff => isLocal && !connected && engineState != EngineState.running;

  /// The state of the big Connect button. It reads "connected" only once
  /// a tunnel works; before that the button keeps spinning.
  VpnState get link {
    final working = (status?.healthy ?? 0) > 0;
    if (connectMode == 'proxy') {
      return switch (engineState) {
        EngineState.running => working ? VpnState.on : VpnState.connecting,
        EngineState.starting => VpnState.connecting,
        _ => VpnState.off,
      };
    }
    if (vpn == VpnState.on && engineState == EngineState.running && working) return VpnState.on;
    if (vpn != VpnState.off || engineState == EngineState.starting) return VpnState.connecting;
    return VpnState.off;
  }

  Future<void> load() async {
    final prefs = await SharedPreferences.getInstance();
    final lang = prefs.getString('locale');
    locale = lang == null || lang.isEmpty ? null : Locale(lang);
    themeMode = ThemeMode.values.firstWhere((m) => m.name == prefs.getString('theme'), orElse: () => ThemeMode.system);
    autostart = prefs.getBool('connect_on_start') ?? false;
    connectMode = prefs.getString('connect_mode') ?? 'vpn';

    servers = await _store.load();
    final e = engine;
    if (e != null) {
      e.onExit = _engineExited;
      e.onVpn = _vpnChanged;
      try {
        final local = await e.prepare();
        servers.insert(0, local);
      } on Exception catch (err) {
        engineError = '$err';
      }
      if (!e.modes.contains(connectMode)) connectMode = e.modes.first;
      vpn = await e.vpnState();
    }
    final want = await _store.current();
    final pick = servers.where((s) => s.id == want).firstOrNull ?? servers.firstOrNull;
    loaded = true;
    if (pick != null) {
      await select(pick, save: false);
    } else {
      notifyListeners();
    }
    if (e != null && engineError.isEmpty) {
      final running = await e.isRunning() || (isLocal && await _answers());
      if (vpn == VpnState.on && !running && !e.wholeDevice) {
        // The app quit without restoring the system proxy.
        await _undoConnect('system');
      }
      if (autostart && !running) await connect();
    }
  }

  Future<bool> _answers() async {
    try {
      await client!.status();
      return true;
    } on ApiException {
      return false;
    }
  }

  Future<void> select(Server s, {bool save = true}) async {
    client?.close();
    current = s;
    client = newClient(s.endpoint);
    // Accounts and settings work while the engine here is off.
    if (s.local) client!.offline = engine?.manage;
    status = null;
    info = null;
    error = '';
    notifyListeners();
    if (save) await _store.setCurrent(s.id);
    await refresh();
    _startTimer();
  }

  void _startTimer() {
    _timer?.cancel();
    _timer = Timer.periodic(const Duration(seconds: 3), (_) => refresh());
  }

  /// Polling stops while the app is in the background.
  void setActive(bool active) {
    if (active) {
      _startTimer();
      refresh();
    } else {
      _timer?.cancel();
    }
  }

  Future<void> refresh() async {
    final c = client;
    if (c == null || _polling) return;
    _polling = true;
    try {
      final st = await c.status();
      if (!identical(c, client)) return;
      status = st;
      error = '';
      if (info == null) {
        try {
          info = await c.info();
        } on ApiException {
          // Older engines have no /api/info.
        }
      }
      if (isLocal && engineState != EngineState.stopping) {
        engineState = EngineState.running;
      }
    } on ApiException catch (e) {
      if (!identical(c, client)) return;
      error = e.message;
      status = null;
      final was = engineState;
      if (isLocal && engineState == EngineState.running) {
        engineState = await engine!.isRunning() ? EngineState.starting : EngineState.stopped;
      } else if (isLocal && engineState == EngineState.unknown) {
        engineState = EngineState.stopped;
      }
      // An engine that died without telling (one with administrator
      // rights): its VPN or system proxy is gone too.
      if (was == EngineState.running &&
          engineState == EngineState.stopped &&
          vpn == VpnState.on &&
          !engine!.wholeDevice) {
        await _undoConnect(connectMode);
      }
    } finally {
      _polling = false;
      if (!_disposed) notifyListeners();
    }
  }

  Future<void> startEngine() async {
    if (engine == null) return;
    engineState = EngineState.starting;
    engineError = '';
    notifyListeners();
    try {
      await engine!.start();
      // The API comes up within a second or two.
      for (var i = 0; i < 40 && engineState == EngineState.starting; i++) {
        await Future<void>.delayed(const Duration(milliseconds: 500));
        await refresh();
        if (connected) break;
      }
      if (!connected && engineState == EngineState.starting && !await engine!.isRunning()) {
        engineState = EngineState.stopped;
        engineError = await engine!.lastError();
      }
    } on Exception catch (e) {
      engineState = EngineState.stopped;
      engineError = '$e';
    }
    notifyListeners();
  }

  Future<void> stopEngine() async {
    if (engine == null) return;
    engineState = EngineState.stopping;
    notifyListeners();
    await engine!.stop(pid: info?.pid);
    engineState = EngineState.stopped;
    status = null;
    info = null;
    notifyListeners();
  }

  void _engineExited() async {
    if (engineState == EngineState.stopping) return;
    engineState = EngineState.stopped;
    engineError = await engine!.lastError();
    status = null;
    // A system proxy pointing at a dead port would cut this computer off.
    if (vpn != VpnState.off) await _undoConnect(connectMode);
    if (!_disposed) notifyListeners();
  }

  void _vpnChanged(VpnState s, String err) {
    vpn = s;
    if (err.isNotEmpty) vpnError = err;
    if (!_disposed) notifyListeners();
  }

  Future<void> _undoConnect(String mode) async {
    final e = engine;
    // The desktop VPN ends with its engine.
    if (e != null && !(mode == 'vpn' && !e.wholeDevice)) {
      try {
        await e.disconnect(mode);
      } on Exception catch (err) {
        vpnError = '$err';
      }
    }
    vpn = VpnState.off;
  }

  /// The big button: starts the engine on this device and, unless the
  /// mode is 'proxy', sends the device's traffic through it.
  Future<void> connect() async {
    final e = engine;
    final local = localServer;
    if (e == null || local == null) return;
    vpnError = '';
    engineError = '';
    if (current?.id != local.id) await select(local);
    final mode = connectMode;
    try {
      if (mode == 'proxy') {
        await startEngine();
      } else if (mode == 'system') {
        if (!connected || engineState != EngineState.running) await startEngine();
        if (!connected) {
          if (engineError.isEmpty) engineError = 'LightWarp did not start';
          return;
        }
        vpn = VpnState.connecting;
        notifyListeners();
        await e.connect(mode);
        vpn = VpnState.on;
      } else {
        // The VPN: Android's service, or the engine with administrator
        // rights on desktops; either way the engine starts with it.
        if (!e.wholeDevice && (engineState == EngineState.running || await e.isRunning())) {
          await stopEngine();
        }
        vpn = VpnState.connecting;
        engineState = EngineState.starting;
        notifyListeners();
        await e.connect(mode);
        await _waitForEngine(seconds: e.wholeDevice ? 30 : 120);
        if (!e.wholeDevice) {
          if (connected) {
            vpn = VpnState.on;
          } else {
            vpn = VpnState.off;
            if (await e.isRunning()) await e.stop();
            engineState = EngineState.stopped;
            if (engineError.isEmpty) engineError = await e.lastError();
          }
        }
      }
    } on VpnDenied {
      vpn = VpnState.off;
      vpnError = 'denied';
      if (engineState == EngineState.starting) engineState = EngineState.stopped;
    } on Exception catch (err) {
      vpn = VpnState.off;
      vpnError = '$err';
      if (engineState == EngineState.starting && !await e.isRunning()) engineState = EngineState.stopped;
    } finally {
      if (!_disposed) notifyListeners();
    }
  }

  /// Turns the connection off and stops the engine.
  Future<void> disconnect() async {
    if (engine == null) return;
    if (vpn != VpnState.off) await _undoConnect(connectMode);
    await stopEngine();
  }

  /// Waits until the engine's API answers (or the engine gives up).
  Future<void> _waitForEngine({int seconds = 30}) async {
    for (var i = 0; i < seconds * 2 && !_disposed; i++) {
      await Future<void>.delayed(const Duration(milliseconds: 500));
      await refresh();
      if (connected) return;
      if (i > 4 && !await engine!.isRunning()) {
        engineState = EngineState.stopped;
        engineError = await engine!.lastError();
        return;
      }
    }
  }

  Future<void> setConnectMode(String mode) async {
    connectMode = mode;
    notifyListeners();
    await (await SharedPreferences.getInstance()).setString('connect_mode', mode);
  }

  /// Restarts LightWarp so settings that need it take effect.
  Future<void> restart() async {
    final c = client;
    if (c == null) return;
    if (isLocal && info?.canRestart != true && engine != null) {
      await stopEngine();
      await startEngine();
      return;
    }
    await c.restart();
    status = null;
    notifyListeners();
    for (var i = 0; i < 30; i++) {
      await Future<void>.delayed(const Duration(seconds: 1));
      await refresh();
      if (connected) break;
    }
    info = null;
    await refresh();
  }

  Future<void> addServer(Server s) async {
    servers.removeWhere((x) => x.id == s.id);
    servers.add(s);
    await _store.save(servers);
    await select(s);
  }

  Future<void> updateServer(Server s) async {
    await _store.save(servers);
    if (current?.id == s.id) await select(s);
    notifyListeners();
  }

  Future<void> removeServer(Server s) async {
    servers.removeWhere((x) => x.id == s.id);
    await _store.save(servers);
    if (current?.id == s.id) {
      final next = servers.firstOrNull;
      if (next != null) {
        await select(next);
      } else {
        client?.close();
        client = null;
        current = null;
        status = null;
      }
    }
    notifyListeners();
  }

  Future<void> setLocale(Locale? l) async {
    locale = l;
    notifyListeners();
    await (await SharedPreferences.getInstance()).setString('locale', l?.languageCode ?? '');
  }

  Future<void> setThemeMode(ThemeMode m) async {
    themeMode = m;
    notifyListeners();
    await (await SharedPreferences.getInstance()).setString('theme', m.name);
  }

  Future<void> setAutostart(bool v) async {
    autostart = v;
    notifyListeners();
    await (await SharedPreferences.getInstance()).setBool('connect_on_start', v);
  }

  /// Restores the system proxy and stops the engine when the desktop app
  /// quits.
  Future<void> shutdown() async {
    if (engine == null) return;
    if (vpn != VpnState.off && !engine!.wholeDevice) await _undoConnect(connectMode);
    if (await engine!.isRunning()) await engine!.stop();
  }

  @override
  void dispose() {
    _disposed = true;
    _timer?.cancel();
    client?.close();
    super.dispose();
  }
}

/// Makes the [AppState] available to every widget below it.
class AppScope extends InheritedNotifier<AppState> {
  const AppScope({super.key, required AppState state, required super.child}) : super(notifier: state);

  static AppState of(BuildContext context) => context.dependOnInheritedWidgetOfExactType<AppScope>()!.notifier!;

  /// Reads the state without rebuilding when it changes.
  static AppState read(BuildContext context) => context.getInheritedWidgetOfExactType<AppScope>()!.notifier!;
}
