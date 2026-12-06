// Client for the LightWarp management API (see internal/api in the Go code).
import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:crypto/crypto.dart';

/// An error from the API or the connection, with a message for the user.
class ApiException implements Exception {
  ApiException(this.message, {this.status = 0, this.down = false});
  final String message;

  /// HTTP status; 0 when the server could not be reached.
  final int status;

  /// The request never got to LightWarp: nothing answered at its address
  /// (it is not running), so it is safe to send it another way.
  final bool down;

  bool get unreachable => status == 0;
  bool get unauthorized => status == 401 || status == 429;

  @override
  String toString() => message;
}

/// Where and how to reach a LightWarp API.
class Endpoint {
  const Endpoint({required this.host, required this.port, this.tls = false, this.token = '', this.fingerprint = ''});

  final String host;
  final int port;
  final bool tls;
  final String token;

  /// Lowercase hex SHA-256 of the server certificate (api.tls).
  final String fingerprint;

  Uri uri(String path, [Map<String, String>? query]) => Uri(
    scheme: tls ? 'https' : 'http',
    host: host,
    port: port,
    path: path,
    queryParameters: query == null || query.isEmpty ? null : query,
  );

  String get display => '${host.contains(':') ? '[$host]' : host}:$port';
}

/// SHA-256 fingerprint of a certificate, as `lightwarp link` prints it.
String certFingerprint(X509Certificate cert) => sha256.convert(cert.der).toString();

/// Runs `lightwarp manage ARGS` and returns its JSON (see LocalEngine).
typedef ManageRunner = Future<dynamic> Function(List<String> args, {String? input});

class ApiClient {
  ApiClient(this.endpoint) : _http = _makeClient(endpoint);

  final Endpoint endpoint;
  final HttpClient _http;

  /// Answers account and settings requests with the engine binary while
  /// LightWarp is off on this device, so those pages keep working without
  /// connecting. Set for the local server only.
  ManageRunner? offline;

  static HttpClient _makeClient(Endpoint e) {
    // No CA is trusted: every certificate goes to badCertificateCallback,
    // which accepts only the pinned one. A certificate from a public CA does
    // not get around the pin.
    final client = e.tls ? HttpClient(context: SecurityContext(withTrustedRoots: false)) : HttpClient();
    client.connectionTimeout = const Duration(seconds: 8);
    client.idleTimeout = const Duration(seconds: 20);
    client.findProxy = (_) => 'DIRECT';
    if (e.tls) {
      client.badCertificateCallback = (cert, host, port) =>
          e.fingerprint.isNotEmpty && certFingerprint(cert) == e.fingerprint.toLowerCase();
    }
    return client;
  }

  void close() => _http.close(force: true);

  /// Sends a request. With [manage] (the same request as `lightwarp
  /// manage` arguments, with [manageInput] or [body] on its stdin) and
  /// [offline] set, a LightWarp that is not running answers through the
  /// engine binary instead.
  Future<dynamic> _call(
    String method,
    String path, {
    Map<String, String>? query,
    Object? json,
    String? body,
    Duration timeout = const Duration(seconds: 20),
    List<String>? manage,
    String? manageInput,
  }) async {
    try {
      return await send(method, path, query: query, json: json, body: body, timeout: timeout);
    } on ApiException catch (e) {
      final run = offline;
      if (manage == null || run == null || !e.down) rethrow;
      return run(manage, input: manageInput ?? body);
    }
  }

  /// One HTTP request to the API (tests replace it).
  Future<dynamic> send(
    String method,
    String path, {
    Map<String, String>? query,
    Object? json,
    String? body,
    Duration timeout = const Duration(seconds: 20),
  }) async {
    try {
      final HttpClientRequest req;
      try {
        req = await _http.openUrl(method, endpoint.uri(path, query));
      } on SocketException catch (e) {
        throw ApiException(e.osError?.message ?? e.message, down: true);
      }
      if (endpoint.token.isNotEmpty) {
        req.headers.set(HttpHeaders.authorizationHeader, 'Bearer ${endpoint.token}');
      }
      if (json != null) {
        req.headers.contentType = ContentType.json;
        req.write(jsonEncode(json));
      } else if (body != null) {
        req.headers.contentType = ContentType.text;
        req.add(utf8.encode(body));
      }
      final resp = await req.close().timeout(timeout);
      final text = await resp.transform(utf8.decoder).join().timeout(timeout);
      dynamic data;
      if (text.isNotEmpty) {
        try {
          data = jsonDecode(text);
        } on FormatException {
          data = text;
        }
      }
      if (resp.statusCode >= 300) {
        var msg = 'HTTP ${resp.statusCode}';
        if (data is Map && data['error'] is String) {
          msg = data['error'] as String;
        } else if (data is String && data.trim().isNotEmpty) {
          msg = data.trim();
        }
        // A partial registration answers 409 with what was added.
        throw ApiException(msg, status: resp.statusCode);
      }
      return data;
    } on ApiException {
      rethrow;
    } on HandshakeException {
      throw ApiException('The server certificate does not match the saved fingerprint');
    } on TimeoutException {
      throw ApiException('The server did not answer in time');
    } on SocketException catch (e) {
      throw ApiException(e.osError?.message ?? e.message);
    } on HttpException catch (e) {
      throw ApiException(e.message);
    }
  }

  Future<Status> status() async => Status.fromJson(await _call('GET', '/api/status') as Map);

  Future<Info> info() async => Info.fromJson(await _call('GET', '/api/info') as Map);

  Future<Status> checkAll() async =>
      Status.fromJson(await _call('POST', '/api/check', timeout: const Duration(seconds: 90)) as Map);

  /// action is check, rotate or replace.
  Future<Slot> slotAction(int slot, String action) async =>
      Slot.fromJson(await _call('POST', '/api/slots/$slot/$action', timeout: const Duration(seconds: 90)) as Map);

  /// Proxy URLs with credentials; [host] replaces 0.0.0.0 in them.
  Future<ProxyLinks> export({String? host}) async =>
      ProxyLinks.fromJson(await _call('GET', '/api/export', query: {'format': 'json', 'host': ?host}) as Map);

  Future<List<Account>> accounts() async => [
    for (final a in await _call('GET', '/api/accounts', manage: ['accounts']) as List) Account.fromJson(a as Map),
  ];

  /// Registers [count] accounts; a partial result throws [RegisterError].
  Future<List<Account>> register(int count, {String license = ''}) async {
    try {
      final data = await _call(
        'POST',
        '/api/accounts',
        json: {'count': count, 'license': license},
        timeout: Duration(seconds: 60 + count * 50),
        manage: ['register', '$count', if (license.isNotEmpty) license],
      ) as Map;
      final added = [for (final a in data['added'] as List? ?? []) Account.fromJson(a as Map)];
      if (data['error'] is String) {
        throw RegisterError(data['error'] as String, added);
      }
      return added;
    } on ApiException catch (e) {
      if (e.status == 409) throw RegisterError(e.message, const []);
      rethrow;
    }
  }

  Future<ImportResult> importAccounts(String data) async => ImportResult.fromJson(
    await _call('POST', '/api/accounts/import', body: data, timeout: const Duration(seconds: 60), manage: ['import'])
        as Map,
  );

  Future<Account> applyLicense(String ref, String key) async => Account.fromJson(
    await _call(
      'POST',
      '/api/accounts/${Uri.encodeComponent(ref)}/license',
      json: {'key': key},
      timeout: const Duration(seconds: 60),
      manage: ['license', ref, key],
    ) as Map,
  );

  Future<void> removeAccount(String ref, {bool unregister = false}) => _call(
    'DELETE',
    '/api/accounts/${Uri.encodeComponent(ref)}',
    query: {if (unregister) 'unregister': 'true'},
    timeout: const Duration(seconds: 60),
    manage: ['remove', ref, if (unregister) 'unregister'],
  );

  Future<ConfigFile> config() async =>
      ConfigFile.fromJson(await _call('GET', '/api/config', manage: ['config']) as Map);

  Future<ReloadResult> patchConfig(Map<String, Object?> values) async => ReloadResult.fromJson(
    await _call('PATCH', '/api/config', json: values, manage: ['config-patch'], manageInput: jsonEncode(values)) as Map,
  );

  Future<ReloadResult> saveConfig(String yaml) async =>
      ReloadResult.fromJson(await _call('PUT', '/api/config', body: yaml, manage: ['config-save']) as Map);

  Future<ReloadResult> reload() async => ReloadResult.fromJson(await _call('POST', '/api/reload') as Map);

  Future<List<DoctorResult>> doctor() async => [
    for (final r in await _call('GET', '/api/doctor', timeout: const Duration(seconds: 90)) as List)
      DoctorResult.fromJson(r as Map),
  ];

  Future<List<LogEntry>> logs({int after = 0, int limit = 500}) async => [
    for (final e in await _call('GET', '/api/logs', query: {'after': '$after', 'limit': '$limit'}) as List)
      LogEntry.fromJson(e as Map),
  ];

  Future<void> restart() => _call('POST', '/api/restart');

  /// Stops LightWarp (an engine the app cannot signal itself).
  Future<void> shutdown() => _call('POST', '/api/shutdown');
}

class RegisterError extends ApiException {
  RegisterError(super.message, this.added) : super(status: 409);
  final List<Account> added;
}

int _int(Object? v) => v is num ? v.toInt() : 0;
String _str(Object? v) => v is String ? v : '';
bool _bool(Object? v) => v == true;
DateTime? _time(Object? v) {
  if (v is! String || v.isEmpty || v.startsWith('0001-')) return null;
  return DateTime.tryParse(v);
}

class Slot {
  Slot.fromJson(Map j)
    : index = _int(j['index']),
      socks = _str(j['socks']),
      http = _str(j['http']),
      state = _str(j['state']),
      healthy = _bool(j['healthy']),
      checked = _bool(j['checked']),
      account = _str(j['account']),
      accountType = _str(j['account_type']),
      transport = _str(j['transport']),
      endpoint = _str(j['endpoint']),
      exitIP = _str(j['exit_ip']),
      colo = _str(j['colo']),
      country = _str(j['country']),
      latencyMs = _int(j['latency_ms']),
      lastCheck = _time(j['last_check']),
      rx = _int(j['rx_bytes']),
      tx = _int(j['tx_bytes']),
      activeConns = _int(j['active_conns']),
      totalConns = _int(j['total_conns']),
      duplicateIP = _bool(j['duplicate_ip']),
      error = _str(j['error']);

  final int index;
  final String socks, http, state, account, accountType, transport, endpoint;
  final String exitIP, colo, country, error;
  final bool healthy, checked, duplicateIP;
  final int latencyMs, rx, tx, activeConns, totalConns;
  final DateTime? lastCheck;
}

class Status {
  Status.fromJson(Map j)
    : version = _str(j['version']),
      uptime = _str(j['uptime']),
      count = _int(j['count']),
      healthy = _int(j['healthy']),
      rss = _int(j['rss_bytes']),
      clients = _int(j['client_conns']),
      transport = _str(j['transport']),
      poolSocks = _str(j['pool_socks']),
      poolHttp = _str(j['pool_http']),
      strategy = _str(j['strategy']),
      uniqueIPs = _int(j['unique_exit_ips']),
      vpn = j['vpn'] is Map ? VpnStats.fromJson(j['vpn'] as Map) : null,
      slots = [for (final s in j['slots'] as List? ?? []) Slot.fromJson(s as Map)];

  final String version, uptime, transport, poolSocks, poolHttp, strategy;
  final int count, healthy, rss, clients, uniqueIPs;
  final List<Slot> slots;

  /// The app's VPN through this engine, while it is connected.
  final VpnStats? vpn;

  int get rx => slots.fold(0, (a, s) => a + s.rx);
  int get tx => slots.fold(0, (a, s) => a + s.tx);
}

class VpnStats {
  VpnStats.fromJson(Map j) : flows = _int(j['flows']), sent = _int(j['rx_bytes']), received = _int(j['tx_bytes']);
  final int flows, sent, received;
}

class Info {
  Info.fromJson(Map j)
    : version = _str(j['version']),
      os = _str(j['os']),
      arch = _str(j['arch']),
      pid = _int(j['pid']),
      configPath = _str(j['config_path']),
      configWritable = _bool(j['config_writable']),
      dataDir = _str(j['data_dir']),
      canRestart = _bool(j['can_restart']),
      supervisor = _str(j['supervisor']);

  final String version, os, arch, configPath, dataDir, supervisor;
  final int pid;
  final bool configWritable, canRestart;
}

class Account {
  Account.fromJson(Map j)
    : index = _int(j['index']),
      id = _str(j['id']),
      type = _str(j['type']),
      warpPlus = _bool(j['warp_plus']),
      source = _str(j['source']),
      tunnel = _str(j['tunnel']),
      ipv4 = _str(j['ipv4']),
      ipv6 = _str(j['ipv6']),
      endpoint = _str(j['endpoint']),
      created = _time(j['created']),
      state = _str(j['state']),
      error = _str(j['error']),
      slot = _int(j['slot']);

  final int index, slot;
  final String id, type, source, tunnel, ipv4, ipv6, endpoint, state, error;
  final bool warpPlus;
  final DateTime? created;

  /// WARP+ in practice: Cloudflare reports warp_plus for free accounts too.
  bool get premium => type.isNotEmpty && type != 'free';
}

class ImportResult {
  ImportResult.fromJson(Map j)
    : added = [for (final a in j['added'] as List? ?? []) Account.fromJson(a as Map)],
      skipped = [for (final s in j['skipped'] as List? ?? []) '$s'];
  final List<Account> added;
  final List<String> skipped;
}

class ConfigFile {
  ConfigFile.fromJson(Map j)
    : path = _str(j['path']),
      writable = _bool(j['writable']),
      yaml = _str(j['yaml']),
      values = j['values'] is Map ? Map<String, dynamic>.from(j['values'] as Map) : {};
  final String path, yaml;
  final bool writable;

  /// The file's settings with defaults, keyed like the YAML.
  final Map<String, dynamic> values;

  /// A dotted key ("auth.username") of [values].
  Object? get(String key) {
    Object? v = values;
    for (final part in key.split('.')) {
      if (v is! Map) return null;
      v = v[part];
    }
    return v;
  }

  /// False when LightWarp runs on built-in defaults or cannot write the file.
  bool get editable => path.isNotEmpty && writable;
}

class ReloadResult {
  ReloadResult.fromJson(Map j)
    : changed = [for (final c in j['changed'] as List? ?? []) '$c'],
      restart = [for (final c in j['restart_required'] as List? ?? []) '$c'];
  final List<String> changed, restart;
}

class DoctorResult {
  DoctorResult.fromJson(Map j)
    : check = _str(j['check']),
      level = _str(j['level']),
      detail = _str(j['detail']),
      hint = _str(j['hint']);
  final String check, level, detail, hint;
}

class LogEntry {
  LogEntry.fromJson(Map j)
    : seq = _int(j['seq']),
      time = _time(j['time']),
      level = _str(j['level']),
      msg = _str(j['msg']),
      attrs = _str(j['attrs']);
  final int seq;
  final DateTime? time;
  final String level, msg, attrs;
}

class ProxyLinks {
  ProxyLinks.fromJson(Map j)
    : poolSocks = _str(j['pool_socks']),
      poolHttp = _str(j['pool_http']),
      proxies = [for (final p in j['proxies'] as List? ?? []) ProxyLink.fromJson(p as Map)];
  final String poolSocks, poolHttp;
  final List<ProxyLink> proxies;
}

class ProxyLink {
  ProxyLink.fromJson(Map j)
    : slot = _int(j['slot']),
      type = _str(j['type']),
      url = _str(j['url']),
      healthy = _bool(j['healthy']);
  final int slot;
  final String type, url;
  final bool healthy;
}
