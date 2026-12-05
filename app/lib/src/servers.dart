// Saved servers: this device's own engine and remote LightWarp installs.
import 'dart:convert';
import 'dart:math';

import 'package:shared_preferences/shared_preferences.dart';

import 'api.dart';

class Server {
  Server({
    required this.id,
    required this.name,
    required this.host,
    required this.port,
    this.tls = false,
    this.token = '',
    this.fingerprint = '',
    this.local = false,
  });

  /// "local" for the engine on this device.
  final String id;
  String name;
  String host;
  int port;
  bool tls;
  String token;
  String fingerprint;
  final bool local;

  static const localId = 'local';

  Endpoint get endpoint => Endpoint(host: host, port: port, tls: tls, token: token, fingerprint: fingerprint);

  Map<String, Object> toJson() => {
    'id': id,
    'name': name,
    'host': host,
    'port': port,
    'tls': tls,
    'token': token,
    'fp': fingerprint,
  };

  factory Server.fromJson(Map j) => Server(
    id: '${j['id']}',
    name: '${j['name'] ?? ''}',
    host: '${j['host'] ?? ''}',
    port: j['port'] is int ? j['port'] as int : 9090,
    tls: j['tls'] == true,
    token: '${j['token'] ?? ''}',
    fingerprint: '${j['fp'] ?? ''}',
  );
}

/// Why a connection link could not be read.
class LinkError implements Exception {
  LinkError(this.message);
  final String message;
  @override
  String toString() => message;
}

/// Reads a link from `lightwarp link`:
/// lightwarp://HOST:PORT?token=..&tls=1&fp=..&name=..
/// Plain http(s)://HOST:PORT URLs work as well (token and fp as query).
Server parseLink(String text, {String? id}) {
  final raw = text.trim();
  final uri = Uri.tryParse(raw);
  if (uri == null || uri.host.isEmpty) {
    throw LinkError('Not a LightWarp link');
  }
  final q = uri.queryParameters;
  bool tls;
  switch (uri.scheme) {
    case 'lightwarp':
      tls = q['tls'] == '1' || q['tls'] == 'true';
    case 'https':
      tls = true;
    case 'http':
      tls = false;
    default:
      throw LinkError('Not a LightWarp link');
  }
  final fp = (q['fp'] ?? '').toLowerCase().replaceAll(':', '');
  if (tls && !RegExp(r'^[0-9a-f]{64}$').hasMatch(fp)) {
    throw LinkError('The link has no certificate fingerprint (fp=)');
  }
  final port = uri.hasPort ? uri.port : 9090;
  final name = (q['name'] ?? '').trim();
  return Server(
    id: id ?? newServerId(),
    name: name.isNotEmpty ? name : uri.host,
    host: uri.host,
    port: port,
    tls: tls,
    token: q['token'] ?? '',
    fingerprint: fp,
  );
}

String newServerId() {
  final r = Random.secure();
  return List.generate(8, (_) => r.nextInt(16).toRadixString(16)).join();
}

/// Keeps remote servers in the app's preferences.
class ServerStore {
  static const _key = 'servers';
  static const _currentKey = 'current_server';

  Future<List<Server>> load() async {
    final prefs = await SharedPreferences.getInstance();
    final raw = prefs.getString(_key);
    if (raw == null) return [];
    try {
      return [for (final s in jsonDecode(raw) as List) Server.fromJson(s as Map)];
    } on FormatException {
      return [];
    }
  }

  Future<void> save(List<Server> servers) async {
    final prefs = await SharedPreferences.getInstance();
    await prefs.setString(
      _key,
      jsonEncode([
        for (final s in servers)
          if (!s.local) s.toJson(),
      ]),
    );
  }

  Future<String?> current() async => (await SharedPreferences.getInstance()).getString(_currentKey);

  Future<void> setCurrent(String id) async => (await SharedPreferences.getInstance()).setString(_currentKey, id);
}
