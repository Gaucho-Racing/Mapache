import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';
import 'package:url_launcher/url_launcher.dart';

import '../build_info.dart';
import '../data/gateway.dart';
import '../data/models.dart';
import '../providers.dart';
import '../telemetry/recorder.dart';
import 'kit.dart';
import 'nav.dart';
import 'theme.dart';

Future<void> switchOrganization(WidgetRef ref) async {
  await ref.read(recorderProvider.notifier).stop();
  await ref.read(selectedOrgProvider.notifier).select(null);
}

Future<void> signOut(WidgetRef ref) async {
  await ref.read(recorderProvider.notifier).stop();
  await ref.read(sessionProvider).signOut();
}

bool _hasOtherOrgs(WidgetRef ref) => (ref.watch(organizationsProvider).value?.length ?? 0) > 1;

const _listPadding = EdgeInsets.fromLTRB(16, 8, 16, 24);

class _Refreshable extends StatelessWidget {
  const _Refreshable({required this.onRefresh, required this.children});

  final Future<void> Function() onRefresh;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) => RefreshIndicator(
    color: Palette.foreground,
    backgroundColor: Palette.panelRaised,
    onRefresh: onRefresh,
    child: ListView(
      padding: pagePadding(context, _listPadding),
      physics: const AlwaysScrollableScrollPhysics(),
      children: children,
    ),
  );
}

enum _Section {
  vehicles('Vehicles', Icons.directions_car_outlined),
  devices('Devices', Icons.memory_outlined),
  settings('Settings', Icons.settings_outlined);

  const _Section(this.title, this.icon);

  final String title;
  final IconData icon;

  Widget page(Organization org) => switch (this) {
    vehicles => VehiclesScreen(org: org),
    devices => DevicesScreen(org: org),
    settings => SettingsScreen(org: org),
  };
}

/// On a phone each section opens as its own page; on a wide screen, like the
/// unfolded iPhone Duo, the selected one sits beside the list instead.
class HomeScreen extends ConsumerStatefulWidget {
  const HomeScreen({super.key, required this.org});

  final Organization org;

  @override
  ConsumerState<HomeScreen> createState() => _HomeScreenState();
}

class _HomeScreenState extends ConsumerState<HomeScreen> {
  _Section _section = _Section.vehicles;

  Organization get org => widget.org;

  Future<void> _refresh() async {
    ref.invalidate(vehiclesProvider(org.id));
    ref.invalidate(devicesProvider(org.id));
    await Future.wait([ref.read(vehiclesProvider(org.id).future), ref.read(devicesProvider(org.id).future)]);
  }

  @override
  Widget build(BuildContext context) {
    final split = MediaQuery.sizeOf(context).width >= Layout.columns;
    return MapachePage(
      maxWidth: split ? Layout.widePage : Layout.page,
      child: split ? _split() : _Refreshable(onRefresh: _refresh, children: _menu(split: false)),
    );
  }

  Widget _split() => Builder(
    builder: (context) {
      final gutter = PageFrame.maybeOf(context)?.gutter ?? 0;
      final bottom = MediaQuery.paddingOf(context).bottom;
      return Row(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          SizedBox(
            width: 320 + gutter,
            child: RefreshIndicator(
              color: Palette.foreground,
              backgroundColor: Palette.panelRaised,
              onRefresh: _refresh,
              child: ListView(
                padding: EdgeInsets.fromLTRB(16 + gutter, 8, 8, 24 + bottom),
                physics: const AlwaysScrollableScrollPhysics(),
                children: _menu(split: true),
              ),
            ),
          ),
          Expanded(
            child: Padding(
              padding: EdgeInsets.only(right: gutter),
              child: PageFrame(
                gutter: 0,
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Padding(
                      padding: const EdgeInsets.fromLTRB(16, 12, 16, 4),
                      child: Text(
                        _section.title,
                        style: const TextStyle(fontSize: 20, fontWeight: FontWeight.w600, letterSpacing: -0.4),
                      ),
                    ),
                    Expanded(
                      child: KeyedSubtree(key: ValueKey(_section), child: _section.page(org)),
                    ),
                  ],
                ),
              ),
            ),
          ),
        ],
      );
    },
  );

  List<Widget> _menu({required bool split}) {
    final vehicles = ref.watch(vehiclesProvider(org.id)).value?.where((v) => !v.archived).length;
    final devices = ref.watch(devicesProvider(org.id)).value?.length;
    String? detail(_Section section) => switch (section) {
      _Section.vehicles => vehicles?.toString(),
      _Section.devices => devices?.toString(),
      _Section.settings => null,
    };
    return [
      const SectionLabel('Organization'),
      RowGroup(
        children: [
          _OrgRow(
            org: org,
            trailing: _hasOtherOrgs(ref)
                ? Btn(
                    label: 'Switch',
                    variant: BtnVariant.outline,
                    size: BtnSize.sm,
                    onPressed: () => switchOrganization(ref),
                  )
                : null,
          ),
        ],
      ),
      const SizedBox(height: 24),
      const SectionLabel('Manage'),
      RowGroup(
        children: [
          for (final section in _Section.values)
            NavRow(
              icon: section.icon,
              label: section.title,
              detail: detail(section),
              selected: split && section == _section,
              onTap: split
                  ? () => setState(() => _section = section)
                  : () => openPage(context, title: section.title, child: section.page(org)),
            ),
        ],
      ),
    ];
  }
}

class _OrgRow extends StatelessWidget {
  const _OrgRow({required this.org, this.trailing});

  final Organization org;
  final Widget? trailing;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.all(12),
    child: Row(
      children: [
        Container(
          width: 36,
          height: 36,
          alignment: Alignment.center,
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(Radii.md),
            gradient: const LinearGradient(
              begin: Alignment.topLeft,
              end: Alignment.bottomRight,
              colors: [Palette.grPurple, Palette.grPink],
            ),
          ),
          child: Text(
            org.name.characters.firstOrNull?.toUpperCase() ?? '?',
            style: const TextStyle(fontSize: 16, fontWeight: FontWeight.w600, color: Colors.white),
          ),
        ),
        const SizedBox(width: 12),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                org.name,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(fontSize: 15, fontWeight: FontWeight.w600),
              ),
              const SizedBox(height: 2),
              Text(org.slug, style: mono(size: 12, color: Palette.mutedForeground)),
            ],
          ),
        ),
        if (trailing != null) ...[const SizedBox(width: 12), trailing!],
      ],
    ),
  );
}

Widget _loadFailed(Object error, VoidCallback retry) => Column(
  crossAxisAlignment: CrossAxisAlignment.stretch,
  children: [
    FormError(errorMessage(error)),
    const SizedBox(height: 12),
    Btn(label: 'Try again', variant: BtnVariant.outline, onPressed: retry),
  ],
);

const _loadingRow = Padding(padding: EdgeInsets.only(top: 64), child: Loading());

class VehiclesScreen extends ConsumerWidget {
  const VehiclesScreen({super.key, required this.org});

  final Organization org;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final vehicles = ref.watch(vehiclesProvider(org.id));
    final linked = {...?ref.watch(thisPhoneProvider(org.id)).value?.connections.map((c) => c.vehicleId)};
    Future<void> refresh() async {
      ref.invalidate(vehiclesProvider(org.id));
      await ref.read(vehiclesProvider(org.id).future);
    }

    return _Refreshable(
      onRefresh: refresh,
      children: [
        switch (vehicles) {
          AsyncValue(value: final list?) when list.isEmpty => const Notice(
            'No vehicles yet. Add one in Mapache on the web.',
          ),
          AsyncValue(value: final list?) => RowGroup(
            children: [
              for (final v in [...list.where((v) => !v.archived), ...list.where((v) => v.archived)])
                SettingRow(
                  title: v.name,
                  description: Text(v.slug, style: mono(size: 12, color: Palette.mutedForeground)),
                  trailing: v.archived
                      ? const Tag('Archived', variant: BadgeVariant.outline)
                      : linked.contains(v.id)
                      ? const Tag('Linked', variant: BadgeVariant.live, icon: Icons.link)
                      : null,
                ),
            ],
          ),
          AsyncError(:final error) => _loadFailed(error, refresh),
          _ => _loadingRow,
        },
      ],
    );
  }
}

class DevicesScreen extends ConsumerWidget {
  const DevicesScreen({super.key, required this.org});

  final Organization org;

  static IconData _icon(String kind) => switch (kind) {
    'mobile' => Icons.smartphone_outlined,
    'tcm' => Icons.memory_outlined,
    _ => Icons.developer_board_outlined,
  };

  static String _kind(String kind) => switch (kind) {
    'mobile' => 'Mobile',
    'tcm' => 'TCM',
    _ => 'Custom',
  };

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final devices = ref.watch(devicesProvider(org.id));
    final thisPhone = ref.watch(thisPhoneProvider(org.id)).value?.id;
    Future<void> refresh() async {
      ref.invalidate(devicesProvider(org.id));
      await ref.read(devicesProvider(org.id).future);
    }

    return _Refreshable(
      onRefresh: refresh,
      children: [
        switch (devices) {
          AsyncValue(value: final list?) when list.isEmpty => const Notice('No devices yet.'),
          AsyncValue(value: final list?) => RowGroup(
            children: [
              for (final d in list)
                Row(
                  children: [
                    Padding(
                      padding: const EdgeInsets.only(left: 16),
                      child: Icon(_icon(d.kind), size: 20, color: Palette.mutedForeground),
                    ),
                    Expanded(
                      child: SettingRow(
                        title: d.name,
                        description: Text(
                          '${_kind(d.kind)} · ${d.connections.length} '
                          '${d.connections.length == 1 ? 'vehicle' : 'vehicles'}',
                        ),
                        trailing: d.disabled
                            ? const Tag('Disabled', variant: BadgeVariant.warning, icon: Icons.block)
                            : d.id == thisPhone
                            ? const Tag('This phone')
                            : null,
                      ),
                    ),
                  ],
                ),
            ],
          ),
          AsyncError(:final error) => _loadFailed(error, refresh),
          _ => _loadingRow,
        },
      ],
    );
  }
}

class SettingsScreen extends ConsumerWidget {
  const SettingsScreen({super.key, required this.org});

  final Organization org;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final profile = ref.watch(profileProvider).value;
    final config = ref.watch(configProvider);
    final value = mono(size: 12, color: Palette.mutedForeground);
    return ListView(
      padding: pagePadding(context, _listPadding),
      children: [
        const SectionLabel('Account'),
        RowGroup(
          children: [SettingRow(title: profile?.displayName ?? 'Signed in', description: Text(profile?.email ?? ''))],
        ),
        const SizedBox(height: 24),
        const SectionLabel('Organization'),
        RowGroup(
          children: [
            SettingRow(
              title: org.name,
              description: Text(org.slug, style: value),
              trailing: _hasOtherOrgs(ref)
                  ? Btn(
                      label: 'Switch',
                      variant: BtnVariant.outline,
                      size: BtnSize.sm,
                      onPressed: () => switchOrganization(ref),
                    )
                  : null,
            ),
          ],
        ),
        const SizedBox(height: 24),
        SectionLabel('Environment · ${config.environment}'),
        RowGroup(
          children: [
            SettingRow(
              title: 'API',
              description: Text('${config.apiBaseUrl}', style: value),
            ),
            SettingRow(
              title: 'Telemetry',
              description: Text('${config.mqttUri}', style: value),
            ),
            SettingRow(
              title: BuildInfo.label,
              description: Text(_builtAtLabel(BuildInfo.builtAt), style: value),
              trailing: BuildInfo.environment == BuildEnvironment.staging
                  ? Btn(
                      label: 'Commit',
                      variant: BtnVariant.outline,
                      size: BtnSize.sm,
                      onPressed: () => launchUrl(BuildInfo.commitUrl, mode: LaunchMode.externalApplication),
                    )
                  : null,
            ),
          ],
        ),
        const SizedBox(height: 32),
        Btn(
          label: 'Sign out',
          variant: BtnVariant.outline,
          leading: Icons.logout,
          expand: true,
          onPressed: () => signOut(ref),
        ),
      ],
    );
  }
}

String _builtAtLabel(DateTime? builtAt) {
  if (builtAt == null) return 'Local build';
  final t = builtAt.toLocal();
  String two(int n) => n.toString().padLeft(2, '0');
  return 'Built ${t.year}-${two(t.month)}-${two(t.day)} ${two(t.hour)}:${two(t.minute)}';
}
