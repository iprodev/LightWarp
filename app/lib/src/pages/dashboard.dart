import 'dart:io';

import 'package:material_ui/material_ui.dart';

import '../../l10n/app_localizations.dart';
import '../api.dart';
import '../engine.dart';
import '../format.dart';
import '../state.dart';
import '../widgets.dart';

class DashboardPage extends StatelessWidget {
  const DashboardPage({super.key});

  @override
  Widget build(BuildContext context) {
    final state = AppScope.of(context);
    final t = L.of(context);
    final st = state.status;
    return RefreshIndicator(
      onRefresh: state.refresh,
      child: ListView(
        padding: const EdgeInsets.only(top: 8, bottom: 24),
        children: [
          if (state.isLocal) _ConnectCard(state.connected ? st : null),
          if (!state.isLocal && state.hasEngine && state.localServer != null)
            Section(
              children: [
                ListTile(
                  leading: const Icon(Icons.power_settings_new),
                  title: Text(t.useThisDevice),
                  trailing: const Icon(Icons.chevron_right),
                  onTap: () => state.select(state.localServer!),
                ),
              ],
            ),
          if (!state.isLocal && !state.connected)
            ErrorView(message: state.error.isEmpty ? t.connecting : t.cannotReach(state.error), onRetry: state.refresh),
          if (st != null && state.connected) ...[_Summary(st), _ProxyCard(st), _Stats(st)],
        ],
      ),
    );
  }
}

/// The big Connect button for the engine on this device.
class _ConnectCard extends StatelessWidget {
  const _ConnectCard(this.st);
  final Status? st;

  @override
  Widget build(BuildContext context) {
    final state = AppScope.of(context);
    final t = L.of(context);
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final link = state.link;
    final engine = state.engine;
    final wholeDevice = engine?.wholeDevice ?? false;
    final mode = state.connectMode;
    final st = this.st;
    final exits = [
      for (final s in st?.slots ?? const <Slot>[])
        if (s.healthy && s.exitIP.isNotEmpty) s,
    ];

    final (String title, String hint) = switch (link) {
      VpnState.on => (t.stateOn, modeOn(t, mode)),
      VpnState.connecting => (t.connecting, st == null ? '' : t.tunnelsWorking(st.healthy, st.count)),
      VpnState.off => (t.stateOff, t.offHint),
    };
    final error = switch (state.vpnError) {
      '' => state.engineError,
      'denied' => wholeDevice ? t.vpnDenied : t.adminDenied,
      final e => t.connectFailed(e),
    };

    return Section(
      padding: const EdgeInsets.fromLTRB(16, 24, 16, 16),
      children: [
        Center(
          child: _PowerButton(
            state: link,
            onPressed: switch (link) {
              VpnState.off => state.connect,
              _ => state.disconnect,
            },
            tooltip: link == VpnState.off ? t.connect : t.disconnect,
          ),
        ),
        const SizedBox(height: 16),
        Text(title, textAlign: TextAlign.center, style: theme.textTheme.headlineSmall),
        if (hint.isNotEmpty) ...[
          const SizedBox(height: 4),
          Text(
            hint,
            textAlign: TextAlign.center,
            style: theme.textTheme.bodyMedium?.copyWith(color: scheme.outline),
          ),
        ],
        if (link == VpnState.on && exits.isNotEmpty) ...[
          const SizedBox(height: 12),
          Wrap(
            alignment: WrapAlignment.center,
            spacing: 8,
            runSpacing: 4,
            children: [
              for (final s in exits.take(3))
                Chip(
                  visualDensity: VisualDensity.compact,
                  avatar: Text(flag(s.country)),
                  label: Text([s.exitIP, if (s.colo.isNotEmpty) s.colo].join(' · '), textDirection: TextDirection.ltr),
                ),
              if (exits.length > 3) Chip(visualDensity: VisualDensity.compact, label: Text('+${exits.length - 3}')),
            ],
          ),
        ],
        if (link == VpnState.on && st?.vpn != null) ...[
          const SizedBox(height: 8),
          Text(
            t.vpnTraffic(bytes(st!.vpn!.received), bytes(st.vpn!.sent)),
            textAlign: TextAlign.center,
            style: theme.textTheme.bodySmall,
          ),
        ],
        const SizedBox(height: 16),
        Center(
          child: SegmentedButton<String>(
            showSelectedIcon: false,
            segments: [
              for (final m in engine?.modes ?? const ['proxy'])
                ButtonSegment(value: m, icon: Icon(modeIcon(m)), label: Text(modeName(t, m))),
            ],
            selected: {mode},
            onSelectionChanged: link == VpnState.off ? (v) => state.setConnectMode(v.first) : null,
          ),
        ),
        if (link == VpnState.off && mode == 'vpn' && !wholeDevice) ...[
          const SizedBox(height: 8),
          Text(t.vpnNeedsAdmin, textAlign: TextAlign.center, style: theme.textTheme.bodySmall),
        ],
        if (error.isNotEmpty && link == VpnState.off) ...[
          const SizedBox(height: 12),
          SelectableText(
            error,
            textAlign: TextAlign.center,
            style: TextStyle(color: scheme.error, fontSize: 13),
          ),
        ],
      ],
    );
  }
}

String modeName(L t, String mode) => switch (mode) {
  'vpn' => t.modeVpn,
  'system' => t.modeSystemProxy,
  _ => t.modeProxyOnly,
};

String modeOn(L t, String mode) => switch (mode) {
  'vpn' => t.onVpn,
  'system' => t.onSystemProxy,
  _ => t.onProxyOnly,
};

IconData modeIcon(String mode) => switch (mode) {
  'vpn' => Icons.vpn_lock_outlined,
  'system' => Icons.public,
  _ => Icons.lan_outlined,
};

class _PowerButton extends StatelessWidget {
  const _PowerButton({required this.state, required this.onPressed, required this.tooltip});
  final VpnState state;
  final VoidCallback onPressed;
  final String tooltip;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final on = state == VpnState.on;
    final bg = on ? scheme.primary : scheme.surfaceContainerHighest;
    final fg = on ? scheme.onPrimary : scheme.primary;
    return SizedBox(
      width: 148,
      height: 148,
      child: Stack(
        alignment: Alignment.center,
        children: [
          if (state == VpnState.connecting)
            const SizedBox(width: 148, height: 148, child: CircularProgressIndicator(strokeWidth: 4)),
          Tooltip(
            message: tooltip,
            child: Material(
              color: bg,
              shape: const CircleBorder(),
              elevation: on ? 6 : 1,
              child: InkWell(
                customBorder: const CircleBorder(),
                onTap: onPressed,
                child: AnimatedContainer(
                  duration: const Duration(milliseconds: 250),
                  width: 128,
                  height: 128,
                  alignment: Alignment.center,
                  child: Icon(Icons.power_settings_new, size: 64, color: fg, semanticLabel: tooltip),
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _Summary extends StatelessWidget {
  const _Summary(this.st);
  final Status st;

  @override
  Widget build(BuildContext context) {
    final t = L.of(context);
    final theme = Theme.of(context);
    final all = st.count > 0 && st.healthy == st.count;
    final none = st.healthy == 0;
    final color = all ? Colors.green : (none ? theme.colorScheme.error : Colors.orange);
    return Section(
      padding: const EdgeInsets.all(16),
      children: [
        Row(
          children: [
            SizedBox(
              width: 64,
              height: 64,
              child: Stack(
                alignment: Alignment.center,
                children: [
                  CircularProgressIndicator(
                    value: st.count == 0 ? 0 : st.healthy / st.count,
                    strokeWidth: 6,
                    color: color,
                    backgroundColor: color.withValues(alpha: 0.15),
                  ),
                  Text('${st.healthy}/${st.count}', style: theme.textTheme.titleMedium),
                ],
              ),
            ),
            const SizedBox(width: 16),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    all ? t.allTunnelsWorking : t.tunnelsWorking(st.healthy, st.count),
                    style: theme.textTheme.titleMedium,
                  ),
                  const SizedBox(height: 6),
                  Wrap(
                    spacing: 8,
                    runSpacing: 4,
                    children: [
                      _Chip(st.transport == 'masque' ? 'MASQUE' : 'WireGuard', Icons.swap_vert),
                      _Chip(uptime(st.uptime), Icons.schedule),
                      if (st.version.isNotEmpty) _Chip(st.version, Icons.info_outline),
                    ],
                  ),
                ],
              ),
            ),
          ],
        ),
      ],
    );
  }
}

class _Chip extends StatelessWidget {
  const _Chip(this.text, this.icon);
  final String text;
  final IconData icon;

  @override
  Widget build(BuildContext context) => Chip(
    visualDensity: VisualDensity.compact,
    avatar: Icon(icon, size: 16),
    label: Text(text, textDirection: TextDirection.ltr),
  );
}

/// The addresses to put into apps, with credentials, ready to copy.
class _ProxyCard extends StatefulWidget {
  const _ProxyCard(this.st);
  final Status st;

  @override
  State<_ProxyCard> createState() => _ProxyCardState();
}

class _ProxyCardState extends State<_ProxyCard> {
  ProxyLinks? _links;
  String _key = '';

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _load();
  }

  @override
  void didUpdateWidget(_ProxyCard old) {
    super.didUpdateWidget(old);
    _load();
  }

  Future<void> _load() async {
    final state = AppScope.read(context);
    final key = '${state.current?.id}|${widget.st.poolSocks}|${widget.st.poolHttp}|${widget.st.count}';
    if (key == _key) return;
    _key = key;
    try {
      final links = await state.client!.export(host: state.isLocal ? null : state.current!.host);
      if (mounted) setState(() => _links = links);
    } on ApiException {
      // Shown as plain addresses below.
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = L.of(context);
    final state = AppScope.of(context);
    final st = widget.st;
    final links = _links;
    final socks = links?.poolSocks.isNotEmpty == true
        ? links!.poolSocks
        : (st.poolSocks.isEmpty ? '' : 'socks5://${st.poolSocks}');
    final http = links?.poolHttp.isNotEmpty == true
        ? links!.poolHttp
        : (st.poolHttp.isEmpty ? '' : 'http://${st.poolHttp}');
    final loopbackOnly = !state.isLocal && _isLoopback(st.poolSocks.isNotEmpty ? st.poolSocks : st.poolHttp);
    final perTunnel = st.slots.where((s) => s.socks.isNotEmpty).toList();

    return Section(
      title: t.yourProxy,
      children: [
        if (socks.isNotEmpty) CopyTile(label: t.rotatingSocks, value: socks, leading: const Icon(Icons.shuffle)),
        if (http.isNotEmpty) CopyTile(label: t.rotatingHttp, value: http, leading: const Icon(Icons.language)),
        if (perTunnel.isNotEmpty)
          ListTile(
            leading: const Icon(Icons.push_pin_outlined),
            title: Text(t.perTunnelPorts),
            subtitle: Text(t.perTunnelPortsHint(_portRange(perTunnel.map((s) => s.socks).toList()))),
          ),
        if (loopbackOnly)
          ListTile(
            leading: Icon(Icons.info_outline, color: Theme.of(context).colorScheme.tertiary),
            title: Text(t.proxyOnlyOnServer),
          ),
        if (state.isLocal && Platform.isAndroid)
          ListTile(leading: const Icon(Icons.lightbulb_outline), title: Text(t.androidProxyHint)),
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 4, 16, 8),
          child: Align(
            alignment: AlignmentDirectional.centerStart,
            child: TextButton.icon(
              onPressed: links == null || links.proxies.isEmpty
                  ? null
                  : () => copyText(context, links.proxies.map((p) => p.url).join('\n')),
              icon: const Icon(Icons.copy_all_outlined),
              label: Text(t.copyAllLinks),
            ),
          ),
        ),
      ],
    );
  }

  static bool _isLoopback(String addr) {
    final hp = splitHostPort(addr);
    if (hp == null) return false;
    final ip = InternetAddress.tryParse(hp.$1);
    return hp.$1 == 'localhost' || (ip != null && ip.isLoopback);
  }

  static String _portRange(List<String> addrs) {
    final ports = [for (final a in addrs) ?splitHostPort(a)?.$2]..sort();
    if (ports.isEmpty) return '';
    return ports.length == 1 ? '${ports.first}' : '${ports.first}–${ports.last}';
  }
}

class _Stats extends StatelessWidget {
  const _Stats(this.st);
  final Status st;

  @override
  Widget build(BuildContext context) {
    final t = L.of(context);
    final items = [
      (Icons.download, t.statDownloaded, bytes(st.rx)),
      (Icons.upload, t.statUploaded, bytes(st.tx)),
      (Icons.people_outline, t.statClients, '${st.clients}'),
      (Icons.memory, t.statMemory, st.rss > 0 ? bytes(st.rss) : '–'),
      (Icons.fingerprint, t.statExitIPs, '${st.uniqueIPs}'),
    ];
    return Section(
      padding: const EdgeInsets.all(12),
      children: [
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: [
            for (final i in items)
              SizedBox(
                width: 150,
                child: ListTile(
                  dense: true,
                  leading: Icon(i.$1),
                  title: Text(i.$2),
                  subtitle: Text(
                    i.$3,
                    textDirection: TextDirection.ltr,
                    style: Theme.of(context).textTheme.titleMedium,
                  ),
                ),
              ),
          ],
        ),
      ],
    );
  }
}
