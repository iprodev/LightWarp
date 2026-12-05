import 'package:flutter_test/flutter_test.dart';
import 'package:lightwarp_app/src/format.dart';
import 'package:lightwarp_app/src/servers.dart';

void main() {
  const fp = 'ab12cd34ef56ab12cd34ef56ab12cd34ef56ab12cd34ef56ab12cd34ef56ab12';

  test('parses a lightwarp link', () {
    final s = parseLink('  lightwarp://203.0.113.5:9090?token=t0k&tls=1&fp=${fp.toUpperCase()}&name=vps-1 ');
    expect(s.host, '203.0.113.5');
    expect(s.port, 9090);
    expect(s.tls, isTrue);
    expect(s.token, 't0k');
    expect(s.fingerprint, fp);
    expect(s.name, 'vps-1');
    expect(s.endpoint.uri('/api/status').toString(), 'https://203.0.113.5:9090/api/status');
  });

  test('parses IPv6 and plain http links', () {
    final s = parseLink('lightwarp://[2001:db8::1]:9443?token=x');
    expect(s.host, '2001:db8::1');
    expect(s.tls, isFalse);
    expect(s.endpoint.display, '[2001:db8::1]:9443');
    final h = parseLink('http://10.0.0.2:9090/?token=abc');
    expect(h.tls, isFalse);
    expect(h.token, 'abc');
    expect(h.name, '10.0.0.2');
  });

  test('rejects broken links', () {
    expect(() => parseLink('hello'), throwsA(isA<LinkError>()));
    expect(() => parseLink('ftp://x:1'), throwsA(isA<LinkError>()));
    expect(() => parseLink('lightwarp://x:9090?tls=1&fp=1234'), throwsA(isA<LinkError>()));
  });

  test('server round-trips through JSON', () {
    final s = parseLink('lightwarp://h:1?token=t&tls=1&fp=$fp&name=n');
    final back = Server.fromJson(s.toJson());
    expect(
      [back.id, back.host, back.port, back.tls, back.token, back.fingerprint, back.name],
      [s.id, 'h', 1, true, 't', fp, 'n'],
    );
  });

  test('formats sizes, flags and uptime', () {
    expect(bytes(0), '0 B');
    expect(bytes(1536), '1.5 KB');
    expect(bytes(5 * 1024 * 1024 * 1024), '5.0 GB');
    expect(flag('de'), '🇩🇪');
    expect(flag('XYZ'), '');
    expect(uptime('26h3m12.5s'), '1d 2h');
    expect(uptime('3m12.5s'), '3m 12s');
    expect(uptime('45.2s'), '45s');
    expect(splitHostPort('[::1]:40000'), ('::1', 40000));
    expect(splitHostPort('nope'), isNull);
  });
}
