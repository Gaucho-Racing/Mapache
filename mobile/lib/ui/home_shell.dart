import 'dart:math';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../data/models.dart';
import '../data/network.dart';
import '../providers.dart';
import '../telemetry/backlog.dart';
import '../telemetry/recorder.dart';
import '../video/video_uploads.dart';
import 'home_screen.dart';
import 'nav.dart';
import 'kit.dart';
import 'motion.dart';
import 'record_screen.dart';
import 'theme.dart';
import 'uploads_screen.dart';

class HomeShell extends ConsumerStatefulWidget {
  const HomeShell({super.key, required this.org});

  final Organization org;

  @override
  ConsumerState<HomeShell> createState() => _HomeShellState();
}

class _HomeShellState extends ConsumerState<HomeShell> with SingleTickerProviderStateMixin {
  static const _uploadsTab = 2;

  final _navigators = List.generate(3, (_) => GlobalKey<NavigatorState>());
  final _wordmarks = List.generate(3, (_) => WordmarkRegistry());
  final _canPop = List.generate(3, (_) => ValueNotifier(false));
  late final _flight = WordmarkFlight(this);
  int _tab = 0;

  @override
  void dispose() {
    _flight.dispose();
    for (final notifier in _canPop) {
      notifier.dispose();
    }
    super.dispose();
  }

  void _select(int tab) {
    if (tab == _tab) {
      _navigators[tab].currentState?.popUntil((route) => route.isFirst);
      return;
    }
    _flight.fly(context, from: _wordmarks[_tab], to: _wordmarks[tab]);
    setState(() => _tab = tab);
  }

  @override
  Widget build(BuildContext context) {
    final org = widget.org;
    ref.listen(backlogProvider, (_, _) {});
    ref.listen(videoUploadsProvider, (_, _) {});
    ref.listen(networkProvider.select((s) => s.online), (was, online) {
      if (!online || was != false) return;
      ref
        ..invalidate(profileProvider)
        ..invalidate(permissionsProvider(org.id))
        ..invalidate(vehiclesProvider(org.id))
        ..invalidate(devicesProvider(org.id));
    });
    final online = ref.watch(networkProvider.select((s) => s.online));
    final recording = ref.watch(recorderProvider.select((s) => s.recording));
    final shortcut = ref.watch(recordShortcutProvider);
    final target = _tab == 1 ? shortcut : null;
    final roots = [HomeScreen(org: org), RecordScreen(org: org), UploadsScreen(org: org)];
    final offline = online ? null : _OfflineBar(onTap: () => _select(_uploadsTab));
    final items = [
      const _TabItem(icon: Icons.home_outlined, activeIcon: Icons.home_rounded, label: 'Home'),
      _TabItem(
        icon: recording ? Icons.navigation : Icons.navigation_outlined,
        activeIcon: Icons.navigation,
        label: recording ? 'Recording' : 'Record',
        color: recording ? Palette.critical : null,
      ),
      const _TabItem(icon: Icons.cloud_upload_outlined, activeIcon: Icons.cloud_upload, label: 'Uploads'),
    ];
    final media = MediaQuery.of(context);
    final viewPadding = media.viewPadding;
    final strip = stripSide(viewPadding) ?? (media.orientation == Orientation.landscape ? StripSide.right : null);
    final tabs = SideStrip(
      active: strip != null,
      child: IndexedStack(
        index: _tab,
        children: [
          for (final (i, root) in roots.indexed)
            NavigatorPopHandler<Object?>(
              enabled: i == _tab,
              onPopWithResult: (_) => _navigators[i].currentState?.maybePop(),
              child: TickerMode(
                enabled: i == _tab,
                child: TabNavigator(
                  navigatorKey: _navigators[i],
                  wordmarks: _wordmarks[i],
                  canPop: _canPop[i],
                  root: root,
                ),
              ),
            ),
        ],
      ),
    );
    if (strip == null) {
      return Scaffold(
        body: tabs,
        bottomNavigationBar: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Reveal(
              child: offline == null ? null : Padding(padding: const EdgeInsets.only(bottom: 8), child: offline),
            ),
            _TabBar(
              index: _tab,
              onSelect: _select,
              items: items,
              record: target == null ? null : _RecordButton(target: target, size: 48),
            ),
          ],
        ),
      );
    }
    final inset = strip == StripSide.right ? viewPadding.right : viewPadding.left;
    final width = max(inset, _stripWidth);
    EdgeInsets reserve(EdgeInsets insets) =>
        strip == StripSide.right ? insets.copyWith(right: width) : insets.copyWith(left: width);
    return Scaffold(
      body: Stack(
        children: [
          Positioned.fill(
            child: width > inset
                ? MediaQuery(
                    data: media.copyWith(padding: reserve(media.padding), viewPadding: reserve(viewPadding)),
                    child: tabs,
                  )
                : tabs,
          ),
          Positioned(
            top: 0,
            bottom: 0,
            width: width,
            left: strip == StripSide.left ? 0 : null,
            right: strip == StripSide.right ? 0 : null,
            child: _StripBar(
              index: _tab,
              onSelect: _select,
              items: items,
              canPop: _canPop[_tab],
              onBack: () => _navigators[_tab].currentState?.maybePop(),
              record: target == null ? null : _RecordButton(target: target),
            ),
          ),
          Positioned(
            top: 0,
            left: strip == StripSide.left ? width : 0,
            right: strip == StripSide.right ? width : 0,
            child: SafeArea(
              bottom: false,
              child: Align(child: Reveal(child: offline)),
            ),
          ),
        ],
      ),
    );
  }
}

/// Shown under every tab while Mapache cannot be reached.
class _OfflineBar extends StatelessWidget {
  const _OfflineBar({required this.onTap});

  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => Material(
    color: Palette.panel,
    shape: const StadiumBorder(side: BorderSide(color: Palette.borderStrong)),
    clipBehavior: Clip.antiAlias,
    child: InkWell(
      onTap: onTap,
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            const StatusLabel(tone: Tone.warning, label: 'Offline', icon: Icons.cloud_off_outlined),
            const SizedBox(width: 8),
            Flexible(
              child: Text(
                'Recording saves to this phone',
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(fontSize: 12, color: Palette.mutedForeground),
              ),
            ),
          ],
        ),
      ),
    ),
  );
}

class _TabItem {
  const _TabItem({required this.icon, required this.activeIcon, required this.label, this.color});

  final IconData icon;
  final IconData activeIcon;
  final String label;
  final Color? color;
}

const _motion = Duration(milliseconds: 240);

/// The narrowest the side bar gets. The iPhone Duo's strip is already wider;
/// a landscape phone's safe area may not be, so pages are inset to make room.
const _stripWidth = 76.0;

/// A segmented control pinned above the home indicator: equal segments in an
/// inset track, with a raised thumb that slides to the active one.
class _TabBar extends StatelessWidget {
  const _TabBar({required this.index, required this.items, required this.onSelect, this.record});

  final int index;
  final List<_TabItem> items;
  final ValueChanged<int> onSelect;
  final Widget? record;

  @override
  Widget build(BuildContext context) => DecoratedBox(
    decoration: const BoxDecoration(
      color: Palette.background,
      border: Border(top: BorderSide(color: Palette.border)),
    ),
    child: SafeArea(
      top: false,
      minimum: const EdgeInsets.only(bottom: 8),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(16, 10, 16, 2),
        child: Align(
          alignment: Alignment.topCenter,
          heightFactor: 1,
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: Layout.tabBar),
            child: SizedBox(
              height: 48,
              child: Row(
                children: [
                  Expanded(
                    child: _Segmented(axis: Axis.horizontal, index: index, items: items, onSelect: onSelect),
                  ),
                  if (record case final record?) ...[const SizedBox(width: 12), record],
                ],
              ),
            ),
          ),
        ),
      ),
    ),
  );
}

/// The tabs stacked down the side strip, under the status bar, with Back
/// above them while the current tab has a page open.
class _StripBar extends StatelessWidget {
  const _StripBar({
    required this.index,
    required this.items,
    required this.onSelect,
    required this.canPop,
    required this.onBack,
    this.record,
  });

  final int index;
  final List<_TabItem> items;
  final ValueChanged<int> onSelect;
  final ValueNotifier<bool> canPop;
  final VoidCallback onBack;
  final Widget? record;

  static const _segment = 60.0;

  @override
  Widget build(BuildContext context) => Padding(
    padding: EdgeInsets.only(bottom: MediaQuery.viewPaddingOf(context).bottom + 16),
    child: Column(
      mainAxisAlignment: MainAxisAlignment.end,
      children: [
        ValueListenableBuilder(
          valueListenable: canPop,
          builder: (context, canPop, _) => AnimatedSwitcher(
            duration: _motion,
            child: canPop
                ? Padding(
                    padding: const EdgeInsets.only(bottom: 12),
                    child: _StripBack(onTap: onBack),
                  )
                : const SizedBox.shrink(),
          ),
        ),
        AnimatedSwitcher(
          duration: _motion,
          child: record == null
              ? const SizedBox.shrink()
              : Padding(padding: const EdgeInsets.only(bottom: 16), child: record),
        ),
        SizedBox(
          width: 62,
          height: _segment * items.length + 8,
          child: _Segmented(axis: Axis.vertical, index: index, items: items, onSelect: onSelect),
        ),
      ],
    ),
  );
}

/// A camera-style shutter: a red dot to start, a red square to stop.
class _RecordButton extends ConsumerWidget {
  const _RecordButton({required this.target, this.size = 56});

  final RecordTarget target;
  final double size;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final (:recording, :starting) = ref.watch(
      recorderProvider.select((s) => (recording: s.recording, starting: s.starting)),
    );
    final recorder = ref.read(recorderProvider.notifier);
    final VoidCallback? onTap = starting
        ? null
        : recording
        ? recorder.stop
        : () => recorder.start(orgId: target.orgId, deviceId: target.deviceId, vehicleId: target.vehicleId);
    return Semantics(
      button: true,
      label: recording ? 'Stop recording' : 'Start recording',
      excludeSemantics: true,
      child: GestureDetector(
        behavior: HitTestBehavior.opaque,
        onTap: onTap,
        child: Container(
          width: size,
          height: size,
          decoration: BoxDecoration(
            shape: BoxShape.circle,
            color: Colors.black.withValues(alpha: 0.35),
            border: Border.all(color: Palette.foreground, width: 3),
          ),
          alignment: Alignment.center,
          child: starting
              ? const SizedBox.square(
                  dimension: 22,
                  child: CircularProgressIndicator(strokeWidth: 2.5, color: Palette.foreground),
                )
              : AnimatedContainer(
                  duration: _motion,
                  curve: Curves.easeOutCubic,
                  width: size * (recording ? 0.4 : 0.72),
                  height: size * (recording ? 0.4 : 0.72),
                  decoration: BoxDecoration(
                    color: Palette.critical,
                    borderRadius: BorderRadius.circular(size * (recording ? 0.1 : 0.36)),
                  ),
                ),
        ),
      ),
    );
  }
}

class _StripBack extends StatelessWidget {
  const _StripBack({required this.onTap});

  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => Semantics(
    button: true,
    label: 'Back',
    excludeSemantics: true,
    child: Material(
      color: Palette.panel,
      shape: const CircleBorder(side: BorderSide(color: Palette.border)),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: onTap,
        child: const SizedBox.square(
          dimension: 48,
          child: Icon(Icons.chevron_left, size: 24, color: Palette.foreground),
        ),
      ),
    ),
  );
}

class _Segmented extends StatelessWidget {
  const _Segmented({required this.axis, required this.index, required this.items, required this.onSelect});

  final Axis axis;
  final int index;
  final List<_TabItem> items;
  final ValueChanged<int> onSelect;

  @override
  Widget build(BuildContext context) {
    final horizontal = axis == Axis.horizontal;
    final offset = items.length == 1 ? 0.0 : -1 + 2 * index / (items.length - 1);
    final segments = [
      for (final (i, item) in items.indexed)
        Expanded(
          child: _TabButton(item: item, active: i == index, axis: axis, onTap: () => onSelect(i)),
        ),
    ];
    return Container(
      padding: const EdgeInsets.all(4),
      decoration: BoxDecoration(
        color: Palette.panel,
        borderRadius: BorderRadius.circular(Radii.xl),
        border: Border.all(color: Palette.border),
      ),
      child: Stack(
        children: [
          AnimatedAlign(
            duration: _motion,
            curve: Curves.easeOutCubic,
            alignment: horizontal ? Alignment(offset, 0) : Alignment(0, offset),
            child: FractionallySizedBox(
              widthFactor: horizontal ? 1 / items.length : 1,
              heightFactor: horizontal ? 1 : 1 / items.length,
              child: Container(
                decoration: BoxDecoration(
                  color: Palette.muted,
                  borderRadius: BorderRadius.circular(Radii.lg),
                  border: Border.all(color: Palette.borderStrong),
                ),
              ),
            ),
          ),
          Positioned.fill(
            child: horizontal ? Row(children: segments) : Column(children: segments),
          ),
        ],
      ),
    );
  }
}

class _TabButton extends StatelessWidget {
  const _TabButton({required this.item, required this.active, required this.axis, required this.onTap});

  final _TabItem item;
  final bool active;
  final Axis axis;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final color = item.color ?? (active ? Palette.hud : Palette.mutedForeground);
    final horizontal = axis == Axis.horizontal;
    final label = AnimatedDefaultTextStyle(
      duration: _motion,
      style: TextStyle(
        fontFamily: 'Inter',
        fontSize: horizontal ? 14 : 11,
        fontWeight: FontWeight.w500,
        color: active ? Palette.foreground : Palette.mutedForeground,
      ),
      child: Text(item.label, maxLines: 1),
    );
    final icon = Icon(active ? item.activeIcon : item.icon, size: horizontal ? 18 : 20, color: color);
    return Semantics(
      button: true,
      selected: active,
      label: item.label,
      excludeSemantics: true,
      child: GestureDetector(
        behavior: HitTestBehavior.opaque,
        onTap: onTap,
        child: horizontal
            ? Row(mainAxisAlignment: MainAxisAlignment.center, children: [icon, const SizedBox(width: 8), label])
            : Padding(
                padding: const EdgeInsets.symmetric(horizontal: 4),
                child: Column(
                  mainAxisAlignment: MainAxisAlignment.center,
                  children: [
                    icon,
                    const SizedBox(height: 4),
                    FittedBox(fit: BoxFit.scaleDown, child: label),
                  ],
                ),
              ),
      ),
    );
  }
}
