import 'package:material_ui/material_ui.dart';

import '../../l10n/app_localizations.dart';
import '../api.dart';
import '../format.dart';
import '../state.dart';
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
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 12, 8, 4),
            child: Row(
              children: [
                Expanded(
                  child: Text(
                    t.tunnelsSummary(st.healthy, st.count, st.uniqueIPs),
                    style: Theme.of(context).textTheme.titleSmall,
                  ),
                ),
                _checking
                    ? const Padding(
                        padding: EdgeInsets.all(12),
                        child: SizedBox(width: 20, height: 20, child: CircularProgressIndicator(strokeWidth: 2)),
                      )
                    : TextButton.icon(
                        onPressed: _checkAll,
                        icon: const Icon(Icons.fact_check_outlined),
                        label: Text(t.checkAll),
                      ),
              ],
            ),
          ),
          for (final s in st.slots) _TunnelTile(s),
        ],
      ),
    );
  }
}

class _TunnelTile extends StatelessWidget {
  const _TunnelTile(this.s);
  final Slot s;

  @override
  Widget build(BuildContext context) {
    final t = L.of(context);
    final ok = s.checked ? s.healthy : null;
    final title = s.exitIP.isNotEmpty ? '${flag(s.country)} ${s.exitIP}'.trim() : _stateText(t, s.state);
    final parts = <String>[
      if (s.colo.isNotEmpty) s.colo,
      if (s.latencyMs > 0) '${s.latencyMs} ms',
      s.transport == 'masque' ? 'MASQUE' : 'WireGuard',
      '↓${bytes(s.rx)} ↑${bytes(s.tx)}',
    ];
    return Card(
      margin: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
      child: ListTile(
        leading: CircleAvatar(child: Text('${s.index}')),
        title: Row(
          children: [
            StatusDot(ok),
            const SizedBox(width: 8),
            Flexible(
              child: Text(title, textDirection: TextDirection.ltr, overflow: TextOverflow.ellipsis),
            ),
            if (s.duplicateIP) ...[
              const SizedBox(width: 8),
              Tooltip(message: t.duplicateIP, child: const Icon(Icons.content_copy, size: 16)),
            ],
          ],
        ),
        subtitle: Text(
          s.error.isNotEmpty && !s.healthy ? s.error : parts.join(' · '),
          maxLines: 2,
          overflow: TextOverflow.ellipsis,
        ),
        trailing: const Icon(Icons.more_vert),
        onTap: () => showModalBottomSheet<void>(
          context: context,
          isScrollControlled: true,
          showDragHandle: true,
          builder: (_) => _TunnelSheet(s),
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
    final t = L.of(context);
    final state = AppScope.read(context);
    if (action == 'replace' &&
        !await confirm(context, title: t.newAccountTitle, message: t.newAccountMessage, action: t.newAccount)) {
      return;
    }
    setState(() => _busy = action);
    try {
      await state.client!.slotAction(widget.s.index, action);
      await state.refresh();
      if (mounted) {
        showMessage(context, t.done);
        Navigator.pop(context);
      }
    } on ApiException catch (e) {
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => _busy = '');
    }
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
              s.exitIP.isEmpty ? '–' : '${flag(s.country)} ${s.exitIP}${s.colo.isEmpty ? '' : ' (${s.colo})'}',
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
