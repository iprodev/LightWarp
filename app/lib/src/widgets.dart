import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../l10n/app_localizations.dart';
import 'api.dart';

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

/// A titled group of controls.
class Section extends StatelessWidget {
  const Section({super.key, this.title, required this.children, this.padding});
  final String? title;
  final List<Widget> children;
  final EdgeInsetsGeometry? padding;

  @override
  Widget build(BuildContext context) {
    return Card(
      margin: const EdgeInsets.fromLTRB(16, 8, 16, 8),
      clipBehavior: Clip.antiAlias,
      child: Padding(
        padding: padding ?? const EdgeInsets.symmetric(vertical: 8),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (title != null)
              Padding(
                padding: const EdgeInsetsDirectional.fromSTEB(16, 8, 16, 4),
                child: Text(
                  title!,
                  style: Theme.of(context).textTheme.titleSmall?.copyWith(color: Theme.of(context).colorScheme.primary),
                ),
              ),
            ...children,
          ],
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
        child: Text(value, style: const TextStyle(fontFamily: 'monospace')),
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
