import 'dart:io';

import 'package:material_ui/material_ui.dart';

import '../../l10n/app_localizations.dart';
import '../api.dart';
import '../engine.dart';
import '../format.dart';
import '../state.dart';
import '../theme.dart';
import '../widgets.dart';

/// Whether the home screen's block is lit: this device connected, or a
/// remote server with a working tunnel.
bool heroLit(AppState state) =>
    state.isLocal ? state.link == VpnState.on : (state.connected && (state.status?.healthy ?? 0) > 0);

class DashboardPage extends StatelessWidget {
  const DashboardPage({super.key});

  @override
  Widget build(BuildContext context) {
    final state = AppScope.of(context);
    final t = L.of(context);
    final st = state.connected ? state.status : null;
    return RefreshIndicator(
      onRefresh: state.refresh,
      child: ListView(
        padding: const EdgeInsets.only(bottom: 24),
        children: [
          if (state.isLocal || state.connected) _Hero(st),
          if (state.isLocal && state.hasEngine) const _ModePicker(),
          if (!state.isLocal && !state.connected)
            ErrorView(message: state.error.isEmpty ? t.connecting : t.cannotReach(state.error), onRetry: state.refresh),
          if (st != null) ...[_Traffic(st), _ExitCard(st), _ProxyCard(st), _Details(st)],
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
        ],
      ),
    );
  }
}

/// The colored block at the top: state, the power button and the tunnels.
class _Hero extends StatelessWidget {
  const _Hero(this.st);
  final Status? st;

  @override
  Widget build(BuildContext context) {
    final state = AppScope.of(context);
    final t = L.of(context);
    final theme = Theme.of(context);
    final sig = Signal.of(context);
    final st = this.st;
    final lit = heroLit(state);
    final wide = MediaQuery.sizeOf(context).width >= 720;

    String title, hint;
    if (state.isLocal) {
      final link = state.link;
      (title, hint) = switch (link) {
        VpnState.on => (t.stateOn, modeOn(t, state.connectMode)),
        VpnState.connecting => (t.connecting, st == null ? '' : t.tunnelsWorking(st.healthy, st.count)),
        VpnState.off => (t.stateOff, t.offHint),
      };
    } else {
      title = st == null ? '–' : '${st.healthy}/${st.count}';
      hint = st == null
          ? ''
          : (st.count > 0 && st.healthy == st.count ? t.allTunnelsWorking : t.tunnelsWorking(st.healthy, st.count));
    }
    final error = switch (state.vpnError) {
      '' => state.engineError,
      'denied' => (state.engine?.wholeDevice ?? false) ? t.vpnDenied : t.adminDenied,
      final e => t.connectFailed(e),
    };
    final showError = state.isLocal && error.isNotEmpty && state.link == VpnState.off;
    final slots = st?.slots ?? const <Slot>[];

    return Container(
      margin: wide ? const EdgeInsets.fromLTRB(20, 8, 20, 4) : EdgeInsets.zero,
      padding: const EdgeInsets.fromLTRB(20, 16, 20, 24),
      decoration: BoxDecoration(
        color: lit ? sig.hero : sig.heroIdle,
        borderRadius: wide ? BorderRadius.circular(32) : const BorderRadius.vertical(bottom: Radius.circular(40)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.end,
            children: [
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      title,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: theme.textTheme.displayMedium?.copyWith(
                        color: lit ? sig.lime : sig.onHero,
                        height: 1.1,
                        fontSize: title.length > 12 ? 40 : null,
                      ),
                    ),
                    if (hint.isNotEmpty) ...[
                      const SizedBox(height: 6),
                      Text(hint, style: TextStyle(color: sig.onHero.withValues(alpha: 0.86), fontSize: 14)),
                    ],
                  ],
                ),
              ),
              if (state.isLocal) ...[const SizedBox(width: 12), const _PowerButton()],
            ],
          ),
          if (showError) ...[
            const SizedBox(height: 14),
            SelectableText(error, style: TextStyle(color: sig.coral, fontSize: 13)),
          ],
          if (slots.isNotEmpty) ...[
            const SizedBox(height: 22),
            LayoutBuilder(
              builder: (context, c) {
                final w = (c.maxWidth - 10) / 2;
                return Wrap(
                  spacing: 10,
                  runSpacing: 10,
                  children: [
                    for (final s in slots.take(6))
                      SizedBox(
                        width: w,
                        child: _HeroTunnel(s, lit: lit),
                      ),
                  ],
                );
              },
            ),
          ],
        ],
      ),
    );
  }
}

class _HeroTunnel extends StatelessWidget {
  const _HeroTunnel(this.s, {required this.lit});
  final Slot s;
  final bool lit;

  @override
  Widget build(BuildContext context) {
    final t = L.of(context);
    final sig = Signal.of(context);
    final where = [if (s.colo.isNotEmpty) s.colo, if (s.latencyMs > 0) '${s.latencyMs}ms'].join(' · ');
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
      decoration: BoxDecoration(color: Colors.white.withValues(alpha: 0.08), borderRadius: BorderRadius.circular(20)),
      child: Row(
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  t.tunnelN(s.index),
                  style: TextStyle(color: sig.onHero, fontSize: 13, fontWeight: FontWeight.w700),
                ),
                Ltr(
                  where.isEmpty ? '–' : where,
                  style: kMono.copyWith(color: sig.onHero.withValues(alpha: 0.8), fontSize: 12),
                ),
              ],
            ),
          ),
          SignalBars(
            SignalBars.levelFor(healthy: s.healthy, latencyMs: s.latencyMs),
            color: lit ? sig.lime : Colors.white.withValues(alpha: 0.7),
            dim: Colors.white.withValues(alpha: 0.22),
            label: s.healthy ? t.stateUp : t.stateDown,
          ),
        ],
      ),
    );
  }
}

/// The big square button of this device.
class _PowerButton extends StatelessWidget {
  const _PowerButton();

  @override
  Widget build(BuildContext context) {
    final state = AppScope.of(context);
    final t = L.of(context);
    final sig = Signal.of(context);
    final link = state.link;
    final on = link == VpnState.on;
    final busy = link == VpnState.connecting;
    final label = link == VpnState.off ? t.connect : t.disconnect;
    return Tooltip(
      message: label,
      child: Material(
        color: on ? sig.lime : Colors.transparent,
        elevation: on ? 8 : 0,
        shadowColor: Colors.black54,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(44),
          side: on ? BorderSide.none : BorderSide(color: sig.lime, width: 3),
        ),
        child: InkWell(
          customBorder: RoundedRectangleBorder(borderRadius: BorderRadius.circular(44)),
          onTap: link == VpnState.off ? state.connect : state.disconnect,
          child: SizedBox(
            width: 132,
            height: 132,
            child: Center(
              child: busy
                  ? SizedBox(width: 52, height: 52, child: CircularProgressIndicator(strokeWidth: 4, color: sig.lime))
                  : Icon(Icons.power_settings_new, size: 60, color: on ? sig.onLime : sig.lime, semanticLabel: label),
            ),
          ),
        ),
      ),
    );
  }
}

/// How Connect works: pills under the block.
class _ModePicker extends StatelessWidget {
  const _ModePicker();

  @override
  Widget build(BuildContext context) {
    final state = AppScope.of(context);
    final t = L.of(context);
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final engine = state.engine!;
    final enabled = state.link == VpnState.off;
    final modes = engine.modes;
    return Padding(
      padding: const EdgeInsets.fromLTRB(20, 18, 20, 6),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Semantics(
            label: t.connectionMode,
            child: LayoutBuilder(
              builder: (context, c) {
                final w = modes.length <= 2 || c.maxWidth >= 520
                    ? (c.maxWidth - 10 * (modes.length - 1)) / modes.length
                    : (c.maxWidth - 10) / 2;
                return Wrap(
                  spacing: 10,
                  runSpacing: 10,
                  children: [
                    for (final m in modes)
                      SizedBox(
                        width: w,
                        child: _ModePill(
                          label: modeName(t, m),
                          icon: modeIcon(m),
                          selected: state.connectMode == m,
                          onTap: enabled ? () => state.setConnectMode(m) : null,
                        ),
                      ),
                  ],
                );
              },
            ),
          ),
          if (state.link == VpnState.off && state.connectMode == 'vpn' && !engine.wholeDevice) ...[
            const SizedBox(height: 8),
            Text(
              t.vpnNeedsAdmin,
              textAlign: TextAlign.center,
              style: theme.textTheme.bodySmall?.copyWith(color: scheme.onSurfaceVariant),
            ),
          ],
        ],
      ),
    );
  }
}

class _ModePill extends StatelessWidget {
  const _ModePill({required this.label, required this.icon, required this.selected, this.onTap});
  final String label;
  final IconData icon;
  final bool selected;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final fg = selected ? scheme.onPrimary : scheme.onSurface;
    return Semantics(
      selected: selected,
      inMutuallyExclusiveGroup: true,
      button: true,
      child: Opacity(
        opacity: onTap == null && !selected ? 0.55 : 1,
        child: Material(
          color: selected ? scheme.primary : Colors.transparent,
          shape: StadiumBorder(side: BorderSide(color: selected ? scheme.primary : scheme.outline, width: 2)),
          child: InkWell(
            customBorder: const StadiumBorder(),
            onTap: onTap,
            child: SizedBox(
              height: 48,
              child: Row(
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  Icon(icon, size: 18, color: fg),
                  const SizedBox(width: 8),
                  Flexible(
                    child: Text(
                      label,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(color: fg, fontWeight: FontWeight.w800, fontSize: 14),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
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

/// Download and upload as two colored tiles.
class _Traffic extends StatelessWidget {
  const _Traffic(this.st);
  final Status st;

  @override
  Widget build(BuildContext context) {
    final t = L.of(context);
    final sig = Signal.of(context);
    final rx = st.vpn?.received ?? st.rx;
    final tx = st.vpn?.sent ?? st.tx;
    Widget tile(Color bg, Color fg, String label, IconData icon, String value) => Expanded(
      child: Container(
        constraints: const BoxConstraints(minHeight: 112),
        padding: const EdgeInsets.all(14),
        decoration: BoxDecoration(color: bg, borderRadius: BorderRadius.circular(24)),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          mainAxisSize: MainAxisSize.min,
          children: [
            Row(
              children: [
                Expanded(
                  child: Text(
                    label,
                    style: TextStyle(color: fg, fontWeight: FontWeight.w700, fontSize: 13),
                  ),
                ),
                Icon(icon, color: fg, size: 20),
              ],
            ),
            const SizedBox(height: 22),
            Ltr(
              value,
              style: TextStyle(
                fontFamily: kDisplayFont,
                fontFamilyFallback: const [kBodyFont],
                color: fg,
                fontSize: 32,
                height: 1,
              ),
            ),
          ],
        ),
      ),
    );
    return Padding(
      padding: const EdgeInsets.fromLTRB(20, 8, 20, 6),
      child: Row(
        children: [
          tile(sig.coral, sig.onCoral, t.statDownloaded, Icons.south, bytes(rx)),
          const SizedBox(width: 10),
          tile(sig.lavender, sig.onLavender, t.statUploaded, Icons.north, bytes(tx)),
        ],
      ),
    );
  }
}

/// The exit address of the first working tunnel, ready to copy.
class _ExitCard extends StatelessWidget {
  const _ExitCard(this.st);
  final Status st;

  @override
  Widget build(BuildContext context) {
    final t = L.of(context);
    final sig = Signal.of(context);
    final exits = [
      for (final s in st.slots)
        if (s.healthy && s.exitIP.isNotEmpty) s,
    ];
    if (exits.isEmpty) return const SizedBox.shrink();
    final s = exits.first;
    final more = st.uniqueIPs > 1 ? '  +${st.uniqueIPs - 1}' : '';
    return Card(
      margin: const EdgeInsets.fromLTRB(20, 6, 20, 6),
      child: Padding(
        padding: const EdgeInsetsDirectional.fromSTEB(16, 12, 8, 12),
        child: Row(
          children: [
            Badge2(s.country.isEmpty ? '··' : s.country, mono: true),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(t.exitIP, style: TextStyle(fontSize: 12, color: sig.muted)),
                  Ltr('${s.exitIP}$more', style: kMono.copyWith(fontSize: 15, fontWeight: FontWeight.w700)),
                ],
              ),
            ),
            IconButton(
              tooltip: t.copy,
              icon: const Icon(Icons.copy_rounded),
              onPressed: () => copyText(context, s.exitIP),
            ),
          ],
        ),
      ),
    );
  }
}

/// Transport, uptime, memory, clients and version, as small facts.
class _Details extends StatelessWidget {
  const _Details(this.st);
  final Status st;

  @override
  Widget build(BuildContext context) {
    final t = L.of(context);
    final sig = Signal.of(context);
    final facts = [
      (Icons.swap_vert, st.transport == 'masque' ? 'MASQUE' : 'WireGuard'),
      (Icons.schedule, uptime(st.uptime)),
      if (st.rss > 0) (Icons.memory, '${t.statMemory} ${bytes(st.rss)}'),
      (Icons.people_outline, '${t.statClients} ${st.clients}'),
      if (st.version.isNotEmpty) (Icons.info_outline, st.version),
    ];
    return Padding(
      padding: const EdgeInsets.fromLTRB(20, 8, 20, 0),
      child: Wrap(
        spacing: 8,
        runSpacing: 8,
        children: [
          for (final f in facts)
            Chip(
              visualDensity: VisualDensity.compact,
              avatar: Icon(f.$1, size: 16, color: sig.muted),
              label: Text(f.$2, textDirection: TextDirection.ltr),
            ),
        ],
      ),
    );
  }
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
