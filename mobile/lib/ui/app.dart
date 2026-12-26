import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../data/gateway.dart';
import '../data/network.dart';
import '../providers.dart';
import 'home_shell.dart';
import 'kit.dart';
import 'org_picker_screen.dart';
import 'sign_in_screen.dart';
import 'theme.dart';

class MapacheApp extends StatelessWidget {
  const MapacheApp({super.key});

  @override
  Widget build(BuildContext context) =>
      MaterialApp(title: 'Mapache', debugShowCheckedModeBanner: false, theme: buildTheme(), home: const AppGate());
}

class AppGate extends ConsumerWidget {
  const AppGate({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    ref.listen(networkProvider.select((s) => s.online), (was, online) {
      if (online && was == false && ref.read(organizationsProvider).hasError) ref.invalidate(organizationsProvider);
    });
    if (!ref.watch(signedInProvider)) return const SignInScreen();
    final orgs = ref.watch(organizationsProvider);
    final selected = ref.watch(selectedOrgProvider);
    Widget signOut() => Btn(
      label: 'Sign out',
      variant: BtnVariant.ghost,
      size: BtnSize.sm,
      onPressed: () => ref.read(sessionProvider).signOut(),
    );
    return switch ((orgs, selected)) {
      (AsyncError(:final error), _) || (_, AsyncError(:final error)) => AuthScaffold(
        headerAction: signOut(),
        child: AuthForm(
          title: 'Something went wrong',
          description: 'Mapache could not load your organizations.',
          children: [
            FormError(errorMessage(error)),
            const SizedBox(height: 16),
            Btn(
              label: 'Try again',
              variant: BtnVariant.outline,
              size: BtnSize.lg,
              expand: true,
              onPressed: () => ref.invalidate(organizationsProvider),
            ),
          ],
        ),
      ),
      (AsyncData(value: final list), _) when list.isEmpty => AuthScaffold(
        headerAction: signOut(),
        child: AuthForm(
          title: 'No organizations yet',
          description: 'Create or join an organization in Mapache on the web, then come back here.',
          children: [
            Btn(
              label: 'Refresh',
              variant: BtnVariant.outline,
              size: BtnSize.lg,
              expand: true,
              onPressed: () => ref.invalidate(organizationsProvider),
            ),
          ],
        ),
      ),
      (AsyncData(), AsyncData(value: final org?)) => HomeShell(key: ValueKey(org.id), org: org),
      (AsyncData(value: final list), AsyncData()) => OrgPickerScreen(orgs: list),
      _ => const Scaffold(backgroundColor: Palette.background, body: Loading()),
    };
  }
}
