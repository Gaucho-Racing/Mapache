import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../data/models.dart';
import '../providers.dart';
import '../telemetry/recorder.dart';
import 'phone_screen.dart';
import 'record_screen.dart';

class HomeShell extends ConsumerStatefulWidget {
  const HomeShell({super.key, required this.org});

  final Organization org;

  @override
  ConsumerState<HomeShell> createState() => _HomeShellState();
}

class _HomeShellState extends ConsumerState<HomeShell> {
  int _tab = 0;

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
      appBar: AppBar(
        title: Text(widget.org.name),
        actions: [
          PopupMenuButton<String>(
            onSelected: (value) => value == 'org' ? _switchOrg() : _signOut(),
            itemBuilder: (_) => [
              if (multipleOrgs) const PopupMenuItem(value: 'org', child: Text('Switch organization')),
              const PopupMenuItem(value: 'out', child: Text('Sign out')),
            ],
          ),
        ],
      ),
      body: IndexedStack(
        index: _tab,
        children: [
          PhoneScreen(org: widget.org),
          RecordScreen(org: widget.org),
        ],
      ),
      bottomNavigationBar: NavigationBar(
        selectedIndex: _tab,
        onDestinationSelected: (i) => setState(() => _tab = i),
        destinations: [
          const NavigationDestination(icon: Icon(Icons.smartphone_outlined), label: 'This phone'),
          NavigationDestination(
            icon: Icon(
              recording ? Icons.fiber_manual_record : Icons.fiber_manual_record_outlined,
              color: recording ? Theme.of(context).colorScheme.primary : null,
            ),
            label: 'Record',
          ),
        ],
      ),
    );
  }
}
