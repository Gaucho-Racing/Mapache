import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../data/models.dart';
import '../providers.dart';
import 'kit.dart';
import 'theme.dart';

class OrgPickerScreen extends ConsumerWidget {
  const OrgPickerScreen({super.key, required this.orgs});

  final List<Organization> orgs;

  @override
  Widget build(BuildContext context, WidgetRef ref) => AuthScaffold(
    headerAction: Btn(
      label: 'Sign out',
      variant: BtnVariant.ghost,
      size: BtnSize.sm,
      onPressed: () => ref.read(sessionProvider).signOut(),
    ),
    child: AuthForm(
      title: 'Choose an organization',
      description: 'This phone records for one organization at a time.',
      children: [
        Container(
          clipBehavior: Clip.antiAlias,
          decoration: BoxDecoration(
            color: Palette.panel,
            borderRadius: BorderRadius.circular(Radii.xl),
            border: Border.all(color: Palette.border),
          ),
          child: Column(
            children: [
              for (final (i, org) in orgs.indexed) ...[
                if (i > 0) const Divider(),
                Material(
                  type: MaterialType.transparency,
                  child: InkWell(
                    onTap: () => ref.read(selectedOrgProvider.notifier).select(org),
                    child: SettingRow(
                      title: org.name,
                      description: Text(org.slug, style: mono(size: 12, color: Palette.mutedForeground)),
                      trailing: const Icon(Icons.chevron_right, size: 18, color: Palette.mutedForeground),
                    ),
                  ),
                ),
              ],
            ],
          ),
        ),
      ],
    ),
  );
}
