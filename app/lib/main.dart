import 'package:material_ui/material_ui.dart';

import 'src/app.dart';
import 'src/state.dart';

void main() {
  WidgetsFlutterBinding.ensureInitialized();
  final state = AppState();
  runApp(LightWarpApp(state: state));
  state.load();
}
