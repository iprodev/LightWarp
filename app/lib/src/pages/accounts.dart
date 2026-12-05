import 'dart:convert';

import 'package:file_picker/file_picker.dart';
import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../../l10n/app_localizations.dart';
import '../api.dart';
import '../state.dart';
import '../theme.dart';
import '../widgets.dart';

class AccountsPage extends StatefulWidget {
  const AccountsPage({super.key});

  @override
  State<AccountsPage> createState() => _AccountsPageState();
}

class _AccountsPageState extends State<AccountsPage> {
  List<Account>? _accounts;
  String _error = '';
  String _serverId = '';
  bool _working = false;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final state = AppScope.of(context);
    final id = state.current?.id ?? '';
    final up = state.connected;
    if (id != _serverId) {
      _serverId = id;
      _accounts = null;
      _load();
    } else if (up && !_wasUp && _accounts == null) {
      // The engine came up after this page first asked.
      _load();
    }
    _wasUp = up;
  }

  bool _wasUp = false;

  Future<void> _load() async {
    final client = AppScope.read(context).client;
    if (client == null) return;
    try {
      final a = await client.accounts();
      if (mounted) {
        setState(() {
          _accounts = a;
          _error = '';
        });
      }
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    }
  }

  Future<void> _busy(Future<void> Function() fn) async {
    setState(() => _working = true);
    try {
      await fn();
    } on ApiException catch (e) {
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => _working = false);
      await _load();
    }
  }

  Future<void> _register() async {
    final t = L.of(context);
    final req = await showDialog<(int, String)>(context: context, builder: (_) => const _RegisterDialog());
    if (req == null || !mounted) return;
    final client = AppScope.read(context).client!;
    await _busy(() async {
      try {
        final added = await client.register(req.$1, license: req.$2);
        if (mounted) showMessage(context, t.registered(added.length));
      } on RegisterError catch (e) {
        if (mounted) {
          showError(context, e.added.isEmpty ? e.message : '${t.registered(e.added.length)} ${e.message}');
        }
      }
    });
  }

  Future<void> _importText(String text) async {
    final t = L.of(context);
    final client = AppScope.read(context).client!;
    await _busy(() async {
      final res = await client.importAccounts(text);
      if (!mounted) return;
      var msg = t.imported(res.added.length);
      if (res.skipped.isNotEmpty) msg += ' ${t.skippedEntries(res.skipped.length)}';
      showMessage(context, msg);
    });
  }

  Future<void> _importFile() async {
    final files = await FilePicker.pickFiles(type: FileType.any);
    if (files.isEmpty || !mounted) return;
    final bytes = await files.first.readAsBytes();
    if (!mounted) return;
    await _importText(utf8.decode(bytes, allowMalformed: true));
  }

  Future<void> _paste() async {
    final t = L.of(context);
    final clip = await Clipboard.getData(Clipboard.kTextPlain);
    if (!mounted) return;
    final text = await showDialog<String>(
      context: context,
      builder: (ctx) {
        final c = TextEditingController(text: clip?.text ?? '');
        return AlertDialog(
          title: Text(t.pasteConfig),
          content: SizedBox(
            width: 480,
            child: TextField(
              controller: c,
              maxLines: 10,
              minLines: 6,
              textDirection: TextDirection.ltr,
              style: const TextStyle(fontFamily: kMonoFont, fontSize: 12),
              decoration: InputDecoration(hintText: t.pasteConfigHint, border: const OutlineInputBorder()),
            ),
          ),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx), child: Text(t.cancel)),
            FilledButton(onPressed: () => Navigator.pop(ctx, c.text), child: Text(t.import)),
          ],
        );
      },
    );
    if (text != null && text.trim().isNotEmpty) await _importText(text);
  }

  void _add() {
    final t = L.of(context);
    showModalBottomSheet<void>(
      context: context,
      showDragHandle: true,
      builder: (ctx) => SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            ListTile(
              leading: const Icon(Icons.person_add_alt),
              title: Text(t.registerNew),
              subtitle: Text(t.registerNewHint),
              onTap: () {
                Navigator.pop(ctx);
                _register();
              },
            ),
            ListTile(
              leading: const Icon(Icons.file_open_outlined),
              title: Text(t.importFile),
              subtitle: Text(t.importFileHint),
              onTap: () {
                Navigator.pop(ctx);
                _importFile();
              },
            ),
            ListTile(
              leading: const Icon(Icons.content_paste),
              title: Text(t.pasteConfig),
              onTap: () {
                Navigator.pop(ctx);
                _paste();
              },
            ),
          ],
        ),
      ),
    );
  }

  Future<void> _license(Account a) async {
    final t = L.of(context);
    final c = TextEditingController();
    final key = await showDialog<String>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(t.warpPlusKey),
        content: TextField(
          controller: c,
          autofocus: true,
          textDirection: TextDirection.ltr,
          decoration: InputDecoration(hintText: 'xxxxxxxx-xxxxxxxx-xxxxxxxx', helperText: t.warpPlusKeyHint),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx), child: Text(t.cancel)),
          FilledButton(onPressed: () => Navigator.pop(ctx, c.text.trim()), child: Text(t.apply)),
        ],
      ),
    );
    if (key == null || key.isEmpty || !mounted) return;
    final client = AppScope.read(context).client!;
    await _busy(() async {
      final acc = await client.applyLicense(a.id, key);
      if (mounted) showMessage(context, t.licenseApplied(acc.type));
    });
  }

  Future<void> _remove(Account a) async {
    final t = L.of(context);
    var unregister = false;
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, set) => AlertDialog(
          title: Text(t.removeAccountTitle(a.id)),
          content: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(a.slot > 0 ? t.removeAccountInUse(a.slot) : t.removeAccountMessage),
              const SizedBox(height: 8),
              CheckboxListTile(
                contentPadding: EdgeInsets.zero,
                value: unregister,
                onChanged: (v) => set(() => unregister = v ?? false),
                title: Text(t.alsoDeleteAtCloudflare),
              ),
            ],
          ),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx, false), child: Text(t.cancel)),
            FilledButton(
              style: FilledButton.styleFrom(backgroundColor: Theme.of(ctx).colorScheme.error),
              onPressed: () => Navigator.pop(ctx, true),
              child: Text(t.remove),
            ),
          ],
        ),
      ),
    );
    if (ok != true || !mounted) return;
    final client = AppScope.read(context).client!;
    await _busy(() => client.removeAccount(a.id, unregister: unregister));
  }

  @override
  Widget build(BuildContext context) {
    final t = L.of(context);
    final accounts = _accounts;
    final plus = accounts?.where((a) => a.premium).length ?? 0;
    final target = _plusTarget(accounts);
    final state = AppScope.of(context);
    if (state.localOff) {
      return ListView(
        children: [
          PageHeader(title: t.tabAccounts),
          const EngineOff(),
        ],
      );
    }
    final header = <Widget>[
      PageHeader(title: t.tabAccounts, subtitle: accounts == null ? null : t.accountsSummary(accounts.length, plus)),
      Padding(
        padding: const EdgeInsets.fromLTRB(20, 4, 20, 10),
        child: Row(
          children: [
            Expanded(
              child: FilledButton.icon(
                onPressed: _working ? null : _register,
                style: FilledButton.styleFrom(minimumSize: const Size(0, 52)),
                icon: const Icon(Icons.add),
                label: Text(t.register),
              ),
            ),
            const SizedBox(width: 10),
            Expanded(
              child: OutlinedButton.icon(
                onPressed: _working ? null : _add,
                style: OutlinedButton.styleFrom(
                  minimumSize: const Size(0, 52),
                  side: BorderSide(color: Theme.of(context).colorScheme.primary, width: 2),
                  foregroundColor: Theme.of(context).colorScheme.primary,
                ),
                icon: const Icon(Icons.download),
                label: Text(t.import),
              ),
            ),
          ],
        ),
      ),
      if (_working) const Padding(padding: EdgeInsets.symmetric(horizontal: 20), child: LinearProgressIndicator()),
    ];
    final List<Widget> rest;
    if (accounts == null) {
      rest = [
        _error.isNotEmpty
            ? ErrorView(message: _error, onRetry: _load)
            : const Padding(
                padding: EdgeInsets.all(32),
                child: Center(child: CircularProgressIndicator()),
              ),
      ];
    } else if (accounts.isEmpty) {
      rest = [ErrorView(message: t.noAccounts, icon: Icons.key_outlined)];
    } else {
      rest = [
        for (final a in accounts) _AccountTile(a, onLicense: _license, onRemove: _remove),
        if (target != null) _PlusCard(target, onApply: _license),
      ];
    }
    return RefreshIndicator(
      onRefresh: _load,
      child: ListView(padding: const EdgeInsets.only(bottom: 24), children: [...header, ...rest]),
    );
  }

  /// The account a WARP+ key would go to: a free one in use, else any free one.
  static Account? _plusTarget(List<Account>? accounts) {
    final free = accounts?.where((a) => !a.premium && a.state != 'broken').toList() ?? [];
    return free.where((a) => a.slot > 0).firstOrNull ?? free.firstOrNull;
  }
}

class _AccountTile extends StatelessWidget {
  const _AccountTile(this.a, {required this.onLicense, required this.onRemove});
  final Account a;
  final void Function(Account) onLicense;
  final void Function(Account) onRemove;

  @override
  Widget build(BuildContext context) {
    final t = L.of(context);
    final scheme = Theme.of(context).colorScheme;
    final sig = Signal.of(context);
    final where = a.state == 'broken'
        ? '${t.accountBroken}: ${a.error}'
        : a.state == 'disabled'
        ? t.accountDisabled
        : a.slot > 0
        ? t.inTunnel(a.slot)
        : t.spare;
    final fg = a.premium ? sig.onLavender : scheme.onSurface;
    return Card(
      color: a.premium ? sig.lavender : null,
      margin: const EdgeInsets.fromLTRB(20, 5, 20, 5),
      child: Padding(
        padding: const EdgeInsetsDirectional.fromSTEB(14, 12, 4, 12),
        child: Row(
          children: [
            Container(
              width: 44,
              height: 44,
              decoration: BoxDecoration(
                color: a.premium ? Colors.white.withValues(alpha: 0.6) : scheme.surface,
                borderRadius: BorderRadius.circular(16),
              ),
              child: Icon(Icons.key, color: a.premium ? sig.onLavender : scheme.primary, size: 20),
            ),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Text(
                        '#${a.index} ',
                        style: TextStyle(color: fg, fontWeight: FontWeight.w700),
                      ),
                      Flexible(
                        child: Ltr(
                          a.id,
                          style: kMono.copyWith(fontWeight: FontWeight.w700, fontSize: 15, color: fg),
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 2),
                  Wrap(
                    spacing: 6,
                    crossAxisAlignment: WrapCrossAlignment.center,
                    children: [
                      if (a.premium)
                        Container(
                          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 1),
                          decoration: BoxDecoration(color: sig.hero, borderRadius: BorderRadius.circular(8)),
                          child: Text(
                            'WARP+',
                            style: TextStyle(color: sig.lime, fontWeight: FontWeight.w800, fontSize: 12),
                          ),
                        ),
                      Text(
                        [if (!a.premium) t.free, a.tunnel == 'masque' ? 'MASQUE' : 'WireGuard', where].join(' · '),
                        style: TextStyle(fontSize: 13, color: a.premium ? sig.onLavender : sig.muted),
                      ),
                    ],
                  ),
                ],
              ),
            ),
            PopupMenuButton<String>(
              iconColor: fg,
              onSelected: (v) => switch (v) {
                'license' => onLicense(a),
                'copy' => copyText(context, a.id),
                _ => onRemove(a),
              },
              itemBuilder: (_) => [
                PopupMenuItem(value: 'license', child: Text(t.applyWarpPlus)),
                PopupMenuItem(value: 'copy', child: Text(t.copyId)),
                PopupMenuItem(
                  value: 'remove',
                  child: Text(t.remove, style: TextStyle(color: scheme.error)),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

/// "Have a WARP+ key?": applies one to a free account.
class _PlusCard extends StatelessWidget {
  const _PlusCard(this.target, {required this.onApply});
  final Account target;
  final void Function(Account) onApply;

  @override
  Widget build(BuildContext context) {
    final t = L.of(context);
    final sig = Signal.of(context);
    return Card(
      color: sig.coral,
      margin: const EdgeInsets.fromLTRB(20, 12, 20, 6),
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              t.haveWarpPlusKey,
              style: Theme.of(context).textTheme.headlineSmall?.copyWith(color: sig.onCoral, height: 1.1),
            ),
            const SizedBox(height: 6),
            Text(t.warpPlusPromo(target.index), style: TextStyle(color: sig.onCoral, fontSize: 13)),
            const SizedBox(height: 12),
            FilledButton(
              style: FilledButton.styleFrom(backgroundColor: const Color(0xFF161A1D), foregroundColor: Colors.white),
              onPressed: () => onApply(target),
              child: Text(t.applyWarpPlus),
            ),
          ],
        ),
      ),
    );
  }
}

class _RegisterDialog extends StatefulWidget {
  const _RegisterDialog();

  @override
  State<_RegisterDialog> createState() => _RegisterDialogState();
}

class _RegisterDialogState extends State<_RegisterDialog> {
  int _n = 1;
  final _license = TextEditingController();

  @override
  Widget build(BuildContext context) {
    final t = L.of(context);
    return AlertDialog(
      title: Text(t.registerNew),
      content: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(child: Text(t.howMany)),
              IconButton(onPressed: _n > 1 ? () => setState(() => _n--) : null, icon: const Icon(Icons.remove)),
              Text('$_n', style: Theme.of(context).textTheme.titleLarge),
              IconButton(onPressed: _n < 20 ? () => setState(() => _n++) : null, icon: const Icon(Icons.add)),
            ],
          ),
          const SizedBox(height: 8),
          TextField(
            controller: _license,
            textDirection: TextDirection.ltr,
            decoration: InputDecoration(labelText: t.warpPlusKeyOptional),
          ),
          const SizedBox(height: 12),
          Text(t.registerRateHint, style: Theme.of(context).textTheme.bodySmall),
        ],
      ),
      actions: [
        TextButton(onPressed: () => Navigator.pop(context), child: Text(t.cancel)),
        FilledButton(onPressed: () => Navigator.pop(context, (_n, _license.text.trim())), child: Text(t.register)),
      ],
    );
  }
}
