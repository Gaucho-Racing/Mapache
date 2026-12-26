import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import 'config.dart';
import 'data/api_cache.dart';
import 'data/gateway.dart';
import 'data/reachability.dart';
import 'data/secure_store.dart';
import 'data/session.dart';
import 'providers.dart';
import 'telemetry/outbox.dart';
import 'ui/app.dart';
import 'video/video_store.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  final config = AppConfig.fromEnvironment();
  final store = SecureStore();
  final reachability = Reachability();
  final gateway = Gateway(config.apiBaseUrl, reachability: reachability);
  final session = SessionManager(gateway: gateway, store: store);
  await session.load();
  final cache = await ApiCache.open();
  if (!session.signedIn) await cache.clear();
  session.changes.where((signedIn) => !signedIn).listen((_) => unawaited(cache.clear()));
  final outbox = await Outbox.open();
  final videos = await VideoStore.open();
  await videos.sweep();
  runApp(
    ProviderScope(
      overrides: [
        configProvider.overrideWithValue(config),
        storeProvider.overrideWithValue(store),
        reachabilityProvider.overrideWithValue(reachability),
        gatewayProvider.overrideWithValue(gateway),
        apiCacheProvider.overrideWithValue(cache),
        sessionProvider.overrideWithValue(session),
        outboxProvider.overrideWithValue(outbox),
        videoStoreProvider.overrideWithValue(videos),
      ],
      child: const MapacheApp(),
    ),
  );
}
