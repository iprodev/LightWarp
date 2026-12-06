import 'package:material_ui/material_ui.dart';

import '../../l10n/app_localizations.dart';
import '../api.dart';
import '../engine.dart';
import '../format.dart';
import '../state.dart';
import '../widgets.dart';
import 'about.dart';
import 'config_editor.dart';
import 'dashboard.dart' show modeName;
import 'doctor.dart';
import 'logs.dart';
import 'servers.dart';

/// The common settings as a simple form; everything else is in the config
/// file editor.
class SettingsPage extends StatefulWidget {
  const SettingsPage({super.key});

  @override
  State<SettingsPage> createState() => _SettingsPageState();
}

class _SettingsPageState extends State<SettingsPage> {
  ConfigFile? _cfg;
  String _error = '';
  String _serverId = '';
  bool _saving = false;

  // Form values.
  int _count = 4;
  bool _shared = false;
  final _user = TextEditingController();
  final _pass = TextEditingController();
  String _strategy = 'round_robin';
  String _transport = 'wireguard';
  String _ipPref = 'auto';
  bool _unique = false;
  bool _noise = false;
  final _endpoints = TextEditingController();
  bool _showPass = false;

  Map<String, Object?> _initial = {};

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final state = AppScope.of(context);
    final id = state.current?.id ?? '';
    final up = state.connected;
    if (id != _serverId) {
      _serverId = id;
      _cfg = null;
      _load();
    } else if (up && !_wasUp && _cfg == null) {
      // The engine came up after this page first asked.
      _load();
    }
    _wasUp = up;
  }

  bool _wasUp = false;

  Future<void> _load() async {
    final client = AppScope.read(context).client;
    if (client == null) return;
    try {
      final cfg = await client.config();
      if (!mounted) return;
      setState(() {
        _cfg = cfg;
        _error = '';
        _fill(cfg);
      });
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    }
  }

  void _fill(ConfigFile c) {
    _count = (c.get('count') as num?)?.toInt() ?? 4;
    _shared = c.get('listen') == '0.0.0.0' || c.get('listen') == '::';
    _user.text = '${c.get('auth.username') ?? ''}';
    _pass.text = '${c.get('auth.password') ?? ''}';
    _strategy = '${c.get('pool.strategy') ?? 'round_robin'}';
    _transport = '${c.get('tunnel.transport') ?? 'wireguard'}';
    _ipPref = '${c.get('tunnel.ip_preference') ?? 'auto'}';
    _unique = c.get('unique_ip.enabled') == true;
    _noise = ((c.get('tunnel.noise.count') as num?) ?? 0) > 0;
    _endpoints.text = [for (final e in (c.get('tunnel.endpoints') as List?) ?? []) '$e'].join('\n');
    _initial = _values();
  }

  /// The form as config keys.
  Map<String, Object?> _values() {
    final c = _cfg;
    String share(String key) {
      final cur = '${c?.get(key) ?? ''}';
      final hp = splitHostPort(cur);
      if (hp == null) return cur;
      return '${_shared ? '0.0.0.0' : '127.0.0.1'}:${hp.$2}';
    }

    return {
      'count': _count,
      'listen': _shared ? '0.0.0.0' : '127.0.0.1',
      'pool.socks': share('pool.socks'),
      'pool.http': share('pool.http'),
      'auth.username': _user.text.trim(),
      'auth.password': _pass.text,
      'pool.strategy': _strategy,
      'tunnel.transport': _transport,
      'tunnel.ip_preference': _ipPref,
      'unique_ip.enabled': _unique,
      'tunnel.noise.count': _noise ? 5 : 0,
      'tunnel.endpoints': [
        for (final e in _endpoints.text.split(RegExp(r'[\s,]+')))
          if (e.trim().isNotEmpty) e.trim(),
      ],
    };
  }

  Map<String, Object?> get _changes {
    final now = _values();
    return {
      for (final e in now.entries)
        if ('${e.value}' != '${_initial[e.key]}') e.key: e.value,
    };
  }

  Future<void> _save() async {
    final t = L.of(context);
    final changes = _changes;
    if (changes.isEmpty) return;
    if (_shared && (_user.text.trim().isEmpty || _pass.text.isEmpty)) {
      showError(context, t.sharedNeedsPassword);
      return;
    }
    final state = AppScope.read(context);
    // Saved to the file while LightWarp is off; it reads it when it starts.
    final off = !state.connected;
    setState(() => _saving = true);
    try {
      final res = await state.client!.patchConfig(changes);
      await _load();
      await state.refresh();
      if (!mounted) return;
      if (off) {
        showMessage(context, t.settingsSavedOffline);
      } else if (res.restart.isEmpty) {
        showMessage(context, t.settingsSaved);
      } else if (await confirm(
        context,
        title: t.restartNeeded,
        message: t.restartNeededMessage(res.restart.join(', ')),
        action: t.restartNow,
      )) {
        await state.restart();
        if (mounted) showMessage(context, t.restarted);
      }
    } on ApiException catch (e) {
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => _saving = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = L.of(context);
    final state = AppScope.of(context);
    final cfg = _cfg;
    final editable = cfg?.editable ?? false;
    final dirty = cfg != null && _changes.isNotEmpty;

    void set(VoidCallback fn) => setState(fn);

    return Scaffold(
      body: ListView(
        padding: const EdgeInsets.only(bottom: 96),
        children: [
          PageHeader(title: t.tabSettings, subtitle: editable ? t.settingsHint : null),
          if (cfg == null && _error.isNotEmpty) ErrorView(message: _error, onRetry: _load),
          if (cfg == null && _error.isEmpty && (state.connected || state.isLocal))
            const Padding(
              padding: EdgeInsets.all(24),
              child: Center(child: CircularProgressIndicator()),
            ),
          if (cfg != null && !editable)
            Section(
              children: [
                ListTile(
                  leading: Icon(Icons.lock_outline, color: Theme.of(context).colorScheme.tertiary),
                  title: Text(cfg.path.isEmpty ? t.readOnlyDefaults : t.readOnlyConfig(cfg.path)),
                ),
              ],
            ),
          if (cfg != null) ...[
            Section(
              title: t.sectionProxy,
              children: [
                ListTile(
                  title: Text(t.tunnelCount),
                  subtitle: Text(t.tunnelCountHint),
                  trailing: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      IconButton.outlined(
                        tooltip: '−',
                        onPressed: editable && _count > 1 ? () => set(() => _count--) : null,
                        icon: const Icon(Icons.remove),
                      ),
                      SizedBox(
                        width: 36,
                        child: Text(
                          '$_count',
                          textAlign: TextAlign.center,
                          style: Theme.of(context).textTheme.headlineSmall
                              ?.copyWith(color: Theme.of(context).colorScheme.primary),
                        ),
                      ),
                      IconButton.filled(
                        tooltip: '+',
                        onPressed: editable && _count < 100 ? () => set(() => _count++) : null,
                        // ListTile colors its icons; this one stays on the button's color.
                        icon: Icon(Icons.add, color: Theme.of(context).colorScheme.onPrimary),
                      ),
                    ],
                  ),
                ),
                SwitchListTile(
                  title: Text(state.isLocal ? t.shareLocal : t.shareRemote),
                  subtitle: Text(t.shareHint),
                  value: _shared,
                  onChanged: editable ? (v) => set(() => _shared = v) : null,
                ),
                Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
                  child: TextField(
                    controller: _user,
                    enabled: editable,
                    textDirection: TextDirection.ltr,
                    onChanged: (_) => set(() {}),
                    decoration: InputDecoration(labelText: t.username, border: const OutlineInputBorder()),
                  ),
                ),
                Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
                  child: TextField(
                    controller: _pass,
                    enabled: editable,
                    obscureText: !_showPass,
                    textDirection: TextDirection.ltr,
                    onChanged: (_) => set(() {}),
                    decoration: InputDecoration(
                      labelText: t.password,
                      helperText: t.passwordHint,
                      border: const OutlineInputBorder(),
                      suffixIcon: IconButton(
                        icon: Icon(_showPass ? Icons.visibility_off : Icons.visibility),
                        onPressed: () => set(() => _showPass = !_showPass),
                      ),
                    ),
                  ),
                ),
                ChoiceTile<String>(
                  title: t.rotation,
                  value: _strategy,
                  onChanged: editable ? (v) => set(() => _strategy = v) : null,
                  choices: [
                    Choice('round_robin', t.rotationRoundRobin),
                    Choice('random', t.rotationRandom),
                    Choice('least_conn', t.rotationLeastConn),
                    Choice('sticky', t.rotationSticky),
                  ],
                ),
              ],
            ),
            Section(
              title: t.sectionConnection,
              children: [
                Padding(
                  padding: const EdgeInsets.fromLTRB(16, 8, 16, 4),
                  child: SegmentedButton<String>(
                    segments: const [
                      ButtonSegment(value: 'wireguard', label: Text('WireGuard')),
                      ButtonSegment(value: 'masque', label: Text('MASQUE')),
                    ],
                    selected: {_transport},
                    onSelectionChanged: editable ? (v) => set(() => _transport = v.first) : null,
                  ),
                ),
                Padding(
                  padding: const EdgeInsets.fromLTRB(16, 0, 16, 8),
                  child: Text(t.transportHint, style: Theme.of(context).textTheme.bodySmall),
                ),
                ChoiceTile<String>(
                  title: t.ipVersion,
                  value: _ipPref,
                  onChanged: editable ? (v) => set(() => _ipPref = v) : null,
                  choices: [
                    Choice('auto', t.ipAuto),
                    const Choice('ipv4', 'IPv4'),
                    Choice('ipv6', t.ipv6First),
                    Choice('ipv6-only', t.ipv6Only),
                  ],
                ),
                SwitchListTile(
                  title: Text(t.uniqueIPs),
                  subtitle: Text(t.uniqueIPsHint),
                  value: _unique,
                  onChanged: editable ? (v) => set(() => _unique = v) : null,
                ),
                SwitchListTile(
                  title: Text(t.antiFilter),
                  subtitle: Text(t.antiFilterHint),
                  value: _noise,
                  onChanged: editable ? (v) => set(() => _noise = v) : null,
                ),
                Padding(
                  padding: const EdgeInsets.fromLTRB(16, 4, 16, 12),
                  child: TextField(
                    controller: _endpoints,
                    enabled: editable,
                    minLines: 1,
                    maxLines: 4,
                    textDirection: TextDirection.ltr,
                    onChanged: (_) => set(() {}),
                    decoration: InputDecoration(
                      labelText: t.endpoints,
                      helperText: t.endpointsHint,
                      hintText: '162.159.192.1:2408',
                      border: const OutlineInputBorder(),
                    ),
                  ),
                ),
              ],
            ),
          ],
          Section(
            title: t.sectionTools,
            children: [
              ListTile(
                leading: const Icon(Icons.medical_services_outlined),
                title: Text(t.doctor),
                subtitle: Text(t.doctorHint),
                onTap: () => _push(const DoctorPage()),
              ),
              ListTile(
                leading: const Icon(Icons.receipt_long_outlined),
                title: Text(t.logs),
                onTap: () => _push(const LogsPage()),
              ),
              ListTile(
                leading: const Icon(Icons.code),
                title: Text(t.editConfig),
                subtitle: Text(t.editConfigHint),
                enabled: cfg != null,
                onTap: () async {
                  await _push(const ConfigEditorPage());
                  await _load();
                },
              ),
              ListTile(
                leading: const Icon(Icons.restart_alt),
                title: Text(t.restartLightWarp),
                enabled: state.connected && (state.info?.canRestart == true || state.isLocal),
                onTap: () async {
                  if (await confirm(
                    context,
                    title: t.restartLightWarp,
                    message: t.restartMessage,
                    action: t.restartNow,
                  )) {
                    try {
                      await state.restart();
                      if (context.mounted) showMessage(context, t.restarted);
                    } on ApiException catch (e) {
                      if (context.mounted) showError(context, e);
                    }
                  }
                },
              ),
            ],
          ),
          Section(
            title: t.sectionApp,
            children: [
              ListTile(
                leading: const Icon(Icons.dns_outlined),
                title: Text(t.servers),
                onTap: () => _push(const ServersPage()),
              ),
              ChoiceTile<String>(
                leading: const Icon(Icons.translate),
                title: t.language,
                value: state.locale?.languageCode ?? '',
                onChanged: (v) => state.setLocale(v.isEmpty ? null : Locale(v)),
                choices: [
                  Choice('', t.languageSystem),
                  const Choice('en', 'English'),
                  const Choice('fa', 'فارسی'),
                  const Choice('ckb', 'کوردی'),
                  const Choice('zh', '中文'),
                  const Choice('ru', 'Русский'),
                ],
              ),
              ChoiceTile<ThemeMode>(
                leading: const Icon(Icons.dark_mode_outlined),
                title: t.theme,
                value: state.themeMode,
                onChanged: state.setThemeMode,
                choices: [
                  Choice(ThemeMode.system, t.themeSystem),
                  Choice(ThemeMode.light, t.themeLight),
                  Choice(ThemeMode.dark, t.themeDark),
                ],
              ),
              if (state.hasEngine)
                ChoiceTile<String>(
                  leading: const Icon(Icons.vpn_lock_outlined),
                  title: t.connectionMode,
                  value: state.connectMode,
                  onChanged: state.link == VpnState.off ? state.setConnectMode : null,
                  choices: [for (final m in state.engine!.modes) Choice(m, modeName(t, m))],
                ),
              if (state.hasEngine)
                SwitchListTile(
                  secondary: const Icon(Icons.power_settings_new),
                  title: Text(t.autostart),
                  value: state.autostart,
                  onChanged: state.setAutostart,
                ),
              ListTile(
                leading: const Icon(Icons.info_outline),
                title: Text(t.about),
                onTap: () => _push(const AboutPage()),
              ),
            ],
          ),
        ],
      ),
      floatingActionButton: dirty && editable
          ? FloatingActionButton.extended(
              onPressed: _saving ? null : _save,
              icon: _saving
                  ? const SizedBox(width: 20, height: 20, child: CircularProgressIndicator(strokeWidth: 2))
                  : const Icon(Icons.save),
              label: Text(t.save),
            )
          : null,
    );
  }

  Future<void> _push(Widget page) => Navigator.of(context).push(MaterialPageRoute<void>(builder: (_) => page));
}
