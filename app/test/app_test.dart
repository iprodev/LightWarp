import 'package:flutter_test/flutter_test.dart';
import 'package:lightwarp_app/src/api.dart';
import 'package:lightwarp_app/src/app.dart';
import 'package:lightwarp_app/src/engine.dart';
import 'package:lightwarp_app/src/pages/settings.dart';
import 'package:lightwarp_app/src/servers.dart';
import 'package:lightwarp_app/src/state.dart';
import 'package:material_ui/material_ui.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// A LightWarp API with two tunnels and one account, without any network.
class FakeApi extends ApiClient {
  FakeApi(super.endpoint, this.patches, [this.up]);
  final List<Map<String, Object?>> patches;

  /// Whether the engine answers (null: always).
  final bool Function()? up;

  bool get _down => up != null && !up!();

  @override
  Future<Status> status() async {
    if (_down) throw ApiException('connection refused', down: true);
    return _status();
  }

  // Nothing listens while the engine is off: the client falls back to
  // [offline] (the engine binary).
  @override
  Future<dynamic> send(
    String method,
    String path, {
    Map<String, String>? query,
    Object? json,
    String? body,
    Duration timeout = const Duration(seconds: 20),
  }) async => throw ApiException('connection refused', down: _down);

  Future<Status> _status() async => Status.fromJson({
    'version': 'v0.4.0',
    'uptime': '1h2m3s',
    'count': 2,
    'healthy': 1,
    'rss_bytes': 20000000,
    'client_conns': 3,
    'transport': 'wireguard',
    'pool_socks': '127.0.0.1:40000',
    'pool_http': '127.0.0.1:41000',
    'unique_exit_ips': 1,
    'slots': [
      {
        'index': 1,
        'socks': '127.0.0.1:40001',
        'state': 'up',
        'healthy': true,
        'checked': true,
        'account': 'abcd1234',
        'transport': 'wireguard',
        'exit_ip': '104.28.1.2',
        'colo': 'FRA',
        'country': 'DE',
        'latency_ms': 42,
        'rx_bytes': 1048576,
        'tx_bytes': 2048,
      },
      {
        'index': 2,
        'socks': '127.0.0.1:40002',
        'state': 'down',
        'healthy': false,
        'checked': true,
        'error': 'no handshake',
      },
    ],
  });

  @override
  Future<Info> info() async => Info.fromJson({
    'version': 'v0.4.0',
    'os': 'linux',
    'arch': 'amd64',
    'config_path': '/etc/lightwarp/config.yaml',
    'config_writable': true,
    'can_restart': true,
  });

  @override
  Future<ProxyLinks> export({String? host}) async => ProxyLinks.fromJson({
    'pool_socks': 'socks5://127.0.0.1:40000',
    'pool_http': 'http://127.0.0.1:41000',
    'proxies': [
      {'slot': 1, 'type': 'socks5', 'url': 'socks5://127.0.0.1:40001', 'healthy': true},
    ],
  });

  @override
  Future<List<Account>> accounts() async => _down
      ? super.accounts()
      : [
          Account.fromJson({
            'index': 1,
            'id': 'abcd1234',
            'type': 'free',
            'tunnel': 'wireguard',
            'state': 'ok',
            'slot': 1,
          }),
        ];

  @override
  Future<List<Account>> register(int count, {String license = ''}) async =>
      _down ? super.register(count, license: license) : [];

  @override
  Future<ConfigFile> config() async => _down ? super.config() : ConfigFile.fromJson(configJson);

  @override
  Future<ReloadResult> patchConfig(Map<String, Object?> values) async {
    if (_down) return super.patchConfig(values);
    patches.add(values);
    return ReloadResult.fromJson({
      'changed': ['tunnel'],
      'restart_required': [],
    });
  }
}

const configJson = {
  'path': '/etc/lightwarp/config.yaml',
  'writable': true,
  'yaml': 'count: 2\n',
  'values': {
    'count': 2,
    'listen': '127.0.0.1',
    'auth': {'username': '', 'password': ''},
    'pool': {'socks': '127.0.0.1:40000', 'http': '127.0.0.1:41000', 'strategy': 'round_robin'},
    'tunnel': {
      'transport': 'wireguard',
      'ip_preference': 'auto',
      'endpoints': [],
      'noise': {'count': 0},
    },
    'unique_ip': {'enabled': false},
  },
};

/// The engine on this device, without a binary: Android's VPN when
/// [wholeDevice], else a desktop with the system proxy.
class FakeEngine extends LocalEngine {
  FakeEngine({required this.wholeDevice});
  @override
  final bool wholeDevice;
  bool running = false, deny = false;
  VpnState vpn = VpnState.off;
  final calls = <String>[];

  @override
  Future<Server> prepare() async =>
      Server(id: Server.localId, name: '', host: '127.0.0.1', port: 1, token: 't', local: true);
  @override
  Future<String> binary() async => 'lightwarp';
  @override
  Future<void> launch(String config) async {
    calls.add('start');
    running = true;
  }

  @override
  Future<String> configPath() async => '/tmp/config.yaml';
  @override
  Future<void> stop({int? pid}) async {
    calls.add('stop');
    running = false;
    vpn = VpnState.off;
  }

  @override
  Future<bool> isRunning() async => running;
  @override
  Future<String> lastError() async => '';
  @override
  List<String> get modes => wholeDevice ? const ['vpn', 'proxy'] : const ['vpn', 'system', 'proxy'];

  @override
  Future<void> connect(String mode) async {
    calls.add('connect $mode');
    if (deny) throw VpnDenied();
    if (mode == 'vpn') running = true; // the VPN starts the engine too
    vpn = VpnState.on;
    if (wholeDevice) onVpn?.call(VpnState.on, '');
  }

  @override
  Future<void> disconnect(String mode) async {
    calls.add('disconnect $mode');
    vpn = VpnState.off;
  }

  @override
  Future<VpnState> vpnState() async => vpn;

  /// `lightwarp manage` requests answered while the engine is off.
  final managed = <String>[];

  @override
  Future<dynamic> manage(List<String> args, {String? input}) async {
    managed.add([...args, ?input].join(" "));
    return switch (args.first) {
      'accounts' => [
        {'index': 1, 'id': 'off12345', 'type': 'free', 'tunnel': 'wireguard', 'state': 'ok'},
      ],
      'register' => {
        'added': [
          {'index': 2, 'id': 'new12345', 'type': 'free', 'tunnel': 'wireguard', 'state': 'ok'},
        ],
      },
      'config' => configJson,
      'config-patch' => {'changed': null},
      _ => throw ApiException('unexpected ${args.first}', status: 400),
    };
  }
}

Future<AppState> startLocal(WidgetTester tester, FakeEngine engine) async {
  SharedPreferences.setMockInitialValues({});
  final state = AppState(engine: engine, newClient: (e) => FakeApi(e, [], () => engine.running));
  await tester.runAsync(state.load);
  await tester.pumpWidget(LightWarpApp(state: state));
  await tester.pumpAndSettle();
  return state;
}

/// Lets the app's polling (half-second steps) run.
Future<void> settle(WidgetTester tester) async {
  for (var i = 0; i < 6; i++) {
    await tester.pump(const Duration(milliseconds: 500));
  }
  await tester.pumpAndSettle();
}

Future<AppState> startApp(WidgetTester tester, List<Map<String, Object?>> patches, {Locale? locale}) async {
  SharedPreferences.setMockInitialValues({});
  final state = AppState(noEngine: true, newClient: (e) => FakeApi(e, patches));
  await tester.runAsync(() async {
    await state.load();
    await state.addServer(Server(id: 's1', name: 'vps-1', host: '127.0.0.1', port: 9090, token: 't'));
  });
  state.locale = locale;
  await tester.pumpWidget(LightWarpApp(state: state));
  await tester.pumpAndSettle();
  return state;
}

void main() {
  final patches = <Map<String, Object?>>[];
  setUp(patches.clear);

  // A phone-sized screen: bottom navigation.
  void phone(WidgetTester tester) {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 3;
    addTearDown(tester.view.reset);
  }

  testWidgets('dashboard shows health and proxy addresses', (tester) async {
    final state = await startApp(tester, patches);
    expect(find.text('vps-1'), findsOneWidget);
    expect(find.text('1 of 2 tunnels working'), findsOneWidget);
    expect(find.text('socks5://127.0.0.1:40000'), findsOneWidget);
    expect(find.text('http://127.0.0.1:41000'), findsOneWidget);
    state.dispose();
  });

  testWidgets('tunnels and accounts', (tester) async {
    final state = await startApp(tester, patches);
    await tester.tap(find.text('Tunnels'));
    await tester.pumpAndSettle();
    expect(find.text('104.28.1.2'), findsOneWidget);
    expect(find.text('no handshake'), findsOneWidget);

    await tester.tap(find.text('Accounts'));
    await tester.pumpAndSettle();
    expect(find.text('abcd1234'), findsOneWidget);
    expect(find.textContaining('in tunnel 1'), findsOneWidget);
    state.dispose();
  });

  testWidgets('settings send only what changed', (tester) async {
    phone(tester);
    final state = await startApp(tester, patches);
    await tester.tap(find.text('Settings'));
    await tester.pumpAndSettle();
    expect(find.text('Save'), findsNothing);
    await tester.scrollUntilVisible(
      find.text('MASQUE'),
      200,
      scrollable: find.descendant(of: find.byType(SettingsPage), matching: find.byType(Scrollable)).first,
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('MASQUE'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Save'));
    await tester.pumpAndSettle();
    expect(patches, [
      {'tunnel.transport': 'masque'},
    ]);
    state.dispose();
  });

  testWidgets('connect routes the whole phone through the VPN', (tester) async {
    phone(tester);
    final engine = FakeEngine(wholeDevice: true);
    final state = await startLocal(tester, engine);
    expect(find.text('Not connected'), findsOneWidget);
    expect(find.text('This device'), findsWidgets);
    await tester.tap(find.byTooltip('Connect'));
    await settle(tester);
    expect(engine.calls, ['connect vpn']);
    expect(find.text('Connected'), findsOneWidget);
    expect(find.text('All apps on this device go through WARP.'), findsOneWidget);
    expect(find.text('Tunnel 1'), findsOneWidget); // the tunnels in the home block

    await tester.tap(find.byTooltip('Disconnect'));
    await settle(tester);
    expect(engine.calls, ['connect vpn', 'disconnect vpn', 'stop']);
    expect(find.text('Not connected'), findsOneWidget);
    state.dispose();
  });

  testWidgets('a refused VPN request is explained', (tester) async {
    phone(tester);
    final engine = FakeEngine(wholeDevice: true)..deny = true;
    final state = await startLocal(tester, engine);
    await tester.tap(find.byTooltip('Connect'));
    await settle(tester);
    expect(find.text('Not connected'), findsOneWidget);
    expect(find.textContaining('Android did not allow the VPN'), findsOneWidget);
    state.dispose();
  });

  testWidgets('desktop VPN starts the engine with administrator rights', (tester) async {
    final engine = FakeEngine(wholeDevice: false);
    final state = await startLocal(tester, engine);
    expect(find.text('Whole device (VPN)'), findsOneWidget);
    expect(find.text('Asks for administrator permission when you connect.'), findsOneWidget);
    await tester.tap(find.byTooltip('Connect'));
    await settle(tester);
    expect(engine.calls, ['connect vpn']);
    expect(find.text('All apps on this device go through WARP.'), findsOneWidget);
    await tester.tap(find.byTooltip('Disconnect'));
    await settle(tester);
    expect(engine.calls, ['connect vpn', 'stop']);
    expect(find.text('Not connected'), findsOneWidget);
    state.dispose();
  });

  testWidgets('desktop without administrator permission explains the way out', (tester) async {
    final engine = FakeEngine(wholeDevice: false)..deny = true;
    final state = await startLocal(tester, engine);
    await tester.tap(find.byTooltip('Connect'));
    await settle(tester);
    expect(find.textContaining('Administrator permission was not given'), findsOneWidget);
    state.dispose();
  });

  testWidgets('desktop system proxy starts the engine, then sets the proxy', (tester) async {
    final engine = FakeEngine(wholeDevice: false);
    final state = await startLocal(tester, engine);
    await tester.tap(find.text('System proxy'));
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('Connect'));
    await settle(tester);
    expect(engine.calls, ['start', 'connect system']);
    expect(find.text('Browsers and apps that follow the system proxy go through WARP.'), findsOneWidget);
    await tester.tap(find.byTooltip('Disconnect'));
    await settle(tester);
    expect(engine.calls, ['start', 'connect system', 'disconnect system', 'stop']);
    state.dispose();
  });

  testWidgets('proxy only starts just the engine', (tester) async {
    phone(tester);
    final engine = FakeEngine(wholeDevice: true);
    final state = await startLocal(tester, engine);
    await tester.tap(find.text('Proxy only'));
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('Connect'));
    await settle(tester);
    expect(engine.calls, ['start']);
    expect(find.text('Only apps you set to use the proxy below go through WARP.'), findsOneWidget);
    await tester.scrollUntilVisible(find.text('socks5://127.0.0.1:40000'), 300);
    expect(find.text('socks5://127.0.0.1:40000'), findsOneWidget);
    state.dispose();
  });

  testWidgets('accounts and settings work while LightWarp is off', (tester) async {
    phone(tester);
    final engine = FakeEngine(wholeDevice: true);
    final state = await startLocal(tester, engine);
    await tester.tap(find.text('Accounts'));
    await tester.pumpAndSettle();
    expect(find.text('off12345'), findsOneWidget);
    expect(find.text('LightWarp is off'), findsNothing);
    expect(find.textContaining('refused'), findsNothing);

    await tester.tap(find.widgetWithText(FilledButton, 'Register'));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, 'Register').last);
    await tester.pumpAndSettle();
    expect(find.text('Accounts registered: 1.'), findsOneWidget);
    expect(engine.managed, containsAllInOrder(['accounts', 'register 1', 'accounts']));
    await tester.pump(const Duration(seconds: 5)); // the message goes away

    await tester.tap(find.text('Settings'));
    await tester.pumpAndSettle();
    expect(find.text('LightWarp is off'), findsNothing);
    await tester.scrollUntilVisible(
      find.text('MASQUE'),
      200,
      scrollable: find.descendant(of: find.byType(SettingsPage), matching: find.byType(Scrollable)).first,
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('MASQUE'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Save'));
    await tester.pumpAndSettle();
    expect(engine.managed, contains('config-patch {"tunnel.transport":"masque"}'));
    expect(find.text('Saved. LightWarp uses it from its next start.'), findsOneWidget);
    expect(engine.calls, isEmpty, reason: 'nothing started the engine');
    state.dispose();
  });

  testWidgets('pages that need LightWarp running offer to start it', (tester) async {
    phone(tester);
    final engine = FakeEngine(wholeDevice: true);
    final state = await startLocal(tester, engine);
    await tester.tap(find.text('Tunnels'));
    await tester.pumpAndSettle();
    expect(find.text('LightWarp is off'), findsOneWidget);
    expect(find.byTooltip('Try again'), findsNothing);
    await tester.tap(find.text('Start LightWarp'));
    await settle(tester);
    expect(engine.calls, ['start']);
    expect(engine.vpn, VpnState.off, reason: 'starting is not connecting');
    expect(find.text('LightWarp is off'), findsNothing);
    expect(find.text('104.28.1.2'), findsOneWidget);

    // Accounts now come from the running engine, with their tunnels.
    await tester.tap(find.text('Accounts'));
    await tester.pumpAndSettle();
    expect(find.text('abcd1234'), findsOneWidget);
    state.dispose();
  });

  testWidgets('a system proxy left behind by a crash is restored at start', (tester) async {
    final engine = FakeEngine(wholeDevice: false)..vpn = VpnState.on;
    final state = await startLocal(tester, engine);
    expect(engine.calls, ['disconnect system']);
    expect(state.vpn, VpnState.off);
    state.dispose();
  });

  for (final lang in ['en', 'fa', 'ckb', 'zh', 'ru']) {
    testWidgets('renders in $lang', (tester) async {
      phone(tester);
      final state = await startApp(tester, patches, locale: Locale(lang));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      final rtl = lang == 'fa' || lang == 'ckb';
      expect(
        Directionality.of(tester.element(find.byType(NavigationBar))),
        rtl ? TextDirection.rtl : TextDirection.ltr,
      );
      for (final tab in lang == 'en' ? <String>[] : ['Tunnels', 'Accounts', 'Settings']) {
        expect(find.text(tab), findsNothing, reason: '$tab is not translated');
      }
      // Every page fits a narrow phone in this language.
      for (final icon in [Icons.hub_outlined, Icons.key_outlined, Icons.tune_outlined]) {
        await tester.tap(find.descendant(of: find.byType(NavigationBar), matching: find.byIcon(icon)));
        await tester.pumpAndSettle();
        await tester.drag(find.byType(Scrollable).first, const Offset(0, -3000));
        await tester.pumpAndSettle();
        expect(tester.takeException(), isNull, reason: '$icon in $lang');
      }
      state.dispose();
    });
  }
}
