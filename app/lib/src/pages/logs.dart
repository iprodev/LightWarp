import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../../l10n/app_localizations.dart';
import '../api.dart';
import '../state.dart';
import '../theme.dart';
import '../widgets.dart';

/// The last lines LightWarp logged, followed live.
class LogsPage extends StatefulWidget {
  const LogsPage({super.key});

  @override
  State<LogsPage> createState() => _LogsPageState();
}

class _LogsPageState extends State<LogsPage> {
  final List<LogEntry> _lines = [];
  final _scroll = ScrollController();
  Timer? _timer;
  String _error = '';
  bool _follow = true;

  @override
  void initState() {
    super.initState();
    _poll();
    _timer = Timer.periodic(const Duration(seconds: 2), (_) => _poll());
  }

  @override
  void dispose() {
    _timer?.cancel();
    _scroll.dispose();
    super.dispose();
  }

  /// What the engine on this device printed before it stopped (when it is
  /// off, its API has no logs to give).
  String _engineTail = '';

  Future<void> _poll() async {
    final state = AppScope.read(context);
    final client = state.client;
    if (client == null) return;
    if (state.localOff && state.engine != null) {
      final tail = await state.engine!.lastError();
      if (mounted && tail != _engineTail) setState(() => _engineTail = tail);
      return;
    }
    try {
      final after = _lines.isEmpty ? 0 : _lines.last.seq;
      final fresh = await client.logs(after: after);
      if (!mounted) return;
      setState(() {
        _error = '';
        _lines.addAll(fresh);
        if (_lines.length > 2000) _lines.removeRange(0, _lines.length - 2000);
      });
      if (fresh.isNotEmpty && _follow) {
        WidgetsBinding.instance.addPostFrameCallback((_) {
          if (_scroll.hasClients) _scroll.jumpTo(_scroll.position.maxScrollExtent);
        });
      }
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = L.of(context);
    final scheme = Theme.of(context).colorScheme;
    Color levelColor(String l) => switch (l) {
      'ERROR' => scheme.error,
      'WARN' => Colors.orange,
      'DEBUG' => scheme.outline,
      _ => scheme.onSurface,
    };
    return Scaffold(
      appBar: AppBar(
        title: Text(t.logs),
        actions: [
          IconButton(
            tooltip: t.copy,
            icon: const Icon(Icons.copy_all_outlined),
            onPressed: _lines.isEmpty ? null : () => copyText(context, _lines.map(_format).join('\n')),
          ),
          IconButton(
            tooltip: t.followLogs,
            isSelected: _follow,
            icon: const Icon(Icons.vertical_align_bottom),
            onPressed: () => setState(() => _follow = !_follow),
          ),
        ],
      ),
      body: AppScope.of(context).localOff
          ? ListView(
              children: [
                const EngineOff(),
                if (_engineTail.isNotEmpty)
                  Section(
                    title: t.engineOutput,
                    padding: const EdgeInsets.fromLTRB(0, 8, 0, 12),
                    children: [
                      Padding(
                        padding: const EdgeInsets.symmetric(horizontal: 16),
                        child: SelectableText(
                          _engineTail,
                          textDirection: TextDirection.ltr,
                          style: const TextStyle(fontFamily: kMonoFont, fontSize: 12),
                        ),
                      ),
                      Align(
                        alignment: AlignmentDirectional.centerEnd,
                        child: TextButton.icon(
                          onPressed: () => copyText(context, _engineTail),
                          icon: const Icon(Icons.copy_all_outlined),
                          label: Text(t.copy),
                        ),
                      ),
                    ],
                  ),
              ],
            )
          : _lines.isEmpty
          ? (_error.isNotEmpty
                ? ErrorView(message: _error, onRetry: _poll)
                : const Center(child: CircularProgressIndicator()))
          : Directionality(
              textDirection: TextDirection.ltr,
              child: ListView.builder(
                controller: _scroll,
                padding: const EdgeInsets.all(8),
                itemCount: _lines.length,
                itemBuilder: (_, i) {
                  final l = _lines[i];
                  return Padding(
                    padding: const EdgeInsets.symmetric(vertical: 2),
                    child: SelectableText.rich(
                      TextSpan(
                        style: const TextStyle(fontFamily: kMonoFont, fontSize: 12),
                        children: [
                          TextSpan(
                            text: '${_time(l)} ',
                            style: TextStyle(color: scheme.outline),
                          ),
                          TextSpan(
                            text: '${l.level.padRight(5)} ',
                            style: TextStyle(color: levelColor(l.level), fontWeight: FontWeight.bold),
                          ),
                          TextSpan(text: l.msg),
                          if (l.attrs.isNotEmpty)
                            TextSpan(
                              text: '  ${l.attrs}',
                              style: TextStyle(color: scheme.outline),
                            ),
                        ],
                      ),
                    ),
                  );
                },
              ),
            ),
    );
  }

  static String _time(LogEntry l) {
    final t = l.time?.toLocal();
    if (t == null) return '';
    String two(int n) => n.toString().padLeft(2, '0');
    return '${two(t.hour)}:${two(t.minute)}:${two(t.second)}';
  }

  static String _format(LogEntry l) => '${l.time?.toIso8601String() ?? ''} ${l.level} ${l.msg} ${l.attrs}'.trim();
}
