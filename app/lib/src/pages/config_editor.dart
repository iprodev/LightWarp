import 'package:material_ui/material_ui.dart';

import '../../l10n/app_localizations.dart';
import '../api.dart';
import '../state.dart';
import '../theme.dart';
import '../widgets.dart';

/// The whole config file as text; LightWarp checks it before saving.
class ConfigEditorPage extends StatefulWidget {
  const ConfigEditorPage({super.key});

  @override
  State<ConfigEditorPage> createState() => _ConfigEditorPageState();
}

class _ConfigEditorPageState extends State<ConfigEditorPage> {
  final _text = TextEditingController();
  ConfigFile? _cfg;
  String _error = '';
  bool _saving = false;
  String _original = '';

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final cfg = await AppScope.read(context).client!.config();
      if (!mounted) return;
      setState(() {
        _cfg = cfg;
        _original = cfg.yaml;
        _text.text = cfg.yaml;
        _error = '';
      });
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    }
  }

  Future<void> _save() async {
    final t = L.of(context);
    final state = AppScope.read(context);
    setState(() => _saving = true);
    try {
      final res = await state.client!.saveConfig(_text.text);
      _original = _text.text;
      await state.refresh();
      if (!mounted) return;
      if (res.restart.isEmpty) {
        showMessage(context, t.settingsSaved);
      } else if (await confirm(
        context,
        title: t.restartNeeded,
        message: t.restartNeededMessage(res.restart.join(', ')),
        action: t.restartNow,
      )) {
        await state.restart();
      }
    } on ApiException catch (e) {
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => _saving = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = L.of(context);
    final cfg = _cfg;
    final editable = cfg?.editable ?? false;
    return PopScope(
      canPop: _text.text == _original,
      onPopInvokedWithResult: (didPop, _) async {
        if (didPop) return;
        if (await confirm(context, title: t.discardChanges, action: t.discard, danger: true) && context.mounted) {
          _original = _text.text;
          Navigator.pop(context);
        }
      },
      child: Scaffold(
        appBar: AppBar(
          title: Text(t.editConfig),
          actions: [
            if (editable)
              IconButton(
                tooltip: t.save,
                onPressed: _saving ? null : _save,
                icon: _saving
                    ? const SizedBox(width: 20, height: 20, child: CircularProgressIndicator(strokeWidth: 2))
                    : const Icon(Icons.save),
              ),
          ],
        ),
        body: cfg == null
            ? (_error.isNotEmpty
                  ? ErrorView(message: _error, onRetry: _load)
                  : const Center(child: CircularProgressIndicator()))
            : Column(
                children: [
                  if (cfg.path.isNotEmpty)
                    ListTile(
                      dense: true,
                      leading: Icon(editable ? Icons.description_outlined : Icons.lock_outline),
                      title: Text(cfg.path, textDirection: TextDirection.ltr),
                      subtitle: editable ? null : Text(t.readOnlyConfig(cfg.path)),
                    ),
                  Expanded(
                    child: Padding(
                      padding: const EdgeInsets.fromLTRB(8, 0, 8, 8),
                      child: TextField(
                        controller: _text,
                        readOnly: !editable,
                        expands: true,
                        maxLines: null,
                        textAlignVertical: TextAlignVertical.top,
                        textDirection: TextDirection.ltr,
                        keyboardType: TextInputType.multiline,
                        onChanged: (_) => setState(() {}),
                        style: const TextStyle(fontFamily: kMonoFont, fontSize: 13, height: 1.35),
                        decoration: const InputDecoration(border: OutlineInputBorder()),
                      ),
                    ),
                  ),
                ],
              ),
      ),
    );
  }
}
