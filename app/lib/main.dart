import 'package:flutter/foundation.dart' show LicenseEntryWithLineBreaks, LicenseRegistry;
import 'package:flutter/services.dart' show rootBundle;
import 'package:material_ui/material_ui.dart';

import 'src/app.dart';
import 'src/state.dart';

void main() {
  WidgetsFlutterBinding.ensureInitialized();
  // The bundled fonts' licenses, for the licenses page.
  LicenseRegistry.addLicense(() async* {
    for (final (font, file) in [
      ('Vazirmatn', 'Vazirmatn-OFL.txt'),
      ('Lalezar', 'Lalezar-OFL.txt'),
      ('JetBrains Mono', 'JetBrainsMono-OFL.txt'),
    ]) {
      yield LicenseEntryWithLineBreaks([font], await rootBundle.loadString('assets/fonts/licenses/$file'));
    }
  });
  final state = AppState();
  runApp(LightWarpApp(state: state));
  state.load();
}
