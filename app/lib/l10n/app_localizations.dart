import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';
import 'package:material_ui/material_ui.dart' show GlobalMaterialLocalizations;
import 'package:intl/intl.dart' as intl;

import 'app_localizations_ckb.dart';
import 'app_localizations_en.dart';
import 'app_localizations_fa.dart';
import 'app_localizations_ru.dart';
import 'app_localizations_zh.dart';

// ignore_for_file: type=lint

/// Callers can lookup localized strings with an instance of L
/// returned by `L.of(context)`.
///
/// Applications need to include `L.delegate()` in their app's
/// `localizationDelegates` list, and the locales they support in the app's
/// `supportedLocales` list. For example:
///
/// ```dart
/// import 'l10n/app_localizations.dart';
///
/// return MaterialApp(
///   localizationsDelegates: L.localizationsDelegates,
///   supportedLocales: L.supportedLocales,
///   home: MyApplicationHome(),
/// );
/// ```
///
/// ## Update pubspec.yaml
///
/// Please make sure to update your pubspec.yaml to include the following
/// packages:
///
/// ```yaml
/// dependencies:
///   # Internationalization support.
///   flutter_localizations:
///     sdk: flutter
///   intl: any # Use the pinned version from flutter_localizations
///
///   # Rest of dependencies
/// ```
///
/// ## iOS Applications
///
/// iOS applications define key application metadata, including supported
/// locales, in an Info.plist file that is built into the application bundle.
/// To configure the locales supported by your app, you’ll need to edit this
/// file.
///
/// First, open your project’s ios/Runner.xcworkspace Xcode workspace file.
/// Then, in the Project Navigator, open the Info.plist file under the Runner
/// project’s Runner folder.
///
/// Next, select the Information Property List item, select Add Item from the
/// Editor menu, then select Localizations from the pop-up menu.
///
/// Select and expand the newly-created Localizations item then, for each
/// locale your application supports, add a new item and select the locale
/// you wish to add from the pop-up menu in the Value field. This list should
/// be consistent with the languages listed in the L.supportedLocales
/// property.
abstract class L {
  L(String locale) : localeName = intl.Intl.canonicalizedLocale(locale.toString());

  final String localeName;

  static L of(BuildContext context) {
    return Localizations.of<L>(context, L)!;
  }

  static const LocalizationsDelegate<L> delegate = _LDelegate();

  /// A list of this localizations delegate along with the default localizations
  /// delegates.
  ///
  /// Returns a list of localizations delegates containing this delegate along with
  /// GlobalMaterialLocalizations.delegates.
  ///
  /// Additional delegates can be added by appending to this list in
  /// MaterialApp. This list does not have to be used at all if a custom list
  /// of delegates is preferred or required.
  static const List<LocalizationsDelegate<dynamic>> localizationsDelegates = <LocalizationsDelegate<dynamic>>[
    delegate,
    ...GlobalMaterialLocalizations.delegates,
  ];

  /// A list of this localizations delegate's supported locales.
  static const List<Locale> supportedLocales = <Locale>[
    Locale('ckb'),
    Locale('en'),
    Locale('fa'),
    Locale('ru'),
    Locale('zh'),
  ];

  /// No description provided for @tabHome.
  ///
  /// In en, this message translates to:
  /// **'Home'**
  String get tabHome;

  /// No description provided for @tabTunnels.
  ///
  /// In en, this message translates to:
  /// **'Tunnels'**
  String get tabTunnels;

  /// No description provided for @tabAccounts.
  ///
  /// In en, this message translates to:
  /// **'Accounts'**
  String get tabAccounts;

  /// No description provided for @tabSettings.
  ///
  /// In en, this message translates to:
  /// **'Settings'**
  String get tabSettings;

  /// No description provided for @thisDevice.
  ///
  /// In en, this message translates to:
  /// **'This device'**
  String get thisDevice;

  /// No description provided for @thisDeviceHint.
  ///
  /// In en, this message translates to:
  /// **'LightWarp runs inside this app'**
  String get thisDeviceHint;

  /// No description provided for @retry.
  ///
  /// In en, this message translates to:
  /// **'Try again'**
  String get retry;

  /// No description provided for @copy.
  ///
  /// In en, this message translates to:
  /// **'Copy'**
  String get copy;

  /// No description provided for @copied.
  ///
  /// In en, this message translates to:
  /// **'Copied'**
  String get copied;

  /// No description provided for @cancel.
  ///
  /// In en, this message translates to:
  /// **'Cancel'**
  String get cancel;

  /// No description provided for @save.
  ///
  /// In en, this message translates to:
  /// **'Save'**
  String get save;

  /// No description provided for @apply.
  ///
  /// In en, this message translates to:
  /// **'Apply'**
  String get apply;

  /// No description provided for @remove.
  ///
  /// In en, this message translates to:
  /// **'Remove'**
  String get remove;

  /// No description provided for @edit.
  ///
  /// In en, this message translates to:
  /// **'Edit'**
  String get edit;

  /// No description provided for @paste.
  ///
  /// In en, this message translates to:
  /// **'Paste'**
  String get paste;

  /// No description provided for @done.
  ///
  /// In en, this message translates to:
  /// **'Done'**
  String get done;

  /// No description provided for @start.
  ///
  /// In en, this message translates to:
  /// **'Start'**
  String get start;

  /// No description provided for @stop.
  ///
  /// In en, this message translates to:
  /// **'Stop'**
  String get stop;

  /// No description provided for @connect.
  ///
  /// In en, this message translates to:
  /// **'Connect'**
  String get connect;

  /// No description provided for @connecting.
  ///
  /// In en, this message translates to:
  /// **'Connecting…'**
  String get connecting;

  /// No description provided for @cannotReach.
  ///
  /// In en, this message translates to:
  /// **'Cannot reach LightWarp: {error}'**
  String cannotReach(String error);

  /// No description provided for @wrongToken.
  ///
  /// In en, this message translates to:
  /// **'The server refused the token. Copy the link again with: sudo lightwarp link'**
  String get wrongToken;

  /// No description provided for @engineRunning.
  ///
  /// In en, this message translates to:
  /// **'LightWarp is running'**
  String get engineRunning;

  /// No description provided for @engineStopped.
  ///
  /// In en, this message translates to:
  /// **'LightWarp is stopped'**
  String get engineStopped;

  /// No description provided for @engineStarting.
  ///
  /// In en, this message translates to:
  /// **'Starting…'**
  String get engineStarting;

  /// No description provided for @engineStopping.
  ///
  /// In en, this message translates to:
  /// **'Stopping…'**
  String get engineStopping;

  /// No description provided for @allTunnelsWorking.
  ///
  /// In en, this message translates to:
  /// **'All tunnels are working'**
  String get allTunnelsWorking;

  /// No description provided for @tunnelsWorking.
  ///
  /// In en, this message translates to:
  /// **'{healthy} of {count} tunnels working'**
  String tunnelsWorking(int healthy, int count);

  /// No description provided for @yourProxy.
  ///
  /// In en, this message translates to:
  /// **'Your proxy'**
  String get yourProxy;

  /// No description provided for @rotatingSocks.
  ///
  /// In en, this message translates to:
  /// **'SOCKS5 (rotating)'**
  String get rotatingSocks;

  /// No description provided for @rotatingHttp.
  ///
  /// In en, this message translates to:
  /// **'HTTP (rotating)'**
  String get rotatingHttp;

  /// No description provided for @perTunnelPorts.
  ///
  /// In en, this message translates to:
  /// **'One port per tunnel'**
  String get perTunnelPorts;

  /// No description provided for @perTunnelPortsHint.
  ///
  /// In en, this message translates to:
  /// **'Ports {ports} keep the same exit IP; see Tunnels for the links'**
  String perTunnelPortsHint(String ports);

  /// No description provided for @proxyOnlyOnServer.
  ///
  /// In en, this message translates to:
  /// **'These ports accept connections only on the server itself. Turn on “Allow other devices” in Settings to use them from here.'**
  String get proxyOnlyOnServer;

  /// No description provided for @androidProxyHint.
  ///
  /// In en, this message translates to:
  /// **'Use it in apps that support a SOCKS5 or HTTP proxy, such as Telegram or Firefox.'**
  String get androidProxyHint;

  /// No description provided for @copyAllLinks.
  ///
  /// In en, this message translates to:
  /// **'Copy all proxy links'**
  String get copyAllLinks;

  /// No description provided for @statDownloaded.
  ///
  /// In en, this message translates to:
  /// **'Downloaded'**
  String get statDownloaded;

  /// No description provided for @statUploaded.
  ///
  /// In en, this message translates to:
  /// **'Uploaded'**
  String get statUploaded;

  /// No description provided for @statClients.
  ///
  /// In en, this message translates to:
  /// **'Clients'**
  String get statClients;

  /// No description provided for @statMemory.
  ///
  /// In en, this message translates to:
  /// **'Memory'**
  String get statMemory;

  /// No description provided for @statExitIPs.
  ///
  /// In en, this message translates to:
  /// **'Exit IPs'**
  String get statExitIPs;

  /// No description provided for @tunnelsSummary.
  ///
  /// In en, this message translates to:
  /// **'{healthy}/{count} working · {unique} exit IPs'**
  String tunnelsSummary(int healthy, int count, int unique);

  /// No description provided for @checkAll.
  ///
  /// In en, this message translates to:
  /// **'Check all'**
  String get checkAll;

  /// No description provided for @duplicateIP.
  ///
  /// In en, this message translates to:
  /// **'Same exit IP as another tunnel'**
  String get duplicateIP;

  /// No description provided for @stateUp.
  ///
  /// In en, this message translates to:
  /// **'Running'**
  String get stateUp;

  /// No description provided for @stateStarting.
  ///
  /// In en, this message translates to:
  /// **'Starting'**
  String get stateStarting;

  /// No description provided for @statePending.
  ///
  /// In en, this message translates to:
  /// **'Waiting for an account'**
  String get statePending;

  /// No description provided for @stateDown.
  ///
  /// In en, this message translates to:
  /// **'Not working'**
  String get stateDown;

  /// No description provided for @tunnelN.
  ///
  /// In en, this message translates to:
  /// **'Tunnel {n}'**
  String tunnelN(int n);

  /// No description provided for @exitIP.
  ///
  /// In en, this message translates to:
  /// **'Exit IP'**
  String get exitIP;

  /// No description provided for @endpoint.
  ///
  /// In en, this message translates to:
  /// **'Endpoint'**
  String get endpoint;

  /// No description provided for @account.
  ///
  /// In en, this message translates to:
  /// **'Account'**
  String get account;

  /// No description provided for @connections.
  ///
  /// In en, this message translates to:
  /// **'Connections (active / total)'**
  String get connections;

  /// No description provided for @lastError.
  ///
  /// In en, this message translates to:
  /// **'Last error'**
  String get lastError;

  /// No description provided for @checkNow.
  ///
  /// In en, this message translates to:
  /// **'Check now'**
  String get checkNow;

  /// No description provided for @checkNowHint.
  ///
  /// In en, this message translates to:
  /// **'Test the tunnel and its exit IP'**
  String get checkNowHint;

  /// No description provided for @newEndpoint.
  ///
  /// In en, this message translates to:
  /// **'New endpoint'**
  String get newEndpoint;

  /// No description provided for @newEndpointHint.
  ///
  /// In en, this message translates to:
  /// **'Same account, another Cloudflare address; often a new exit IP'**
  String get newEndpointHint;

  /// No description provided for @newAccount.
  ///
  /// In en, this message translates to:
  /// **'New account'**
  String get newAccount;

  /// No description provided for @newAccountHint.
  ///
  /// In en, this message translates to:
  /// **'Move this tunnel to a spare or new account'**
  String get newAccountHint;

  /// No description provided for @newAccountTitle.
  ///
  /// In en, this message translates to:
  /// **'Use a new account?'**
  String get newAccountTitle;

  /// No description provided for @newAccountMessage.
  ///
  /// In en, this message translates to:
  /// **'The tunnel restarts with a spare account, or registers a new one. Its connections are interrupted.'**
  String get newAccountMessage;

  /// No description provided for @addAccounts.
  ///
  /// In en, this message translates to:
  /// **'Add'**
  String get addAccounts;

  /// No description provided for @noAccounts.
  ///
  /// In en, this message translates to:
  /// **'No accounts yet. Register one or import a file.'**
  String get noAccounts;

  /// No description provided for @registerNew.
  ///
  /// In en, this message translates to:
  /// **'Register new accounts'**
  String get registerNew;

  /// No description provided for @registerNewHint.
  ///
  /// In en, this message translates to:
  /// **'Free WARP accounts from Cloudflare'**
  String get registerNewHint;

  /// No description provided for @howMany.
  ///
  /// In en, this message translates to:
  /// **'How many'**
  String get howMany;

  /// No description provided for @warpPlusKeyOptional.
  ///
  /// In en, this message translates to:
  /// **'WARP+ key (optional)'**
  String get warpPlusKeyOptional;

  /// No description provided for @registerRateHint.
  ///
  /// In en, this message translates to:
  /// **'Cloudflare allows only a few registrations in a row; LightWarp waits between them.'**
  String get registerRateHint;

  /// No description provided for @register.
  ///
  /// In en, this message translates to:
  /// **'Register'**
  String get register;

  /// No description provided for @registered.
  ///
  /// In en, this message translates to:
  /// **'Accounts registered: {n}.'**
  String registered(int n);

  /// No description provided for @importFile.
  ///
  /// In en, this message translates to:
  /// **'Import a file'**
  String get importFile;

  /// No description provided for @importFileHint.
  ///
  /// In en, this message translates to:
  /// **'WireGuard .conf, wgcf-account.toml, MASQUE config.json or accounts.json'**
  String get importFileHint;

  /// No description provided for @pasteConfig.
  ///
  /// In en, this message translates to:
  /// **'Paste a config'**
  String get pasteConfig;

  /// No description provided for @pasteConfigHint.
  ///
  /// In en, this message translates to:
  /// **'[Interface]\nPrivateKey = …'**
  String get pasteConfigHint;

  /// No description provided for @import.
  ///
  /// In en, this message translates to:
  /// **'Import'**
  String get import;

  /// No description provided for @imported.
  ///
  /// In en, this message translates to:
  /// **'Accounts imported: {n}.'**
  String imported(int n);

  /// No description provided for @skippedEntries.
  ///
  /// In en, this message translates to:
  /// **'Broken entries skipped: {n}.'**
  String skippedEntries(int n);

  /// No description provided for @warpPlusKey.
  ///
  /// In en, this message translates to:
  /// **'WARP+ key'**
  String get warpPlusKey;

  /// No description provided for @warpPlusKeyHint.
  ///
  /// In en, this message translates to:
  /// **'A key from the 1.1.1.1 app (Account → Key)'**
  String get warpPlusKeyHint;

  /// No description provided for @licenseApplied.
  ///
  /// In en, this message translates to:
  /// **'Key applied; account type: {type}'**
  String licenseApplied(String type);

  /// No description provided for @applyWarpPlus.
  ///
  /// In en, this message translates to:
  /// **'Apply a WARP+ key'**
  String get applyWarpPlus;

  /// No description provided for @copyId.
  ///
  /// In en, this message translates to:
  /// **'Copy ID'**
  String get copyId;

  /// No description provided for @removeAccountTitle.
  ///
  /// In en, this message translates to:
  /// **'Remove account {id}?'**
  String removeAccountTitle(String id);

  /// No description provided for @removeAccountMessage.
  ///
  /// In en, this message translates to:
  /// **'It is removed from this LightWarp.'**
  String get removeAccountMessage;

  /// No description provided for @removeAccountInUse.
  ///
  /// In en, this message translates to:
  /// **'Tunnel {slot} uses it and moves to another account.'**
  String removeAccountInUse(int slot);

  /// No description provided for @alsoDeleteAtCloudflare.
  ///
  /// In en, this message translates to:
  /// **'Also delete it at Cloudflare'**
  String get alsoDeleteAtCloudflare;

  /// No description provided for @free.
  ///
  /// In en, this message translates to:
  /// **'Free'**
  String get free;

  /// No description provided for @spare.
  ///
  /// In en, this message translates to:
  /// **'spare'**
  String get spare;

  /// No description provided for @inTunnel.
  ///
  /// In en, this message translates to:
  /// **'in tunnel {slot}'**
  String inTunnel(int slot);

  /// No description provided for @accountBroken.
  ///
  /// In en, this message translates to:
  /// **'broken'**
  String get accountBroken;

  /// No description provided for @accountDisabled.
  ///
  /// In en, this message translates to:
  /// **'disabled'**
  String get accountDisabled;

  /// No description provided for @sectionProxy.
  ///
  /// In en, this message translates to:
  /// **'Proxy'**
  String get sectionProxy;

  /// No description provided for @sectionConnection.
  ///
  /// In en, this message translates to:
  /// **'Connection to Cloudflare'**
  String get sectionConnection;

  /// No description provided for @sectionTools.
  ///
  /// In en, this message translates to:
  /// **'Tools'**
  String get sectionTools;

  /// No description provided for @sectionApp.
  ///
  /// In en, this message translates to:
  /// **'App'**
  String get sectionApp;

  /// No description provided for @readOnlyDefaults.
  ///
  /// In en, this message translates to:
  /// **'LightWarp runs on built-in defaults (no config file), so settings cannot be changed here.'**
  String get readOnlyDefaults;

  /// No description provided for @readOnlyConfig.
  ///
  /// In en, this message translates to:
  /// **'LightWarp cannot write {path}; settings are read-only.'**
  String readOnlyConfig(String path);

  /// No description provided for @tunnelCount.
  ///
  /// In en, this message translates to:
  /// **'Tunnels'**
  String get tunnelCount;

  /// No description provided for @tunnelCountHint.
  ///
  /// In en, this message translates to:
  /// **'One WARP account and one port each'**
  String get tunnelCountHint;

  /// No description provided for @shareLocal.
  ///
  /// In en, this message translates to:
  /// **'Allow other devices'**
  String get shareLocal;

  /// No description provided for @shareRemote.
  ///
  /// In en, this message translates to:
  /// **'Allow other devices'**
  String get shareRemote;

  /// No description provided for @shareHint.
  ///
  /// In en, this message translates to:
  /// **'Proxy ports listen on all addresses, not only on this machine. Needs a username and password.'**
  String get shareHint;

  /// No description provided for @username.
  ///
  /// In en, this message translates to:
  /// **'Username'**
  String get username;

  /// No description provided for @password.
  ///
  /// In en, this message translates to:
  /// **'Password'**
  String get password;

  /// No description provided for @passwordHint.
  ///
  /// In en, this message translates to:
  /// **'For the proxy ports; empty = no login'**
  String get passwordHint;

  /// No description provided for @sharedNeedsPassword.
  ///
  /// In en, this message translates to:
  /// **'Set a username and password before allowing other devices.'**
  String get sharedNeedsPassword;

  /// No description provided for @rotation.
  ///
  /// In en, this message translates to:
  /// **'Rotation'**
  String get rotation;

  /// No description provided for @rotationRoundRobin.
  ///
  /// In en, this message translates to:
  /// **'In turn'**
  String get rotationRoundRobin;

  /// No description provided for @rotationRandom.
  ///
  /// In en, this message translates to:
  /// **'Random'**
  String get rotationRandom;

  /// No description provided for @rotationLeastConn.
  ///
  /// In en, this message translates to:
  /// **'Least busy'**
  String get rotationLeastConn;

  /// No description provided for @rotationSticky.
  ///
  /// In en, this message translates to:
  /// **'Same tunnel per client'**
  String get rotationSticky;

  /// No description provided for @transportHint.
  ///
  /// In en, this message translates to:
  /// **'WireGuard is faster and lighter; MASQUE (HTTP/3 on UDP 443) helps where WireGuard is blocked.'**
  String get transportHint;

  /// No description provided for @ipVersion.
  ///
  /// In en, this message translates to:
  /// **'Exit IP version'**
  String get ipVersion;

  /// No description provided for @ipAuto.
  ///
  /// In en, this message translates to:
  /// **'Automatic'**
  String get ipAuto;

  /// No description provided for @ipv6First.
  ///
  /// In en, this message translates to:
  /// **'IPv6 first'**
  String get ipv6First;

  /// No description provided for @ipv6Only.
  ///
  /// In en, this message translates to:
  /// **'IPv6 only'**
  String get ipv6Only;

  /// No description provided for @uniqueIPs.
  ///
  /// In en, this message translates to:
  /// **'Different exit IPs'**
  String get uniqueIPs;

  /// No description provided for @uniqueIPsHint.
  ///
  /// In en, this message translates to:
  /// **'Change tunnels that share an exit IP (best effort)'**
  String get uniqueIPsHint;

  /// No description provided for @antiFilter.
  ///
  /// In en, this message translates to:
  /// **'Anti-filtering noise'**
  String get antiFilter;

  /// No description provided for @antiFilterHint.
  ///
  /// In en, this message translates to:
  /// **'Send junk packets before each WireGuard handshake'**
  String get antiFilterHint;

  /// No description provided for @endpoints.
  ///
  /// In en, this message translates to:
  /// **'Custom endpoints'**
  String get endpoints;

  /// No description provided for @endpointsHint.
  ///
  /// In en, this message translates to:
  /// **'One per line; empty = automatic'**
  String get endpointsHint;

  /// No description provided for @settingsSaved.
  ///
  /// In en, this message translates to:
  /// **'Saved and applied'**
  String get settingsSaved;

  /// No description provided for @settingsSavedOffline.
  ///
  /// In en, this message translates to:
  /// **'Saved. LightWarp uses it from its next start.'**
  String get settingsSavedOffline;

  /// No description provided for @restartNeeded.
  ///
  /// In en, this message translates to:
  /// **'Restart needed'**
  String get restartNeeded;

  /// No description provided for @restartNeededMessage.
  ///
  /// In en, this message translates to:
  /// **'Saved. These settings apply after a restart: {keys}. Restart LightWarp now?'**
  String restartNeededMessage(String keys);

  /// No description provided for @restartNow.
  ///
  /// In en, this message translates to:
  /// **'Restart'**
  String get restartNow;

  /// No description provided for @restarted.
  ///
  /// In en, this message translates to:
  /// **'LightWarp restarted'**
  String get restarted;

  /// No description provided for @restartLightWarp.
  ///
  /// In en, this message translates to:
  /// **'Restart LightWarp'**
  String get restartLightWarp;

  /// No description provided for @restartMessage.
  ///
  /// In en, this message translates to:
  /// **'Open connections are interrupted for a few seconds.'**
  String get restartMessage;

  /// No description provided for @doctor.
  ///
  /// In en, this message translates to:
  /// **'Diagnostics'**
  String get doctor;

  /// No description provided for @doctorHint.
  ///
  /// In en, this message translates to:
  /// **'What blocks WARP on this network'**
  String get doctorHint;

  /// No description provided for @doctorRunning.
  ///
  /// In en, this message translates to:
  /// **'Checking clock, DNS, UDP, QUIC and the WARP API…'**
  String get doctorRunning;

  /// No description provided for @doctorAllGood.
  ///
  /// In en, this message translates to:
  /// **'No problems found'**
  String get doctorAllGood;

  /// No description provided for @doctorWarnings.
  ///
  /// In en, this message translates to:
  /// **'Warnings: {warns}'**
  String doctorWarnings(int warns);

  /// No description provided for @doctorProblems.
  ///
  /// In en, this message translates to:
  /// **'Problems: {fails}, warnings: {warns}'**
  String doctorProblems(int fails, int warns);

  /// No description provided for @runAgain.
  ///
  /// In en, this message translates to:
  /// **'Run again'**
  String get runAgain;

  /// No description provided for @logs.
  ///
  /// In en, this message translates to:
  /// **'Logs'**
  String get logs;

  /// No description provided for @followLogs.
  ///
  /// In en, this message translates to:
  /// **'Follow new lines'**
  String get followLogs;

  /// No description provided for @editConfig.
  ///
  /// In en, this message translates to:
  /// **'Edit config file'**
  String get editConfig;

  /// No description provided for @editConfigHint.
  ///
  /// In en, this message translates to:
  /// **'All settings as YAML; checked before saving'**
  String get editConfigHint;

  /// No description provided for @discardChanges.
  ///
  /// In en, this message translates to:
  /// **'Discard your changes?'**
  String get discardChanges;

  /// No description provided for @discard.
  ///
  /// In en, this message translates to:
  /// **'Discard'**
  String get discard;

  /// No description provided for @servers.
  ///
  /// In en, this message translates to:
  /// **'Servers'**
  String get servers;

  /// No description provided for @addServer.
  ///
  /// In en, this message translates to:
  /// **'Add server'**
  String get addServer;

  /// No description provided for @editServer.
  ///
  /// In en, this message translates to:
  /// **'Edit server'**
  String get editServer;

  /// No description provided for @addServerHelp.
  ///
  /// In en, this message translates to:
  /// **'To manage a LightWarp server, install it with --app (or run “sudo lightwarp link” on it) and paste the link here.'**
  String get addServerHelp;

  /// No description provided for @removeServerTitle.
  ///
  /// In en, this message translates to:
  /// **'Remove {name} from the app?'**
  String removeServerTitle(String name);

  /// No description provided for @pasteLinkHelp.
  ///
  /// In en, this message translates to:
  /// **'Paste the link that “sudo lightwarp link” printed on the server.'**
  String get pasteLinkHelp;

  /// No description provided for @serverLink.
  ///
  /// In en, this message translates to:
  /// **'Server link'**
  String get serverLink;

  /// No description provided for @enterManually.
  ///
  /// In en, this message translates to:
  /// **'Enter the details instead'**
  String get enterManually;

  /// No description provided for @serverName.
  ///
  /// In en, this message translates to:
  /// **'Name'**
  String get serverName;

  /// No description provided for @host.
  ///
  /// In en, this message translates to:
  /// **'Address'**
  String get host;

  /// No description provided for @port.
  ///
  /// In en, this message translates to:
  /// **'API port'**
  String get port;

  /// No description provided for @apiToken.
  ///
  /// In en, this message translates to:
  /// **'API token'**
  String get apiToken;

  /// No description provided for @fingerprint.
  ///
  /// In en, this message translates to:
  /// **'Certificate fingerprint (SHA-256)'**
  String get fingerprint;

  /// No description provided for @hostPortRequired.
  ///
  /// In en, this message translates to:
  /// **'Enter the address and the API port.'**
  String get hostPortRequired;

  /// No description provided for @fingerprintRequired.
  ///
  /// In en, this message translates to:
  /// **'TLS needs the 64-character certificate fingerprint.'**
  String get fingerprintRequired;

  /// No description provided for @welcome.
  ///
  /// In en, this message translates to:
  /// **'Welcome to LightWarp'**
  String get welcome;

  /// No description provided for @welcomeRemote.
  ///
  /// In en, this message translates to:
  /// **'Add a LightWarp server to manage it from here.'**
  String get welcomeRemote;

  /// No description provided for @language.
  ///
  /// In en, this message translates to:
  /// **'Language'**
  String get language;

  /// No description provided for @languageSystem.
  ///
  /// In en, this message translates to:
  /// **'System'**
  String get languageSystem;

  /// No description provided for @theme.
  ///
  /// In en, this message translates to:
  /// **'Theme'**
  String get theme;

  /// No description provided for @themeSystem.
  ///
  /// In en, this message translates to:
  /// **'System'**
  String get themeSystem;

  /// No description provided for @themeLight.
  ///
  /// In en, this message translates to:
  /// **'Light'**
  String get themeLight;

  /// No description provided for @themeDark.
  ///
  /// In en, this message translates to:
  /// **'Dark'**
  String get themeDark;

  /// No description provided for @autostart.
  ///
  /// In en, this message translates to:
  /// **'Connect when the app opens'**
  String get autostart;

  /// No description provided for @about.
  ///
  /// In en, this message translates to:
  /// **'About'**
  String get about;

  /// No description provided for @aboutText.
  ///
  /// In en, this message translates to:
  /// **'A light pool of SOCKS5 and HTTP proxies over Cloudflare WARP.'**
  String get aboutText;

  /// No description provided for @appVersion.
  ///
  /// In en, this message translates to:
  /// **'App version'**
  String get appVersion;

  /// No description provided for @engineVersion.
  ///
  /// In en, this message translates to:
  /// **'LightWarp version'**
  String get engineVersion;

  /// No description provided for @engineSystem.
  ///
  /// In en, this message translates to:
  /// **'System'**
  String get engineSystem;

  /// No description provided for @configFile.
  ///
  /// In en, this message translates to:
  /// **'Config file'**
  String get configFile;

  /// No description provided for @disconnect.
  ///
  /// In en, this message translates to:
  /// **'Disconnect'**
  String get disconnect;

  /// No description provided for @stateOff.
  ///
  /// In en, this message translates to:
  /// **'Not connected'**
  String get stateOff;

  /// No description provided for @stateOn.
  ///
  /// In en, this message translates to:
  /// **'Connected'**
  String get stateOn;

  /// No description provided for @connectionMode.
  ///
  /// In en, this message translates to:
  /// **'Connection mode'**
  String get connectionMode;

  /// No description provided for @modeVpn.
  ///
  /// In en, this message translates to:
  /// **'Whole device (VPN)'**
  String get modeVpn;

  /// No description provided for @modeSystemProxy.
  ///
  /// In en, this message translates to:
  /// **'System proxy'**
  String get modeSystemProxy;

  /// No description provided for @modeProxyOnly.
  ///
  /// In en, this message translates to:
  /// **'Proxy only'**
  String get modeProxyOnly;

  /// No description provided for @onVpn.
  ///
  /// In en, this message translates to:
  /// **'All apps on this device go through WARP.'**
  String get onVpn;

  /// No description provided for @onSystemProxy.
  ///
  /// In en, this message translates to:
  /// **'Browsers and apps that follow the system proxy go through WARP.'**
  String get onSystemProxy;

  /// No description provided for @onProxyOnly.
  ///
  /// In en, this message translates to:
  /// **'Only apps you set to use the proxy below go through WARP.'**
  String get onProxyOnly;

  /// No description provided for @offHint.
  ///
  /// In en, this message translates to:
  /// **'Tap to connect through Cloudflare WARP.'**
  String get offHint;

  /// No description provided for @vpnDenied.
  ///
  /// In en, this message translates to:
  /// **'Android did not allow the VPN. Tap Connect and accept the request.'**
  String get vpnDenied;

  /// No description provided for @connectFailed.
  ///
  /// In en, this message translates to:
  /// **'Could not connect: {error}'**
  String connectFailed(String error);

  /// No description provided for @vpnTraffic.
  ///
  /// In en, this message translates to:
  /// **'This device: ↓ {down} ↑ {up}'**
  String vpnTraffic(String down, String up);

  /// No description provided for @useThisDevice.
  ///
  /// In en, this message translates to:
  /// **'Use WARP on this device'**
  String get useThisDevice;

  /// No description provided for @adminDenied.
  ///
  /// In en, this message translates to:
  /// **'Administrator permission was not given, so the VPN did not start. “System proxy” connects without it.'**
  String get adminDenied;

  /// No description provided for @vpnNeedsAdmin.
  ///
  /// In en, this message translates to:
  /// **'Asks for administrator permission when you connect.'**
  String get vpnNeedsAdmin;

  /// No description provided for @accountsSummary.
  ///
  /// In en, this message translates to:
  /// **'{count} accounts · {plus} WARP+'**
  String accountsSummary(int count, int plus);

  /// No description provided for @haveWarpPlusKey.
  ///
  /// In en, this message translates to:
  /// **'Have a WARP+ key?'**
  String get haveWarpPlusKey;

  /// No description provided for @warpPlusPromo.
  ///
  /// In en, this message translates to:
  /// **'Put it on account #{n} for more speed and steadier tunnels.'**
  String warpPlusPromo(int n);

  /// No description provided for @settingsHint.
  ///
  /// In en, this message translates to:
  /// **'Changes apply when you tap Save'**
  String get settingsHint;

  /// No description provided for @engineOffTitle.
  ///
  /// In en, this message translates to:
  /// **'LightWarp is off'**
  String get engineOffTitle;

  /// No description provided for @engineOffHint.
  ///
  /// In en, this message translates to:
  /// **'Tunnels and the live log exist only while LightWarp runs. Start it to see them; the VPN stays off until you tap Connect.'**
  String get engineOffHint;

  /// No description provided for @startLightWarp.
  ///
  /// In en, this message translates to:
  /// **'Start LightWarp'**
  String get startLightWarp;

  /// No description provided for @engineOutput.
  ///
  /// In en, this message translates to:
  /// **'LightWarp\'s last output'**
  String get engineOutput;
}

class _LDelegate extends LocalizationsDelegate<L> {
  const _LDelegate();

  @override
  Future<L> load(Locale locale) {
    return SynchronousFuture<L>(lookupL(locale));
  }

  @override
  bool isSupported(Locale locale) => <String>['ckb', 'en', 'fa', 'ru', 'zh'].contains(locale.languageCode);

  @override
  bool shouldReload(_LDelegate old) => false;
}

L lookupL(Locale locale) {
  // Lookup logic when only language code is specified.
  switch (locale.languageCode) {
    case 'ckb':
      return LCkb();
    case 'en':
      return LEn();
    case 'fa':
      return LFa();
    case 'ru':
      return LRu();
    case 'zh':
      return LZh();
  }

  throw FlutterError(
    'L.delegate failed to load unsupported locale "$locale". This is likely '
    'an issue with the localizations generation tool. Please file an issue '
    'on GitHub with a reproducible sample app and the gen-l10n configuration '
    'that was used.',
  );
}
