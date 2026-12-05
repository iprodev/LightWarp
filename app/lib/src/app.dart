import 'dart:ui' show AppExitResponse;

import 'package:cupertino_ui/cupertino_ui.dart' show CupertinoLocalizations, GlobalCupertinoLocalizations;
import 'package:flutter_localizations/flutter_localizations.dart' show GlobalWidgetsLocalizations;
import 'package:material_ui/material_ui.dart';

import '../l10n/app_localizations.dart';
import 'pages/shell.dart';
import 'state.dart';

class LightWarpApp extends StatefulWidget {
  const LightWarpApp({super.key, required this.state});
  final AppState state;

  @override
  State<LightWarpApp> createState() => _LightWarpAppState();
}

class _LightWarpAppState extends State<LightWarpApp> {
  late final AppLifecycleListener _life;

  @override
  void initState() {
    super.initState();
    _life = AppLifecycleListener(
      onResume: () => widget.state.setActive(true),
      onPause: () => widget.state.setActive(false),
      onExitRequested: () async {
        // Desktop: the engine stops with the app.
        await widget.state.shutdown();
        return AppExitResponse.exit;
      },
    );
  }

  @override
  void dispose() {
    _life.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return AppScope(
      state: widget.state,
      child: ListenableBuilder(
        listenable: widget.state,
        builder: (context, _) => MaterialApp(
          title: 'LightWarp',
          debugShowCheckedModeBanner: false,
          theme: _theme(Brightness.light),
          darkTheme: _theme(Brightness.dark),
          themeMode: widget.state.themeMode,
          locale: widget.state.locale,
          // English first: it is the fallback for a system language the app
          // does not have.
          supportedLocales: [const Locale('en'), ...L.supportedLocales.where((l) => l.languageCode != 'en')],
          localizationsDelegates: const [
            L.delegate,
            // Flutter has no Sorani texts for its own widgets: use Persian
            // ones (same script, right to left).
            _Fallback<MaterialLocalizations>(GlobalMaterialLocalizations.delegate),
            _Fallback<CupertinoLocalizations>(GlobalCupertinoLocalizations.delegate),
            _Fallback<WidgetsLocalizations>(GlobalWidgetsLocalizations.delegate),
            ...GlobalMaterialLocalizations.delegates,
          ],
          home: const Shell(),
        ),
      ),
    );
  }

  static ThemeData _theme(Brightness b) => ThemeData(
    useMaterial3: true,
    brightness: b,
    colorSchemeSeed: const Color(0xFFF38020),
    visualDensity: VisualDensity.standard,
  );
}

/// Loads [Locale('fa')] texts of [inner] for Kurdish Sorani.
class _Fallback<T> extends LocalizationsDelegate<T> {
  const _Fallback(this.inner);
  final LocalizationsDelegate<T> inner;

  @override
  bool isSupported(Locale locale) => locale.languageCode == 'ckb';

  @override
  Future<T> load(Locale locale) => inner.load(const Locale('fa'));

  @override
  bool shouldReload(_Fallback<T> old) => false;

  @override
  Type get type => T;
}
