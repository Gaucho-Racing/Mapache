import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import 'data/gateway.dart';
import 'data/secure_store.dart';
import 'data/session.dart';
import 'providers.dart';
import 'telemetry/outbox.dart';
import 'ui/app.dart';
import 'video/video_store.dart';
import 'config.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  final config = AppConfig.fromEnvironment();
  final store = SecureStore();
  final session = SessionManager(gateway: Gateway(config.apiBaseUrl), store: store);
  await session.load();
  final outbox = await Outbox.open();
  final videos = await VideoStore.open();
  await videos.sweep();
  runApp(
    ProviderScope(
      overrides: [
        configProvider.overrideWithValue(config),
        storeProvider.overrideWithValue(store),
        sessionProvider.overrideWithValue(session),
        outboxProvider.overrideWithValue(outbox),
        videoStoreProvider.overrideWithValue(videos),
      ],
      child: const MapacheApp(),
    ),
  );
}
