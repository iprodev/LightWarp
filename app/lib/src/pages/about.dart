import 'package:material_ui/material_ui.dart';

import '../../l10n/app_localizations.dart';
import '../state.dart';
import '../version.dart';

class AboutPage extends StatelessWidget {
  const AboutPage({super.key});

  @override
  Widget build(BuildContext context) {
    final t = L.of(context);
    final state = AppScope.of(context);
    final info = state.info;
    Widget row(String label, String value) => ListTile(
      dense: true,
      title: Text(label),
      trailing: Text(value, textDirection: TextDirection.ltr),
    );
    return Scaffold(
      appBar: AppBar(title: Text(t.about)),
      body: ListView(
        children: [
          const SizedBox(height: 24),
          Icon(Icons.shield, size: 72, color: Theme.of(context).colorScheme.primary),
          const SizedBox(height: 8),
          Center(child: Text('LightWarp', style: Theme.of(context).textTheme.headlineSmall)),
          Padding(
            padding: const EdgeInsets.all(16),
            child: Text(t.aboutText, textAlign: TextAlign.center),
          ),
          row(t.appVersion, appVersion),
          if (info != null) ...[
            row(t.engineVersion, info.version),
            row(t.engineSystem, '${info.os}/${info.arch}'),
            if (info.configPath.isNotEmpty) row(t.configFile, info.configPath),
          ],
          const ListTile(
            dense: true,
            title: Text('github.com/iprodev/LightWarp', textAlign: TextAlign.center, textDirection: TextDirection.ltr),
          ),
          const ListTile(
            dense: true,
            title: Text(
              'MIT © 2026 Hemin Chawroka Yekshava',
              textAlign: TextAlign.center,
              textDirection: TextDirection.ltr,
            ),
          ),
        ],
      ),
    );
  }
}
