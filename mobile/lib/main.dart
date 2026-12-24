import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import 'data/gateway.dart';
import 'data/secure_store.dart';
import 'data/session.dart';
import 'providers.dart';
import 'ui/app.dart';
import 'config.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  final config = AppConfig.fromEnvironment();
  final store = SecureStore();
  final session = SessionManager(gateway: Gateway(config.apiBaseUrl), store: store);
  await session.load();
  runApp(
    ProviderScope(
      overrides: [
        configProvider.overrideWithValue(config),
        storeProvider.overrideWithValue(store),
        sessionProvider.overrideWithValue(session),
      ],
      child: const MapacheApp(),
    ),
  );
}
