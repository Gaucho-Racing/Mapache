import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../data/models.dart';
import '../providers.dart';
import 'theme.dart';

class OrgPickerScreen extends ConsumerWidget {
  const OrgPickerScreen({super.key, required this.orgs});

  final List<Organization> orgs;

  @override
  Widget build(BuildContext context, WidgetRef ref) => Scaffold(
    appBar: AppBar(
      title: const Text('Choose an organization'),
      actions: [TextButton(onPressed: () => ref.read(sessionProvider).signOut(), child: const Text('Sign out'))],
    ),
    body: ListView.separated(
      padding: const EdgeInsets.all(16),
      itemCount: orgs.length,
      separatorBuilder: (_, _) => const SizedBox(height: 8),
      itemBuilder: (context, i) {
        final org = orgs[i];
        return Card(
          child: ListTile(
            title: Text(org.name),
            subtitle: Text(org.slug, style: mono(size: 12, color: Palette.muted)),
            trailing: const Icon(Icons.chevron_right),
            onTap: () => ref.read(selectedOrgProvider.notifier).select(org),
          ),
        );
      },
    ),
  );
}
