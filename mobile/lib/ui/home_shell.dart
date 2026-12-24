import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../data/models.dart';
import '../telemetry/backlog.dart';
import '../telemetry/recorder.dart';
import 'home_screen.dart';
import 'nav.dart';
import 'record_screen.dart';
import 'theme.dart';

class HomeShell extends ConsumerStatefulWidget {
  const HomeShell({super.key, required this.org});

  final Organization org;

  @override
  ConsumerState<HomeShell> createState() => _HomeShellState();
}

class _HomeShellState extends ConsumerState<HomeShell> with SingleTickerProviderStateMixin {
  final _navigators = List.generate(2, (_) => GlobalKey<NavigatorState>());
  final _wordmarks = List.generate(2, (_) => WordmarkRegistry());
  late final _flight = WordmarkFlight(this);
  int _tab = 0;

  @override
  void dispose() {
    _flight.dispose();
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
    final recording = ref.watch(recorderProvider.select((s) => s.recording));
    final roots = [HomeScreen(org: org), RecordScreen(org: org)];
    return Scaffold(
      body: IndexedStack(
        index: _tab,
        children: [
          for (final (i, root) in roots.indexed)
            NavigatorPopHandler<Object?>(
              enabled: i == _tab,
              onPopWithResult: (_) => _navigators[i].currentState?.maybePop(),
              child: TickerMode(
                enabled: i == _tab,
                child: TabNavigator(navigatorKey: _navigators[i], wordmarks: _wordmarks[i], root: root),
              ),
            ),
        ],
      ),
      bottomNavigationBar: _TabBar(
        index: _tab,
        onSelect: _select,
        items: [
          const _TabItem(icon: Icons.home_outlined, activeIcon: Icons.home_rounded, label: 'Home'),
          _TabItem(
            icon: recording ? Icons.navigation : Icons.navigation_outlined,
            activeIcon: Icons.navigation,
            label: recording ? 'Recording' : 'Record',
            color: recording ? Palette.critical : null,
          ),
        ],
      ),
    );
  }
}

class _TabItem {
  const _TabItem({required this.icon, required this.activeIcon, required this.label, this.color});

  final IconData icon;
  final IconData activeIcon;
  final String label;
  final Color? color;
}

/// A segmented control pinned above the home indicator: equal segments in an
/// inset track, with a raised thumb that slides to the active one.
class _TabBar extends StatelessWidget {
  const _TabBar({required this.index, required this.items, required this.onSelect});

  final int index;
  final List<_TabItem> items;
  final ValueChanged<int> onSelect;

  static const _motion = Duration(milliseconds: 240);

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
            child: Container(
              height: 48,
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
                    alignment: Alignment(items.length == 1 ? 0 : -1 + 2 * index / (items.length - 1), 0),
                    child: FractionallySizedBox(
                      widthFactor: 1 / items.length,
                      heightFactor: 1,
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
                    child: Row(
                      children: [
                        for (final (i, item) in items.indexed)
                          Expanded(
                            child: _TabButton(item: item, active: i == index, onTap: () => onSelect(i)),
                          ),
                      ],
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    ),
  );
}

class _TabButton extends StatelessWidget {
  const _TabButton({required this.item, required this.active, required this.onTap});

  final _TabItem item;
  final bool active;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final color = item.color ?? (active ? Palette.hud : Palette.mutedForeground);
    return Semantics(
      button: true,
      selected: active,
      label: item.label,
      excludeSemantics: true,
      child: GestureDetector(
        behavior: HitTestBehavior.opaque,
        onTap: onTap,
        child: Row(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Icon(active ? item.activeIcon : item.icon, size: 18, color: color),
            const SizedBox(width: 8),
            AnimatedDefaultTextStyle(
              duration: _TabBar._motion,
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 14,
                fontWeight: FontWeight.w500,
                color: active ? Palette.foreground : Palette.mutedForeground,
              ),
              child: Text(item.label),
            ),
          ],
        ),
      ),
    );
  }
}
