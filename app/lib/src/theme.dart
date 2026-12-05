// The "Signal" look: a deep teal block with an acid-lime accent on warm sand,
// bold Lalezar headings, Vazirmatn text and JetBrains Mono for addresses.
// The fonts ship with the app (assets/fonts), so nothing is downloaded.
import 'package:material_ui/material_ui.dart';

const kBodyFont = 'Vazirmatn';
const kDisplayFont = 'Lalezar';
const kMonoFont = 'JetBrainsMono';

/// IP addresses, ports, sizes.
const kMono = TextStyle(fontFamily: kMonoFont, fontFamilyFallback: [kBodyFont]);

/// The colors of the Signal palette that Material's scheme has no slot for.
@immutable
class Signal extends ThemeExtension<Signal> {
  const Signal({
    required this.hero,
    required this.heroIdle,
    required this.onHero,
    required this.lime,
    required this.onLime,
    required this.coral,
    required this.onCoral,
    required this.lavender,
    required this.onLavender,
    required this.muted,
  });

  /// The home block while connected, and while not.
  final Color hero, heroIdle, onHero;

  /// The accent: the power button, signal bars, the selected tab's icon.
  final Color lime, onLime;

  /// Tiles: download (coral) and upload (lavender); coral also marks a
  /// tunnel that does not work.
  final Color coral, onCoral, lavender, onLavender;

  /// Secondary text.
  final Color muted;

  static Signal of(BuildContext context) => Theme.of(context).extension<Signal>()!;

  static const light = Signal(
    hero: Color(0xFF0F3D3E),
    heroIdle: Color(0xFF2A2E33),
    onHero: Colors.white,
    lime: Color(0xFFD4FF3A),
    onLime: Color(0xFF0F3D3E),
    coral: Color(0xFFFF8A65),
    onCoral: Color(0xFF1B1210),
    lavender: Color(0xFFC9B8FF),
    onLavender: Color(0xFF17122B),
    muted: Color(0xFF4D5459),
  );

  static const dark = Signal(
    hero: Color(0xFF124748),
    heroIdle: Color(0xFF23282D),
    onHero: Colors.white,
    lime: Color(0xFFD4FF3A),
    onLime: Color(0xFF0F3D3E),
    coral: Color(0xFFFF8A65),
    onCoral: Color(0xFF1B1210),
    lavender: Color(0xFFC9B8FF),
    onLavender: Color(0xFF17122B),
    muted: Color(0xFFA3ADAB),
  );

  @override
  Signal copyWith({
    Color? hero,
    Color? heroIdle,
    Color? onHero,
    Color? lime,
    Color? onLime,
    Color? coral,
    Color? onCoral,
    Color? lavender,
    Color? onLavender,
    Color? muted,
  }) => Signal(
    hero: hero ?? this.hero,
    heroIdle: heroIdle ?? this.heroIdle,
    onHero: onHero ?? this.onHero,
    lime: lime ?? this.lime,
    onLime: onLime ?? this.onLime,
    coral: coral ?? this.coral,
    onCoral: onCoral ?? this.onCoral,
    lavender: lavender ?? this.lavender,
    onLavender: onLavender ?? this.onLavender,
    muted: muted ?? this.muted,
  );

  @override
  Signal lerp(Signal? other, double t) {
    if (other == null) return this;
    Color c(Color a, Color b) => Color.lerp(a, b, t)!;
    return Signal(
      hero: c(hero, other.hero),
      heroIdle: c(heroIdle, other.heroIdle),
      onHero: c(onHero, other.onHero),
      lime: c(lime, other.lime),
      onLime: c(onLime, other.onLime),
      coral: c(coral, other.coral),
      onCoral: c(onCoral, other.onCoral),
      lavender: c(lavender, other.lavender),
      onLavender: c(onLavender, other.onLavender),
      muted: c(muted, other.muted),
    );
  }
}

ThemeData signalTheme(Brightness b) {
  final dark = b == Brightness.dark;
  final sig = dark ? Signal.dark : Signal.light;
  const teal = Color(0xFF0F3D3E);
  final scheme = ColorScheme(
    brightness: b,
    primary: dark ? sig.lime : teal,
    onPrimary: dark ? teal : sig.lime,
    primaryContainer: dark ? const Color(0xFF124748) : const Color(0xFFDCEBE8),
    onPrimaryContainer: dark ? const Color(0xFFE4F2EF) : teal,
    secondary: sig.lime,
    onSecondary: teal,
    secondaryContainer: dark ? const Color(0xFF124748) : teal,
    onSecondaryContainer: sig.lime,
    tertiary: dark ? sig.coral : const Color(0xFF9A3412),
    onTertiary: dark ? sig.onCoral : Colors.white,
    tertiaryContainer: sig.lavender,
    onTertiaryContainer: sig.onLavender,
    error: dark ? const Color(0xFFFFB4A9) : const Color(0xFFB3261E),
    onError: dark ? const Color(0xFF5F1410) : Colors.white,
    errorContainer: sig.coral,
    onErrorContainer: sig.onCoral,
    surface: dark ? const Color(0xFF0B1214) : const Color(0xFFF3F0EA),
    onSurface: dark ? const Color(0xFFE8ECEA) : const Color(0xFF161A1D),
    onSurfaceVariant: sig.muted,
    surfaceContainerLowest: dark ? const Color(0xFF101A1C) : Colors.white,
    surfaceContainerLow: dark ? const Color(0xFF152022) : Colors.white,
    surfaceContainer: dark ? const Color(0xFF182426) : const Color(0xFFFBFAF7),
    surfaceContainerHigh: dark ? const Color(0xFF1D2A2C) : const Color(0xFFEDE9E1),
    surfaceContainerHighest: dark ? const Color(0xFF243336) : const Color(0xFFE5E0D6),
    outline: dark ? const Color(0xFF47605E) : const Color(0xFFB8B1A4),
    outlineVariant: dark ? const Color(0xFF2A3A3C) : const Color(0xFFE6E1D7),
    inverseSurface: dark ? const Color(0xFFE8ECEA) : const Color(0xFF161A1D),
    onInverseSurface: dark ? const Color(0xFF161A1D) : const Color(0xFFF3F0EA),
    inversePrimary: dark ? teal : sig.lime,
    shadow: Colors.black,
    scrim: Colors.black,
  );

  final base = Typography.material2021(platform: TargetPlatform.android).black
      .apply(fontFamily: kBodyFont, bodyColor: scheme.onSurface, displayColor: scheme.onSurface);
  TextStyle? display(TextStyle? s) =>
      s?.copyWith(fontFamily: kDisplayFont, fontFamilyFallback: const [kBodyFont], fontWeight: FontWeight.w400);
  final text = base.copyWith(
    displayLarge: display(base.displayLarge),
    displayMedium: display(base.displayMedium),
    displaySmall: display(base.displaySmall),
    headlineLarge: display(base.headlineLarge),
    headlineMedium: display(base.headlineMedium),
    headlineSmall: display(base.headlineSmall),
    titleMedium: base.titleMedium?.copyWith(fontWeight: FontWeight.w700),
    titleSmall: base.titleSmall?.copyWith(fontWeight: FontWeight.w800),
    labelLarge: base.labelLarge?.copyWith(fontWeight: FontWeight.w700),
  );

  const stadium = StadiumBorder();
  final card = dark ? const Color(0xFF152022) : Colors.white;
  return ThemeData(
    useMaterial3: true,
    brightness: b,
    colorScheme: scheme,
    textTheme: text,
    fontFamily: kBodyFont,
    scaffoldBackgroundColor: scheme.surface,
    visualDensity: VisualDensity.standard,
    extensions: [sig],
    appBarTheme: AppBarTheme(
      backgroundColor: scheme.surface,
      foregroundColor: scheme.onSurface,
      surfaceTintColor: Colors.transparent,
      elevation: 0,
      scrolledUnderElevation: 0,
      // No color: the bar's foreground color (white over the home block).
      titleTextStyle: const TextStyle(fontFamily: kBodyFont, fontSize: 16, fontWeight: FontWeight.w700),
    ),
    cardTheme: CardThemeData(
      color: card,
      surfaceTintColor: Colors.transparent,
      elevation: 0,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(24)),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        shape: stadium,
        minimumSize: const Size(48, 48),
        textStyle: text.labelLarge?.copyWith(fontWeight: FontWeight.w800),
      ),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(
        shape: stadium,
        minimumSize: const Size(48, 44),
        foregroundColor: scheme.onSurface,
        side: BorderSide(color: scheme.outline, width: 1.5),
        textStyle: text.labelLarge,
      ),
    ),
    textButtonTheme: TextButtonThemeData(style: TextButton.styleFrom(shape: stadium)),
    floatingActionButtonTheme: FloatingActionButtonThemeData(
      backgroundColor: scheme.primary,
      foregroundColor: scheme.onPrimary,
      shape: stadium,
      extendedTextStyle: text.labelLarge?.copyWith(fontWeight: FontWeight.w800),
    ),
    segmentedButtonTheme: SegmentedButtonThemeData(
      style: ButtonStyle(
        backgroundColor: WidgetStateProperty.resolveWith(
          (s) => s.contains(WidgetState.selected) ? (dark ? sig.lime : teal) : Colors.transparent,
        ),
        foregroundColor: WidgetStateProperty.resolveWith(
          (s) => s.contains(WidgetState.selected) ? (dark ? teal : sig.lime) : scheme.onSurface,
        ),
        side: WidgetStatePropertyAll(BorderSide(color: scheme.outline, width: 1.5)),
        textStyle: WidgetStatePropertyAll(text.labelLarge),
      ),
    ),
    switchTheme: SwitchThemeData(
      thumbColor: WidgetStateProperty.resolveWith(
        (s) => s.contains(WidgetState.selected) ? sig.lime : (dark ? const Color(0xFF8A9694) : Colors.white),
      ),
      trackColor: WidgetStateProperty.resolveWith(
        (s) =>
            s.contains(WidgetState.selected) ? (dark ? const Color(0xFF1C5A5B) : teal) : scheme.surfaceContainerHighest,
      ),
      trackOutlineColor: const WidgetStatePropertyAll(Colors.transparent),
    ),
    chipTheme: ChipThemeData(
      shape: stadium,
      side: BorderSide(color: scheme.outlineVariant),
      backgroundColor: card,
      labelStyle: text.labelMedium,
    ),
    navigationBarTheme: NavigationBarThemeData(
      backgroundColor: scheme.surface,
      surfaceTintColor: Colors.transparent,
      elevation: 0,
      indicatorColor: dark ? sig.lime : teal,
      iconTheme: WidgetStateProperty.resolveWith(
        (s) =>
            IconThemeData(color: s.contains(WidgetState.selected) ? (dark ? teal : sig.lime) : scheme.onSurfaceVariant),
      ),
      labelTextStyle: WidgetStateProperty.resolveWith(
        (s) => text.labelMedium?.copyWith(
          fontWeight: s.contains(WidgetState.selected) ? FontWeight.w800 : FontWeight.w500,
          color: s.contains(WidgetState.selected) ? scheme.primary : scheme.onSurfaceVariant,
        ),
      ),
    ),
    navigationRailTheme: NavigationRailThemeData(
      backgroundColor: scheme.surface,
      indicatorColor: dark ? sig.lime : teal,
      selectedIconTheme: IconThemeData(color: dark ? teal : sig.lime),
      unselectedIconTheme: IconThemeData(color: scheme.onSurfaceVariant),
      selectedLabelTextStyle: text.labelMedium?.copyWith(fontWeight: FontWeight.w800, color: scheme.primary),
      unselectedLabelTextStyle: text.labelMedium?.copyWith(color: scheme.onSurfaceVariant),
    ),
    inputDecorationTheme: InputDecorationTheme(
      filled: true,
      fillColor: card,
      border: OutlineInputBorder(borderRadius: BorderRadius.circular(16)),
    ),
    dialogTheme: DialogThemeData(
      backgroundColor: dark ? const Color(0xFF152022) : const Color(0xFFFBFAF7),
      surfaceTintColor: Colors.transparent,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(28)),
    ),
    bottomSheetTheme: BottomSheetThemeData(
      backgroundColor: dark ? const Color(0xFF152022) : const Color(0xFFFBFAF7),
      surfaceTintColor: Colors.transparent,
    ),
    snackBarTheme: SnackBarThemeData(
      behavior: SnackBarBehavior.floating,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
    ),
    dividerTheme: DividerThemeData(color: scheme.outlineVariant, space: 1),
    listTileTheme: ListTileThemeData(iconColor: scheme.onSurfaceVariant),
  );
}
