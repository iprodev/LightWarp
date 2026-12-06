import 'package:material_ui/material_ui.dart';

import '../../l10n/app_localizations.dart';
import '../api.dart';
import '../state.dart';
import '../widgets.dart';

/// `lightwarp doctor` on the server: what blocks WARP on that network.
class DoctorPage extends StatefulWidget {
  const DoctorPage({super.key});

  @override
  State<DoctorPage> createState() => _DoctorPageState();
}

class _DoctorPageState extends State<DoctorPage> {
  List<DoctorResult>? _results;
  String _error = '';
  bool _running = false;

  @override
  void initState() {
    super.initState();
    _run();
  }

  Future<void> _run() async {
    setState(() {
      _running = true;
      _error = '';
    });
    final state = AppScope.read(context);
    try {
      // With LightWarp off on this device, its binary runs the checks.
      final r = state.localOff && state.engine != null ? await state.engine!.doctor() : await state.client!.doctor();
      if (mounted) setState(() => _results = r);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } on Exception catch (e) {
      if (mounted) setState(() => _error = '$e');
    } finally {
      if (mounted) setState(() => _running = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = L.of(context);
    final scheme = Theme.of(context).colorScheme;
    final results = _results;
    final fails = results?.where((r) => r.level == 'fail').length ?? 0;
    final warns = results?.where((r) => r.level == 'warn').length ?? 0;
    return Scaffold(
      appBar: AppBar(
        title: Text(t.doctor),
        actions: [IconButton(tooltip: t.runAgain, onPressed: _running ? null : _run, icon: const Icon(Icons.refresh))],
      ),
      body: _running && results == null
          ? Center(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [const CircularProgressIndicator(), const SizedBox(height: 16), Text(t.doctorRunning)],
              ),
            )
          : results == null
          ? ErrorView(message: _error, onRetry: _run)
          : ListView(
              padding: const EdgeInsets.only(bottom: 24),
              children: [
                if (_running) const LinearProgressIndicator(),
                ListTile(
                  leading: Icon(
                    fails > 0 ? Icons.error_outline : (warns > 0 ? Icons.warning_amber : Icons.check_circle_outline),
                    color: fails > 0 ? scheme.error : (warns > 0 ? Colors.orange : Colors.green),
                    size: 32,
                  ),
                  title: Text(
                    fails > 0
                        ? t.doctorProblems(fails, warns)
                        : (warns > 0 ? t.doctorWarnings(warns) : t.doctorAllGood),
                  ),
                ),
                for (final r in results)
                  Card(
                    margin: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
                    child: ListTile(
                      leading: Icon(
                        switch (r.level) {
                          'ok' => Icons.check_circle,
                          'warn' => Icons.warning_amber,
                          'fail' => Icons.cancel,
                          _ => Icons.remove_circle_outline,
                        },
                        color: switch (r.level) {
                          'ok' => Colors.green,
                          'warn' => Colors.orange,
                          'fail' => scheme.error,
                          _ => scheme.outline,
                        },
                      ),
                      title: Text(r.check, textDirection: TextDirection.ltr),
                      subtitle: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          SelectableText(r.detail, textDirection: TextDirection.ltr),
                          if (r.hint.isNotEmpty) ...[
                            const SizedBox(height: 4),
                            SelectableText(
                              '→ ${r.hint}',
                              textDirection: TextDirection.ltr,
                              style: TextStyle(color: scheme.primary),
                            ),
                          ],
                        ],
                      ),
                    ),
                  ),
              ],
            ),
    );
  }
}
