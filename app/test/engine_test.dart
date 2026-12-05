// The app against the real engine binary: the config it writes, the keys it
// reads back, starting, the API and stopping. Build the engine first with
// tool/build_engine.sh (or set LIGHTWARP_ENGINE); without it this skips.
@TestOn('linux || mac-os || windows')
library;

import 'dart:io';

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
}
