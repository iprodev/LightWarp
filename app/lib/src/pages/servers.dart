import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../../l10n/app_localizations.dart';
import '../api.dart';
import '../servers.dart';
import '../state.dart';
import '../theme.dart';
import '../widgets.dart';

/// This device and the remote servers; pick one to manage or add another.
class ServersPage extends StatelessWidget {
  const ServersPage({super.key, this.firstRun = false});

  /// No server yet: a welcome screen instead of a list.
  final bool firstRun;

  @override
  Widget build(BuildContext context) {
    final t = L.of(context);
    final state = AppScope.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(firstRun ? 'LightWarp' : t.servers), automaticallyImplyLeading: !firstRun),
      body: ListView(
        padding: const EdgeInsets.only(top: 8, bottom: 96),
        children: [
          if (firstRun)
            Padding(
              padding: const EdgeInsets.all(24),
              child: Column(
                children: [
                  Icon(Icons.shield_outlined, size: 64, color: Theme.of(context).colorScheme.primary),
                  const SizedBox(height: 16),
                  Text(t.welcome, style: Theme.of(context).textTheme.titleLarge, textAlign: TextAlign.center),
                  const SizedBox(height: 8),
                  Text(t.welcomeRemote, textAlign: TextAlign.center),
                  if (state.engineError.isNotEmpty) ...[
                    const SizedBox(height: 16),
                    Text(
                      state.engineError,
                      textAlign: TextAlign.center,
                      style: TextStyle(color: Theme.of(context).colorScheme.error),
                    ),
                  ],
                ],
              ),
            ),
          for (final s in state.servers)
            Card(
              margin: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
              child: ListTile(
                leading: Icon(s.local ? Icons.smartphone : Icons.dns_outlined),
                title: Text(s.local ? t.thisDevice : s.name),
                subtitle: Text(
                  s.local ? t.thisDeviceHint : '${s.endpoint.display}${s.tls ? ' · TLS' : ''}',
                  textDirection: s.local ? null : TextDirection.ltr,
                ),
                selected: state.current?.id == s.id,
                trailing: s.local
                    ? null
                    : PopupMenuButton<String>(
                        onSelected: (v) async {
                          if (v == 'edit') {
                            await showDialog<void>(
                              context: context,
                              builder: (_) => _ServerDialog(edit: s),
                            );
                          } else if (await confirm(
                            context,
                            title: t.removeServerTitle(s.name),
                            action: t.remove,
                            danger: true,
                          )) {
                            await state.removeServer(s);
                          }
                        },
                        itemBuilder: (_) => [
                          PopupMenuItem(value: 'edit', child: Text(t.edit)),
                          PopupMenuItem(value: 'remove', child: Text(t.remove)),
                        ],
                      ),
                onTap: () async {
                  await state.select(s);
                  if (context.mounted && Navigator.canPop(context)) Navigator.pop(context);
                },
              ),
            ),
          Padding(
            padding: const EdgeInsets.all(16),
            child: Text(t.addServerHelp, style: Theme.of(context).textTheme.bodySmall),
          ),
        ],
      ),
      floatingActionButton: FloatingActionButton.extended(
        onPressed: () => showDialog<void>(context: context, builder: (_) => const _ServerDialog()),
        icon: const Icon(Icons.add),
        label: Text(t.addServer),
      ),
    );
  }
}

/// Adds a server from a link, or edits one by hand.
class _ServerDialog extends StatefulWidget {
  const _ServerDialog({this.edit});
  final Server? edit;

  @override
  State<_ServerDialog> createState() => _ServerDialogState();
}

class _ServerDialogState extends State<_ServerDialog> {
  final _link = TextEditingController();
  final _name = TextEditingController();
  final _host = TextEditingController();
  final _port = TextEditingController(text: '9090');
  final _token = TextEditingController();
  final _fp = TextEditingController();
  bool _tls = true;
  bool _manual = false;
  bool _testing = false;
  String _error = '';

  @override
  void initState() {
    super.initState();
    final s = widget.edit;
    if (s != null) {
      _manual = true;
      _name.text = s.name;
      _host.text = s.host;
      _port.text = '${s.port}';
      _token.text = s.token;
      _fp.text = s.fingerprint;
      _tls = s.tls;
    } else {
      Clipboard.getData(Clipboard.kTextPlain).then((c) {
        final text = c?.text?.trim() ?? '';
        if (text.startsWith('lightwarp://') && mounted && _link.text.isEmpty) {
          setState(() => _link.text = text);
        }
      });
    }
  }

  Server? _build() {
    final t = L.of(context);
    try {
      if (!_manual) return parseLink(_link.text, id: widget.edit?.id);
      final port = int.tryParse(_port.text.trim());
      if (_host.text.trim().isEmpty || port == null || port < 1 || port > 65535) {
        throw LinkError(t.hostPortRequired);
      }
      final fp = _fp.text.trim().toLowerCase().replaceAll(':', '');
      if (_tls && !RegExp(r'^[0-9a-f]{64}$').hasMatch(fp)) throw LinkError(t.fingerprintRequired);
      return Server(
        id: widget.edit?.id ?? newServerId(),
        name: _name.text.trim().isEmpty ? _host.text.trim() : _name.text.trim(),
        host: _host.text.trim(),
        port: port,
        tls: _tls,
        token: _token.text.trim(),
        fingerprint: fp,
      );
    } on LinkError catch (e) {
      setState(() => _error = e.message);
      return null;
    }
  }

  Future<void> _save() async {
    final s = _build();
    if (s == null) return;
    final state = AppScope.read(context);
    final t = L.of(context);
    setState(() {
      _testing = true;
      _error = '';
    });
    final client = state.newClient(s.endpoint);
    try {
      await client.status();
    } on ApiException catch (e) {
      if (mounted) {
        setState(() {
          _testing = false;
          _error = e.unauthorized ? t.wrongToken : t.cannotReach(e.message);
        });
      }
      return;
    } finally {
      client.close();
    }
    final edit = widget.edit;
    if (edit != null) {
      edit
        ..name = s.name
        ..host = s.host
        ..port = s.port
        ..tls = s.tls
        ..token = s.token
        ..fingerprint = s.fingerprint;
      await state.updateServer(edit);
    } else {
      await state.addServer(s);
    }
    if (mounted) Navigator.pop(context);
  }

  @override
  Widget build(BuildContext context) {
    final t = L.of(context);
    Widget field(TextEditingController c, String label, {bool ltr = true, TextInputType? type, bool secret = false}) =>
        Padding(
          padding: const EdgeInsets.only(bottom: 12),
          child: TextField(
            controller: c,
            keyboardType: type,
            obscureText: secret,
            textDirection: ltr ? TextDirection.ltr : null,
            decoration: InputDecoration(labelText: label, border: const OutlineInputBorder()),
          ),
        );
    return AlertDialog(
      title: Text(widget.edit == null ? t.addServer : t.editServer),
      content: SizedBox(
        width: 460,
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              if (!_manual) ...[
                Text(t.pasteLinkHelp),
                const SizedBox(height: 12),
                TextField(
                  controller: _link,
                  minLines: 2,
                  maxLines: 4,
                  textDirection: TextDirection.ltr,
                  style: const TextStyle(fontFamily: kMonoFont, fontSize: 12),
                  decoration: InputDecoration(
                    labelText: t.serverLink,
                    hintText: 'lightwarp://203.0.113.5:9090?token=…',
                    border: const OutlineInputBorder(),
                    suffixIcon: IconButton(
                      tooltip: t.paste,
                      icon: const Icon(Icons.content_paste),
                      onPressed: () async {
                        final c = await Clipboard.getData(Clipboard.kTextPlain);
                        if (c?.text != null) setState(() => _link.text = c!.text!.trim());
                      },
                    ),
                  ),
                ),
                TextButton(onPressed: () => setState(() => _manual = true), child: Text(t.enterManually)),
              ] else ...[
                field(_name, t.serverName, ltr: false),
                field(_host, t.host),
                field(_port, t.port, type: TextInputType.number),
                field(_token, t.apiToken, secret: true),
                SwitchListTile(
                  contentPadding: EdgeInsets.zero,
                  title: const Text('TLS (HTTPS)'),
                  value: _tls,
                  onChanged: (v) => setState(() => _tls = v),
                ),
                if (_tls) field(_fp, t.fingerprint),
              ],
              if (_error.isNotEmpty) Text(_error, style: TextStyle(color: Theme.of(context).colorScheme.error)),
            ],
          ),
        ),
      ),
      actions: [
        TextButton(onPressed: () => Navigator.pop(context), child: Text(t.cancel)),
        FilledButton(
          onPressed: _testing ? null : _save,
          child: _testing
              ? const SizedBox(width: 18, height: 18, child: CircularProgressIndicator(strokeWidth: 2))
              : Text(widget.edit == null ? t.connect : t.save),
        ),
      ],
    );
  }
}
