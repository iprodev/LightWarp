import 'package:material_ui/material_ui.dart';

import '../../l10n/app_localizations.dart';
import '../state.dart';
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
      (Icons.space_dashboard_outlined, Icons.space_dashboard, t.tabHome),
      (Icons.hub_outlined, Icons.hub, t.tabTunnels),
      (Icons.badge_outlined, Icons.badge, t.tabAccounts),
      (Icons.tune_outlined, Icons.tune, t.tabSettings),
    ];

    final body = IndexedStack(index: _tab, children: pages);
    final appBar = AppBar(
      title: _ServerTitle(),
      actions: [
        if (!state.connected && state.current != null)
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
  @override
  Widget build(BuildContext context) {
    final state = AppScope.of(context);
    final t = L.of(context);
    final s = state.current!;
    final name = s.local ? t.thisDevice : s.name;
    return InkWell(
      borderRadius: BorderRadius.circular(8),
      onTap: () => Navigator.of(context).push(MaterialPageRoute<void>(builder: (_) => const ServersPage())),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 6),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(s.local ? Icons.smartphone : Icons.dns_outlined, size: 20),
            const SizedBox(width: 8),
            Flexible(child: Text(name, overflow: TextOverflow.ellipsis)),
            const Icon(Icons.arrow_drop_down),
          ],
        ),
      ),
    );
  }
}
