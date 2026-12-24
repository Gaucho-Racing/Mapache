import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../data/models.dart';
import '../telemetry/recorder.dart';
import 'home_screen.dart';
import 'nav.dart';
import 'phone_screen.dart';
import 'record_screen.dart';
import 'theme.dart';

class HomeShell extends ConsumerStatefulWidget {
  const HomeShell({super.key, required this.org});

  final Organization org;

  @override
  ConsumerState<HomeShell> createState() => _HomeShellState();
}

class _HomeShellState extends ConsumerState<HomeShell> {
  final _navigators = List.generate(3, (_) => GlobalKey<NavigatorState>());
  int _tab = 0;

  void _select(int tab) {
    if (tab == _tab) {
      _navigators[tab].currentState?.popUntil((route) => route.isFirst);
    } else {
      setState(() => _tab = tab);
    }
  }

  @override
  Widget build(BuildContext context) {
    final org = widget.org;
    final recording = ref.watch(recorderProvider.select((s) => s.recording));
    final roots = [
      HomeScreen(org: org),
      MapachePage(
        title: 'Record',
        child: RecordScreen(org: org),
      ),
      MapachePage(
        title: 'This phone',
        child: PhoneScreen(org: org),
      ),
    ];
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
                child: TabNavigator(navigatorKey: _navigators[i], root: root),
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
            icon: recording ? Icons.fiber_manual_record : Icons.radio_button_unchecked,
            activeIcon: recording ? Icons.fiber_manual_record : Icons.radio_button_checked,
            label: recording ? 'Recording' : 'Record',
            color: recording ? Palette.critical : null,
          ),
          const _TabItem(icon: Icons.smartphone_outlined, activeIcon: Icons.smartphone, label: 'Phone'),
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

/// A floating pill: the active tab expands to show its label.
class _TabBar extends StatelessWidget {
  const _TabBar({required this.index, required this.items, required this.onSelect});

  final int index;
  final List<_TabItem> items;
  final ValueChanged<int> onSelect;

  @override
  Widget build(BuildContext context) => SafeArea(
    top: false,
    minimum: const EdgeInsets.only(bottom: 12),
    child: Padding(
      padding: const EdgeInsets.only(top: 8),
      child: Center(
        heightFactor: 1,
        child: Container(
          padding: const EdgeInsets.all(5),
          decoration: BoxDecoration(
            color: Palette.panelRaised,
            borderRadius: BorderRadius.circular(999),
            border: Border.all(color: Palette.borderStrong),
            boxShadow: const [BoxShadow(color: Color(0x99000000), blurRadius: 24, offset: Offset(0, 8))],
          ),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              for (final (i, item) in items.indexed)
                _TabButton(item: item, active: i == index, onTap: () => onSelect(i)),
            ],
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
      child: GestureDetector(
        behavior: HitTestBehavior.opaque,
        onTap: onTap,
        child: AnimatedContainer(
          duration: const Duration(milliseconds: 220),
          curve: Curves.easeOutCubic,
          height: 44,
          padding: EdgeInsets.symmetric(horizontal: active ? 16 : 18),
          decoration: BoxDecoration(
            color: active ? Palette.foreground.withValues(alpha: 0.08) : Colors.transparent,
            borderRadius: BorderRadius.circular(999),
          ),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(active ? item.activeIcon : item.icon, size: 20, color: color),
              AnimatedSize(
                duration: const Duration(milliseconds: 220),
                curve: Curves.easeOutCubic,
                child: active
                    ? Padding(
                        padding: const EdgeInsets.only(left: 8),
                        child: Text(
                          item.label,
                          style: const TextStyle(fontSize: 14, fontWeight: FontWeight.w500, color: Palette.foreground),
                        ),
                      )
                    : const SizedBox.shrink(),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
