import 'package:material_ui/material_ui.dart';

import '../../l10n/app_localizations.dart';
import '../api.dart';
import '../format.dart';
import '../state.dart';
import '../theme.dart';
import '../widgets.dart';

class TunnelsPage extends StatefulWidget {
  const TunnelsPage({super.key});

  @override
  State<TunnelsPage> createState() => _TunnelsPageState();
}

class _TunnelsPageState extends State<TunnelsPage> {
  bool _checking = false;

  Future<void> _checkAll() async {
    final state = AppScope.read(context);
    setState(() => _checking = true);
    try {
      await state.client!.checkAll();
      await state.refresh();
    } on ApiException catch (e) {
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => _checking = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final state = AppScope.of(context);
    final t = L.of(context);
    final st = state.status;
    if (st == null && state.localOff) {
      return ListView(
        children: [
          PageHeader(title: t.tabTunnels),
          const EngineOff(),
        ],
      );
    }
    if (st == null) {
      return ErrorView(
        message: state.error.isEmpty ? t.connecting : t.cannotReach(state.error),
        onRetry: state.refresh,
      );
    }
    return RefreshIndicator(
      onRefresh: state.refresh,
      child: ListView(
        padding: const EdgeInsets.only(bottom: 24),
        children: [
          PageHeader(
            title: t.tabTunnels,
            subtitle: t.tunnelsSummary(st.healthy, st.count, st.uniqueIPs),
            action: _checking
                ? const Padding(
                    padding: EdgeInsets.all(12),
                    child: SizedBox(width: 24, height: 24, child: CircularProgressIndicator(strokeWidth: 3)),
                  )
                : FilledButton.icon(onPressed: _checkAll, icon: const Icon(Icons.refresh), label: Text(t.checkAll)),
          ),
          for (final s in st.slots) _TunnelTile(s),
        ],
      ),
    );
  }
}

/// Runs check, rotate (new endpoint) or replace (new account) on one tunnel.
Future<bool> _slotAction(BuildContext context, Slot s, String action) async {
  final t = L.of(context);
  final state = AppScope.read(context);
  if (action == 'replace' &&
      !await confirm(context, title: t.newAccountTitle, message: t.newAccountMessage, action: t.newAccount)) {
    return false;
  }
  try {
    await state.client!.slotAction(s.index, action);
    await state.refresh();
    if (context.mounted) showMessage(context, t.done);
    return true;
  } on ApiException catch (e) {
    if (context.mounted) showError(context, e);
    return false;
  }
}

class _TunnelTile extends StatefulWidget {
  const _TunnelTile(this.s);
  final Slot s;

  @override
  State<_TunnelTile> createState() => _TunnelTileState();
}

class _TunnelTileState extends State<_TunnelTile> {
  String _busy = '';

  Future<void> _run(String action) async {
    setState(() => _busy = action);
    await _slotAction(context, widget.s, action);
    if (mounted) setState(() => _busy = '');
  }

  @override
  Widget build(BuildContext context) {
    final t = L.of(context);
    final theme = Theme.of(context);
    final sig = Signal.of(context);
    final s = widget.s;
    final working = s.healthy;
    final failing = s.state == 'down' || (s.checked && !s.healthy && s.state == 'up');
    final name = s.country.isEmpty ? t.tunnelN(s.index) : '${t.tunnelN(s.index)} · ${s.country}';
    final meta = <String>[
      if (s.colo.isNotEmpty) s.colo,
      if (s.latencyMs > 0) '${s.latencyMs} ms',
      s.transport == 'masque' ? 'MASQUE' : 'WireGuard',
      '↓ ${bytes(s.rx)}  ↑ ${bytes(s.tx)}',
    ];
    Widget pill(String id, String label) => OutlinedButton(
      onPressed: _busy.isEmpty ? () => _run(id) : null,
      style: OutlinedButton.styleFrom(
        minimumSize: const Size(0, 40),
        padding: const EdgeInsets.symmetric(horizontal: 14),
        visualDensity: VisualDensity.compact,
      ),
      child: _busy == id
          ? const SizedBox(width: 16, height: 16, child: CircularProgressIndicator(strokeWidth: 2))
          : Text(label),
    );
    return Card(
      margin: const EdgeInsets.fromLTRB(20, 6, 20, 6),
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(24),
        side: failing ? BorderSide(color: sig.coral, width: 2) : BorderSide.none,
      ),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: () => showModalBottomSheet<void>(
          context: context,
          isScrollControlled: true,
          showDragHandle: true,
          builder: (_) => _TunnelSheet(s),
        ),
        child: Padding(
          padding: const EdgeInsets.all(14),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                children: [
                  Badge2('${s.index}', idle: !working),
                  const SizedBox(width: 10),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(name, style: theme.textTheme.titleMedium?.copyWith(fontWeight: FontWeight.w800)),
                        if (s.exitIP.isNotEmpty)
                          Ltr(s.exitIP, style: kMono.copyWith(fontSize: 13, color: sig.muted))
                        else
                          Text(_stateText(t, s.state), style: TextStyle(fontSize: 13, color: sig.muted)),
                      ],
                    ),
                  ),
                  if (s.duplicateIP)
                    Tooltip(
                      message: t.duplicateIP,
                      child: Icon(Icons.content_copy, size: 16, color: sig.muted),
                    ),
                  const SizedBox(width: 8),
                  StateChip(_stateText(t, s.state), kind: working ? 'ok' : (failing ? 'bad' : '')),
                  const SizedBox(width: 10),
                  SignalBars(
                    SignalBars.levelFor(healthy: working, latencyMs: s.latencyMs),
                    label: s.latencyMs > 0 ? '${s.latencyMs} ms' : null,
                  ),
                ],
              ),
              const SizedBox(height: 10),
              Text(
                s.error.isNotEmpty && !working ? s.error : meta.join(' · '),
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(fontSize: 13, color: sig.muted),
              ),
              const SizedBox(height: 10),
              Wrap(
                spacing: 8,
                runSpacing: 8,
                children: [pill('check', t.checkNow), pill('rotate', t.newEndpoint), pill('replace', t.newAccount)],
              ),
            ],
          ),
        ),
      ),
    );
  }
}

String _stateText(L t, String state) => switch (state) {
  'up' => t.stateUp,
  'pending' => t.statePending,
  'down' => t.stateDown,
  _ => t.stateStarting,
};

class _TunnelSheet extends StatefulWidget {
  const _TunnelSheet(this.s);
  final Slot s;

  @override
  State<_TunnelSheet> createState() => _TunnelSheetState();
}

class _TunnelSheetState extends State<_TunnelSheet> {
  String _busy = '';
  ProxyLinks? _links;

  @override
  void initState() {
    super.initState();
    final state = AppScope.read(context);
    state.client!
        .export(host: state.isLocal ? null : state.current!.host)
        .then((l) {
          if (mounted) setState(() => _links = l);
        })
        .catchError((_) {});
  }

  Future<void> _run(String action) async {
    setState(() => _busy = action);
    final ok = await _slotAction(context, widget.s, action);
    if (!mounted) return;
    setState(() => _busy = '');
    if (ok) Navigator.pop(context);
  }

  @override
  Widget build(BuildContext context) {
    final t = L.of(context);
    final s = widget.s;
    final links = _links?.proxies.where((p) => p.slot == s.index).toList() ?? [];
    Widget action(String id, IconData icon, String label, String hint) => ListTile(
      leading: _busy == id
          ? const SizedBox(width: 24, height: 24, child: CircularProgressIndicator(strokeWidth: 2))
          : Icon(icon),
      title: Text(label),
      subtitle: Text(hint),
      enabled: _busy.isEmpty,
      onTap: () => _run(id),
    );
    return SafeArea(
      child: SingleChildScrollView(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(24, 0, 24, 8),
              child: Text(t.tunnelN(s.index), style: Theme.of(context).textTheme.titleLarge),
            ),
            for (final l in links)
              CopyTile(label: l.type == 'http' ? 'HTTP' : 'SOCKS5', value: l.url, leading: const Icon(Icons.link)),
            _info(
              t.exitIP,
              s.exitIP.isEmpty
                  ? '–'
                  : '${s.exitIP}${s.country.isEmpty ? '' : ' · ${s.country}'}${s.colo.isEmpty ? '' : ' (${s.colo})'}',
            ),
            _info(t.endpoint, s.endpoint.isEmpty ? '–' : s.endpoint),
            _info(
              t.account,
              s.account.isEmpty ? '–' : '${s.account}${s.accountType.isEmpty ? '' : ' · ${s.accountType}'}',
            ),
            _info(t.connections, '${s.activeConns} / ${s.totalConns}'),
            if (s.error.isNotEmpty) _info(t.lastError, s.error),
            const Divider(),
            action('check', Icons.fact_check_outlined, t.checkNow, t.checkNowHint),
            action('rotate', Icons.alt_route, t.newEndpoint, t.newEndpointHint),
            action('replace', Icons.autorenew, t.newAccount, t.newAccountHint),
            const SizedBox(height: 8),
          ],
        ),
      ),
    );
  }

  Widget _info(String label, String value) => ListTile(
    dense: true,
    title: Text(label),
    subtitle: SelectableText(value, textDirection: TextDirection.ltr),
  );
}
