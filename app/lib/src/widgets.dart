import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../l10n/app_localizations.dart';
import 'api.dart';
import 'state.dart';
import 'theme.dart';

/// Green, red or grey dot for a health state (null = not checked yet).
class StatusDot extends StatelessWidget {
  const StatusDot(this.ok, {super.key, this.size = 10});
  final bool? ok;
  final double size;

  @override
  Widget build(BuildContext context) {
    final c = ok == null
        ? Theme.of(context).colorScheme.outline
        : ok!
        ? Colors.green
        : Theme.of(context).colorScheme.error;
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(color: c, shape: BoxShape.circle),
    );
  }
}

Future<void> copyText(BuildContext context, String text) async {
  await Clipboard.setData(ClipboardData(text: text));
  if (context.mounted) {
    ScaffoldMessenger.of(context)
      ..hideCurrentSnackBar()
      ..showSnackBar(SnackBar(content: Text(L.of(context).copied), duration: const Duration(seconds: 2)));
  }
}

void showMessage(BuildContext context, String text) {
  ScaffoldMessenger.of(context)
    ..hideCurrentSnackBar()
    ..showSnackBar(SnackBar(content: Text(text)));
}

void showError(BuildContext context, Object e) {
  final msg = e is ApiException ? e.message : '$e';
  ScaffoldMessenger.of(context)
    ..hideCurrentSnackBar()
    ..showSnackBar(
      SnackBar(
        content: Text(msg),
        backgroundColor: Theme.of(context).colorScheme.error,
        duration: const Duration(seconds: 6),
      ),
    );
}

Future<bool> confirm(
  BuildContext context, {
  required String title,
  String? message,
  required String action,
  bool danger = false,
}) async {
  final t = L.of(context);
  final ok = await showDialog<bool>(
    context: context,
    builder: (ctx) => AlertDialog(
      title: Text(title),
      content: message == null ? null : Text(message),
      actions: [
        TextButton(onPressed: () => Navigator.pop(ctx, false), child: Text(t.cancel)),
        FilledButton(
          style: danger ? FilledButton.styleFrom(backgroundColor: Theme.of(ctx).colorScheme.error) : null,
          onPressed: () => Navigator.pop(ctx, true),
          child: Text(action),
        ),
      ],
    ),
  );
  return ok ?? false;
}

/// A titled group of controls: a white card with round corners.
class Section extends StatelessWidget {
  const Section({super.key, this.title, required this.children, this.padding, this.color});
  final String? title;
  final List<Widget> children;
  final EdgeInsetsGeometry? padding;
  final Color? color;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Card(
      color: color,
      margin: const EdgeInsets.fromLTRB(20, 6, 20, 6),
      clipBehavior: Clip.antiAlias,
      child: Padding(
        padding: padding ?? const EdgeInsets.symmetric(vertical: 8),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (title != null)
              Padding(
                padding: const EdgeInsetsDirectional.fromSTEB(16, 6, 16, 2),
                child: Text(title!, style: theme.textTheme.titleSmall?.copyWith(color: theme.colorScheme.primary)),
              ),
            ...children,
          ],
        ),
      ),
    );
  }
}

/// A page's big title (Lalezar) with a line under it and an optional
/// action on the other side.
class PageHeader extends StatelessWidget {
  const PageHeader({super.key, required this.title, this.subtitle, this.action});
  final String title;
  final String? subtitle;
  final Widget? action;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Padding(
      padding: const EdgeInsets.fromLTRB(20, 12, 20, 10),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.end,
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  style: theme.textTheme.displaySmall?.copyWith(color: theme.colorScheme.primary, height: 1.15),
                ),
                if (subtitle != null && subtitle!.isNotEmpty)
                  Text(subtitle!, style: theme.textTheme.bodyMedium?.copyWith(color: Signal.of(context).muted)),
              ],
            ),
          ),
          ?action,
        ],
      ),
    );
  }
}

/// Four bars like a phone's signal meter: [level] of them lit (0–4).
class SignalBars extends StatelessWidget {
  const SignalBars(this.level, {super.key, this.color, this.dim, this.label});
  final int level;
  final Color? color;
  final Color? dim;
  final String? label;

  /// Bars for a tunnel: by latency when it works, none when it does not.
  static int levelFor({required bool healthy, required int latencyMs}) {
    if (!healthy) return 0;
    if (latencyMs <= 0) return 2;
    if (latencyMs < 80) return 4;
    if (latencyMs < 150) return 3;
    if (latencyMs < 300) return 2;
    return 1;
  }

  @override
  Widget build(BuildContext context) {
    final on = color ?? Theme.of(context).colorScheme.primary;
    final off = dim ?? Theme.of(context).colorScheme.outlineVariant;
    return Semantics(
      label: label,
      child: SizedBox(
        height: 22,
        child: Row(
          // Rising to the right, as on every phone, in any language.
          textDirection: TextDirection.ltr,
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.end,
          children: [
            for (final (i, h) in const [8.0, 13.0, 18.0, 22.0].indexed) ...[
              if (i > 0) const SizedBox(width: 3),
              Container(
                width: 5,
                height: h,
                decoration: BoxDecoration(color: i < level ? on : off, borderRadius: BorderRadius.circular(2)),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

/// A small rounded label: running (lime), failing (coral), or neutral.
class StateChip extends StatelessWidget {
  const StateChip(this.text, {super.key, required this.kind});
  final String text;

  /// 'ok', 'bad' or anything else for neutral.
  final String kind;

  @override
  Widget build(BuildContext context) {
    final sig = Signal.of(context);
    final scheme = Theme.of(context).colorScheme;
    final (bg, fg) = switch (kind) {
      'ok' => (sig.lime, sig.onLime),
      'bad' => (sig.coral, sig.onCoral),
      _ => (scheme.surfaceContainerHighest, scheme.onSurface),
    };
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 3),
      decoration: BoxDecoration(color: bg, borderRadius: BorderRadius.circular(12)),
      child: Text(
        text,
        style: TextStyle(color: fg, fontSize: 12, fontWeight: FontWeight.w800),
      ),
    );
  }
}

/// A rounded square with a number or code in it (tunnel number, country).
class Badge2 extends StatelessWidget {
  const Badge2(this.text, {super.key, this.mono = false, this.idle = false});
  final String text;
  final bool mono;
  final bool idle;

  @override
  Widget build(BuildContext context) {
    final sig = Signal.of(context);
    return Container(
      width: 40,
      height: 40,
      alignment: Alignment.center,
      decoration: BoxDecoration(color: idle ? sig.heroIdle : sig.hero, borderRadius: BorderRadius.circular(14)),
      child: Text(
        text,
        textDirection: TextDirection.ltr,
        style: mono
            ? kMono.copyWith(color: sig.lime, fontWeight: FontWeight.w700, fontSize: 13)
            : TextStyle(
                fontFamily: kDisplayFont,
                fontFamilyFallback: const [kBodyFont],
                color: idle ? Colors.white : sig.lime,
                fontSize: 20,
              ),
      ),
    );
  }
}

/// Shown when the server cannot be reached or a request failed.
class ErrorView extends StatelessWidget {
  const ErrorView({super.key, required this.message, this.onRetry, this.icon});
  final String message;
  final VoidCallback? onRetry;
  final IconData? icon;

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(32),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(icon ?? Icons.cloud_off_outlined, size: 48, color: Theme.of(context).colorScheme.outline),
            const SizedBox(height: 16),
            Text(message, textAlign: TextAlign.center),
            if (onRetry != null) ...[
              const SizedBox(height: 16),
              OutlinedButton.icon(
                onPressed: onRetry,
                icon: const Icon(Icons.refresh),
                label: Text(L.of(context).retry),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

/// Text that is meant to be copied: addresses, URLs, keys.
class CopyTile extends StatelessWidget {
  const CopyTile({super.key, required this.label, required this.value, this.copyValue, this.leading});
  final String label;
  final String value;
  final String? copyValue;
  final Widget? leading;

  @override
  Widget build(BuildContext context) {
    return ListTile(
      leading: leading,
      title: Text(label),
      subtitle: Directionality(
        textDirection: TextDirection.ltr,
        child: Text(value, style: kMono),
      ),
      trailing: IconButton(
        tooltip: L.of(context).copy,
        icon: const Icon(Icons.copy_outlined),
        onPressed: () => copyText(context, copyValue ?? value),
      ),
      onTap: () => copyText(context, copyValue ?? value),
    );
  }
}

/// Left-to-right text inside right-to-left layouts (IPs, ports, keys).
class Ltr extends StatelessWidget {
  const Ltr(this.text, {super.key, this.style});
  final String text;
  final TextStyle? style;

  @override
  Widget build(BuildContext context) => Text(text, textDirection: TextDirection.ltr, style: style);
}

/// One option of a [ChoiceTile].
class Choice<T> {
  const Choice(this.value, this.label);
  final T value;
  final String label;
}

/// A setting with a few options. Shows the current one and opens a bottom
/// sheet to pick another, so long labels never squeeze a narrow screen.
class ChoiceTile<T> extends StatelessWidget {
  const ChoiceTile({
    super.key,
    required this.title,
    required this.value,
    required this.choices,
    this.onChanged,
    this.leading,
  });
  final String title;
  final T value;
  final List<Choice<T>> choices;
  final ValueChanged<T>? onChanged;
  final Widget? leading;

  @override
  Widget build(BuildContext context) {
    final current = choices.where((c) => c.value == value).firstOrNull;
    return ListTile(
      leading: leading,
      title: Text(title),
      subtitle: Text(current?.label ?? '$value'),
      trailing: const Icon(Icons.unfold_more),
      enabled: onChanged != null,
      onTap: () async {
        final picked = await showModalBottomSheet<Choice<T>>(
          context: context,
          showDragHandle: true,
          builder: (ctx) => SafeArea(
            child: ListView(
              shrinkWrap: true,
              children: [
                Padding(
                  padding: const EdgeInsetsDirectional.fromSTEB(24, 0, 24, 8),
                  child: Text(title, style: Theme.of(ctx).textTheme.titleMedium),
                ),
                for (final c in choices)
                  ListTile(
                    contentPadding: const EdgeInsetsDirectional.symmetric(horizontal: 24),
                    title: Text(c.label),
                    selected: c.value == value,
                    trailing: c.value == value ? const Icon(Icons.check) : null,
                    onTap: () => Navigator.pop(ctx, c),
                  ),
              ],
            ),
          ),
        );
        if (picked != null && picked.value != value) onChanged?.call(picked.value);
      },
    );
  }
}

/// Shown on pages that need LightWarp's API while the engine on this device
/// is off: what that means, and a button to start it (without the VPN).
class EngineOff extends StatelessWidget {
  const EngineOff({super.key});

  @override
  Widget build(BuildContext context) {
    final state = AppScope.of(context);
    final t = L.of(context);
    final sig = Signal.of(context);
    final starting = state.engineState == EngineState.starting;
    return Card(
      color: sig.heroIdle,
      margin: const EdgeInsets.fromLTRB(20, 8, 20, 8),
      child: Padding(
        padding: const EdgeInsets.all(20),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Icon(Icons.power_settings_new, color: sig.lime, size: 36),
            const SizedBox(height: 10),
            Text(
              t.engineOffTitle,
              style: Theme.of(context).textTheme.headlineMedium?.copyWith(color: sig.onHero, height: 1.15),
            ),
            const SizedBox(height: 6),
            Text(t.engineOffHint, style: TextStyle(color: sig.onHero.withValues(alpha: 0.86), fontSize: 14)),
            if (state.engineError.isNotEmpty && !starting) ...[
              const SizedBox(height: 10),
              SelectableText(state.engineError, style: TextStyle(color: sig.coral, fontSize: 13)),
            ],
            const SizedBox(height: 16),
            FilledButton.icon(
              style: FilledButton.styleFrom(backgroundColor: sig.lime, foregroundColor: sig.onLime),
              onPressed: starting ? null : state.startEngine,
              icon: starting
                  ? SizedBox(width: 18, height: 18, child: CircularProgressIndicator(strokeWidth: 2, color: sig.onLime))
                  : const Icon(Icons.play_arrow_rounded),
              label: Text(t.startLightWarp),
            ),
          ],
        ),
      ),
    );
  }
}
