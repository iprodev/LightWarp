// The app against the real engine binary: the config it writes, the keys it
// reads back, starting, the API and stopping. Build the engine first with
// tool/build_engine.sh (or set LIGHTWARP_ENGINE); without it this skips.
@TestOn('linux || mac-os || windows')
library;

import 'dart:convert';
import 'dart:io';
import 'dart:math';

import 'package:flutter_test/flutter_test.dart';
import 'package:lightwarp_app/src/api.dart';
import 'package:lightwarp_app/src/engine.dart';

class _TmpEngine extends DesktopEngine {
  _TmpEngine(this.root, this.bin);
  final Directory root;
  final String bin;
  @override
  Future<Directory> dir() async => root;
  @override
  Future<String> binary() async => bin;
}

String? _engineBinary() {
  final env = Platform.environment['LIGHTWARP_ENGINE'];
  if (env != null && File(env).existsSync()) return env;
  final local = File('engine/${Platform.isWindows ? 'lightwarp.exe' : 'lightwarp'}');
  return local.existsSync() ? local.absolute.path : null;
}

void main() {
  final bin = _engineBinary();

  test(
    'prepare, start, API and stop with the real engine',
    () async {
      final root = await Directory.systemTemp.createTemp('lw-engine');
      addTearDown(() => root.delete(recursive: true));
      final engine = _TmpEngine(root, bin!);

      final server = await engine.prepare();
      expect(server.local, isTrue);
      expect(server.host, '127.0.0.1');
      expect(server.token, hasLength(32));
      final config = File('${root.path}/config.yaml').readAsStringSync();
      expect(config, contains('# '), reason: 'the commented sample is kept');
      expect(config, contains('token: ${server.token}'));
      expect(config, contains('strategy: sticky'));

      // No real WARP accounts in a test: tunnels stay pending.
      final r = await Process.run(await engine.binary(), [
        'config',
        'set',
        '-c',
        await engine.configPath(),
        'warp.auto_register=false',
        'count=1',
      ]);
      expect(r.exitCode, 0, reason: '${r.stderr}');
      expect(await engine.prepare(), isA<Object>(), reason: 'a second prepare keeps the file');

      await engine.start();
      expect(await engine.isRunning(), isTrue);
      final api = ApiClient(server.endpoint);
      addTearDown(api.close);
      Status? st;
      for (var i = 0; i < 40 && st == null; i++) {
        await Future<void>.delayed(const Duration(milliseconds: 250));
        try {
          st = await api.status();
        } on ApiException {
          // Not up yet.
        }
      }
      expect(st, isNotNull, reason: await engine.lastError());
      expect(st!.count, 1);
      expect(st.vpn, isNull);
      final info = await api.info();
      expect(info.canRestart, Platform.isWindows ? isFalse : isTrue);
      final cfg = await api.config();
      expect(cfg.get('pool.socks'), isNotEmpty);
      expect(await engine.vpnState(), VpnState.off);

      await engine.stop();
      expect(await engine.isRunning(), isFalse);
      await expectLater(api.status(), throwsA(isA<ApiException>()));
    },
    skip: bin == null ? 'no engine binary (tool/build_engine.sh)' : false,
    timeout: const Timeout(Duration(minutes: 1)),
  );

  test(
    'accounts and settings while the engine is off',
    () async {
      final root = await Directory.systemTemp.createTemp('lw-offline');
      addTearDown(() => root.delete(recursive: true));
      final engine = _TmpEngine(root, bin!);
      final server = await engine.prepare();
      final api = ApiClient(server.endpoint)..offline = engine.manage;
      addTearDown(api.close);

      await expectLater(api.status(), throwsA(isA<ApiException>().having((e) => e.down, 'down', isTrue)));
      expect(await api.accounts(), isEmpty);

      final cfg = await api.config();
      expect(cfg.path, await engine.configPath());
      expect(cfg.editable, isTrue);
      expect(cfg.get('count'), 2);
      await api.patchConfig({'count': 3, 'warp.auto_register': false});
      expect(File(cfg.path).readAsStringSync(), contains('count: 3'));
      expect((await api.config()).get('count'), 3);
      await expectLater(
        api.patchConfig({'count': 0}),
        throwsA(isA<ApiException>().having((e) => e.status, 'status', 400)),
      );

      // A WireGuard file, imported without Cloudflare.
      String key() => base64.encode(List.generate(32, (_) => Random().nextInt(256)));
      final res = await api.importAccounts(
        '[Interface]\nPrivateKey = ${key()}\nAddress = 172.16.0.2/32\n\n'
        '[Peer]\nPublicKey = ${key()}\nEndpoint = 162.159.192.1:2408\nAllowedIPs = 0.0.0.0/0\n',
      );
      expect(res.added, hasLength(1));
      final accounts = await api.accounts();
      expect(accounts.single.id, res.added.single.id);
      expect(accounts.single.slot, 0, reason: 'no tunnels while off');

      await expectLater(api.removeAccount('9'), throwsA(isA<ApiException>().having((e) => e.status, 'status', 400)));
      await api.removeAccount(accounts.single.id);
      expect(await api.accounts(), isEmpty);
      expect(await engine.isRunning(), isFalse, reason: 'nothing started the engine');
    },
    skip: bin == null ? 'no engine binary (tool/build_engine.sh)' : false,
    timeout: const Timeout(Duration(minutes: 1)),
  );
}
