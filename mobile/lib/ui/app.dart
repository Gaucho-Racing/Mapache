import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../data/gateway.dart';
import '../providers.dart';
import 'home_shell.dart';
import 'org_picker_screen.dart';
import 'sign_in_screen.dart';
import 'theme.dart';
import 'widgets.dart';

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
    if (!ref.watch(signedInProvider)) return const SignInScreen();
    final orgs = ref.watch(organizationsProvider);
    final selected = ref.watch(selectedOrgProvider);
    return switch ((orgs, selected)) {
      (AsyncError(:final error), _) || (_, AsyncError(:final error)) => Scaffold(
        body: Centered(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Message(errorMessage(error)),
              const SizedBox(height: 12),
              OutlinedButton(onPressed: () => ref.invalidate(organizationsProvider), child: const Text('Try again')),
              TextButton(onPressed: () => ref.read(sessionProvider).signOut(), child: const Text('Sign out')),
            ],
          ),
        ),
      ),
      (AsyncData(value: final list), _) when list.isEmpty => Scaffold(
        body: Centered(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              const Message(
                'You are not in any organization yet. Create or join one in Mapache on the web.',
                tone: Tone.muted,
              ),
              const SizedBox(height: 12),
              OutlinedButton(onPressed: () => ref.invalidate(organizationsProvider), child: const Text('Refresh')),
              TextButton(onPressed: () => ref.read(sessionProvider).signOut(), child: const Text('Sign out')),
            ],
          ),
        ),
      ),
      (AsyncData(), AsyncData(value: final org?)) => HomeShell(org: org),
      (AsyncData(value: final list), AsyncData()) => OrgPickerScreen(orgs: list),
      _ => const Scaffold(body: Loading()),
    };
  }
}
