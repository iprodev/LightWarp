import 'dart:convert';

import 'package:file_picker/file_picker.dart';
import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../../l10n/app_localizations.dart';
import '../api.dart';
import '../state.dart';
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
    final id = AppScope.of(context).current?.id ?? '';
    if (id != _serverId) {
      _serverId = id;
      _accounts = null;
      _load();
    }
  }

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
              style: const TextStyle(fontFamily: 'monospace', fontSize: 12),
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
    Widget body;
    if (accounts == null) {
      body = _error.isNotEmpty
          ? ErrorView(message: _error, onRetry: _load)
          : const Center(child: CircularProgressIndicator());
    } else if (accounts.isEmpty) {
      body = ErrorView(message: t.noAccounts, icon: Icons.badge_outlined);
    } else {
      body = RefreshIndicator(
        onRefresh: _load,
        child: ListView(
          padding: const EdgeInsets.only(top: 8, bottom: 88),
          children: [for (final a in accounts) _AccountTile(a, onLicense: _license, onRemove: _remove)],
        ),
      );
    }
    return Scaffold(
      body: Column(
        children: [
          if (_working) const LinearProgressIndicator(),
          Expanded(child: body),
        ],
      ),
      floatingActionButton: FloatingActionButton.extended(
        onPressed: _working ? null : _add,
        icon: const Icon(Icons.add),
        label: Text(t.addAccounts),
      ),
    );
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
    final where = a.state == 'broken'
        ? '${t.accountBroken}: ${a.error}'
        : a.state == 'disabled'
        ? t.accountDisabled
        : a.slot > 0
        ? t.inTunnel(a.slot)
        : t.spare;
    return Card(
      margin: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
      child: ListTile(
        leading: CircleAvatar(
          backgroundColor: a.premium ? Colors.amber.shade200 : scheme.secondaryContainer,
          child: Icon(a.premium ? Icons.star : Icons.person_outline, color: a.premium ? Colors.brown : null),
        ),
        title: Row(
          children: [
            Text('#${a.index}  '),
            Flexible(
              child: Text(
                a.id,
                textDirection: TextDirection.ltr,
                style: const TextStyle(fontFamily: 'monospace'),
              ),
            ),
          ],
        ),
        subtitle: Text(
          [a.premium ? 'WARP+' : t.free, a.tunnel == 'masque' ? 'MASQUE' : 'WireGuard', where].join(' · '),
        ),
        trailing: PopupMenuButton<String>(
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
