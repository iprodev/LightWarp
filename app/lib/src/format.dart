// Small formatting helpers that do not depend on locale data.

/// 1536 -> "1.5 KB".
String bytes(int n) {
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  var v = n.toDouble();
  var u = 0;
  while (v >= 1024 && u < units.length - 1) {
    v /= 1024;
    u++;
  }
  final s = u == 0 || v >= 100 ? v.toStringAsFixed(0) : v.toStringAsFixed(1);
  return '$s ${units[u]}';
}

/// Country code -> flag emoji ("DE" -> 🇩🇪); "" for anything else.
String flag(String country) {
  if (country.length != 2) return '';
  final c = country.toUpperCase();
  final a = c.codeUnitAt(0), b = c.codeUnitAt(1);
  if (a < 65 || a > 90 || b < 65 || b > 90) return '';
  return String.fromCharCodes([0x1F1E6 + a - 65, 0x1F1E6 + b - 65]);
}

/// Go duration "26h3m12.5s" -> "1d 2h", "3m 12s".
String uptime(String go) {
  final m = RegExp(r'(?:(\d+)h)?(?:(\d+)m)?(?:([\d.]+)s)?').firstMatch(go);
  if (m == null || go.isEmpty) return go;
  final h = int.tryParse(m.group(1) ?? '') ?? 0;
  final min = int.tryParse(m.group(2) ?? '') ?? 0;
  final s = (double.tryParse(m.group(3) ?? '') ?? 0).floor();
  if (h >= 24) return '${h ~/ 24}d ${h % 24}h';
  if (h > 0) return '${h}h ${min}m';
  if (min > 0) return '${min}m ${s}s';
  return '${s}s';
}

/// "0.0.0.0:40000" -> host and port.
(String host, int port)? splitHostPort(String addr) {
  final i = addr.lastIndexOf(':');
  if (i <= 0) return null;
  final port = int.tryParse(addr.substring(i + 1));
  if (port == null) return null;
  return (addr.substring(0, i).replaceAll('[', '').replaceAll(']', ''), port);
}
