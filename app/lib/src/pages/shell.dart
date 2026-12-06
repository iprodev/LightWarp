import 'package:flutter/services.dart' show SystemUiOverlayStyle;
import 'package:material_ui/material_ui.dart';

import '../../l10n/app_localizations.dart';
import '../state.dart';
import '../theme.dart';
import 'accounts.dart';
import 'dashboard.dart';
import 'servers.dart';
import 'settings.dart';
import 'tunnels.dart';

/// Bottom navigation on phones, a side rail on wide screens.
class Shell extends StatefulWidget {
  const Shell({super.key});

  @override
  State<Shell> createState() => _ShellState();
}

class _ShellState extends State<Shell> {
  int _tab = 0;

  @override
  Widget build(BuildContext context) {
    final t = L.of(context);
    final state = AppScope.of(context);
    final wide = MediaQuery.sizeOf(context).width >= 720;

    if (!state.loaded) {
      return const Scaffold(body: Center(child: CircularProgressIndicator()));
    }
    if (state.current == null) {
      return const ServersPage(firstRun: true);
    }

    final pages = [const DashboardPage(), const TunnelsPage(), const AccountsPage(), const SettingsPage()];
    final destinations = [
      (Icons.power_settings_new, Icons.power_settings_new, t.tabHome),
      (Icons.hub_outlined, Icons.hub, t.tabTunnels),
      (Icons.key_outlined, Icons.key, t.tabAccounts),
      (Icons.tune_outlined, Icons.tune, t.tabSettings),
    ];

    final body = IndexedStack(index: _tab, children: pages);
    // On a phone the home screen's block starts under the bar: same color.
    final sig = Signal.of(context);
    final onHero = !wide && _tab == 0 && (state.isLocal || state.connected);
    final heroColor = heroLit(state) ? sig.hero : sig.heroIdle;
    final appBar = AppBar(
      backgroundColor: onHero ? heroColor : null,
      foregroundColor: onHero ? sig.onHero : null,
      systemOverlayStyle: onHero ? SystemUiOverlayStyle.light : null,
      title: _ServerTitle(color: onHero ? sig.onHero : null),
      actions: [
        if (!state.connected && state.current != null && !state.localOff)
          IconButton(tooltip: t.retry, onPressed: state.refresh, icon: const Icon(Icons.refresh)),
      ],
    );

    if (wide) {
      return Scaffold(
        appBar: appBar,
        body: Row(
          children: [
            NavigationRail(
              selectedIndex: _tab,
              onDestinationSelected: (i) => setState(() => _tab = i),
              labelType: NavigationRailLabelType.all,
              destinations: [
                for (final d in destinations)
                  NavigationRailDestination(icon: Icon(d.$1), selectedIcon: Icon(d.$2), label: Text(d.$3)),
              ],
            ),
            const VerticalDivider(width: 1),
            Expanded(
              child: Align(
                alignment: Alignment.topCenter,
                child: ConstrainedBox(constraints: const BoxConstraints(maxWidth: 900), child: body),
              ),
            ),
          ],
        ),
      );
    }
    return Scaffold(
      appBar: appBar,
      body: body,
      bottomNavigationBar: NavigationBar(
        selectedIndex: _tab,
        onDestinationSelected: (i) => setState(() => _tab = i),
        destinations: [
          for (final d in destinations) NavigationDestination(icon: Icon(d.$1), selectedIcon: Icon(d.$2), label: d.$3),
        ],
      ),
    );
  }
}

/// The server name; tapping it switches servers.
class _ServerTitle extends StatelessWidget {
  const _ServerTitle({this.color});

  /// Text and icon color (default: the theme's text color).
  final Color? color;

  @override
  Widget build(BuildContext context) {
    final state = AppScope.of(context);
    final t = L.of(context);
    final s = state.current!;
    final name = s.local ? t.thisDevice : s.name;
    final fg = color ?? Theme.of(context).colorScheme.onSurface;
    return Material(
      color: Colors.transparent,
      shape: StadiumBorder(side: BorderSide(color: fg.withValues(alpha: 0.35), width: 1.5)),
      child: InkWell(
        customBorder: const StadiumBorder(),
        onTap: () => Navigator.of(context).push(MaterialPageRoute<void>(builder: (_) => const ServersPage())),
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 9),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(s.local ? Icons.smartphone : Icons.dns_outlined, size: 18, color: fg),
              const SizedBox(width: 8),
              Flexible(
                child: Text(
                  name,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(fontSize: 15, color: fg),
                ),
              ),
              const SizedBox(width: 4),
              Icon(Icons.expand_more, size: 18, color: fg),
            ],
          ),
        ),
      ),
    );
  }
}
