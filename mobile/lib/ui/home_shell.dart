import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../data/models.dart';
import '../providers.dart';
import '../telemetry/recorder.dart';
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
  int _tab = 0;

  static const _titles = ['This phone', 'Record'];

  Future<void> _signOut() async {
    await ref.read(recorderProvider.notifier).stop();
    await ref.read(sessionProvider).signOut();
  }

  Future<void> _switchOrg() async {
    await ref.read(recorderProvider.notifier).stop();
    await ref.read(selectedOrgProvider.notifier).select(null);
  }

  @override
  Widget build(BuildContext context) {
    final multipleOrgs = (ref.watch(organizationsProvider).value?.length ?? 0) > 1;
    final recording = ref.watch(recorderProvider.select((s) => s.recording));
    return Scaffold(
      body: SafeArea(
        bottom: false,
        child: Column(
          children: [
            _PageHeader(
              org: widget.org.name,
              title: _titles[_tab],
              menu: PopupMenuButton<String>(
                icon: const Icon(Icons.more_horiz, size: 20, color: Palette.mutedForeground),
                onSelected: (value) => value == 'org' ? _switchOrg() : _signOut(),
                itemBuilder: (_) => [
                  if (multipleOrgs) const PopupMenuItem(value: 'org', child: Text('Switch organization')),
                  const PopupMenuItem(value: 'out', child: Text('Sign out')),
                ],
              ),
            ),
            Expanded(
              child: IndexedStack(
                index: _tab,
                children: [
                  PhoneScreen(org: widget.org),
                  RecordScreen(org: widget.org),
                ],
              ),
            ),
          ],
        ),
      ),
      bottomNavigationBar: _TabBar(index: _tab, recording: recording, onSelect: (i) => setState(() => _tab = i)),
    );
  }
}

/// The web page header: "Org / Page" over a hairline border.
class _PageHeader extends StatelessWidget {
  const _PageHeader({required this.org, required this.title, required this.menu});

  final String org;
  final String title;
  final Widget menu;

  @override
  Widget build(BuildContext context) => Container(
    height: 56,
    padding: const EdgeInsets.only(left: 16, right: 4),
    decoration: const BoxDecoration(
      border: Border(bottom: BorderSide(color: Palette.border)),
    ),
    child: Row(
      children: [
        Image.asset('assets/images/mapache.png', height: 20),
        const SizedBox(width: 12),
        Flexible(
          child: Text(
            org,
            overflow: TextOverflow.ellipsis,
            style: const TextStyle(fontSize: 14, color: Palette.mutedForeground),
          ),
        ),
        const Padding(
          padding: EdgeInsets.symmetric(horizontal: 6),
          child: Text('/', style: TextStyle(fontSize: 14, color: Palette.subtleForeground)),
        ),
        Text(title, style: const TextStyle(fontSize: 14, fontWeight: FontWeight.w500)),
        const Spacer(),
        menu,
      ],
    ),
  );
}

class _TabBar extends StatelessWidget {
  const _TabBar({required this.index, required this.recording, required this.onSelect});

  final int index;
  final bool recording;
  final ValueChanged<int> onSelect;

  @override
  Widget build(BuildContext context) {
    Widget item(int i, IconData icon, String label, {Color? iconColor}) {
      final active = i == index;
      final color = active ? Palette.hud : Palette.mutedForeground;
      return Expanded(
        child: InkWell(
          onTap: () => onSelect(i),
          child: Padding(
            padding: const EdgeInsets.symmetric(vertical: 10),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(icon, size: 22, color: iconColor ?? color),
                const SizedBox(height: 4),
                Text(
                  label,
                  style: TextStyle(
                    fontSize: 12,
                    fontWeight: active ? FontWeight.w500 : FontWeight.w400,
                    color: active ? Palette.foreground : Palette.mutedForeground,
                  ),
                ),
              ],
            ),
          ),
        ),
      );
    }

    return Container(
      decoration: const BoxDecoration(
        color: Palette.panel,
        border: Border(top: BorderSide(color: Palette.border)),
      ),
      child: SafeArea(
        top: false,
        child: Row(
          children: [
            item(0, Icons.smartphone_outlined, 'This phone'),
            item(
              1,
              recording ? Icons.radio_button_checked : Icons.radio_button_unchecked,
              recording ? 'Recording' : 'Record',
              iconColor: recording ? Palette.critical : null,
            ),
          ],
        ),
      ),
    );
  }
}
