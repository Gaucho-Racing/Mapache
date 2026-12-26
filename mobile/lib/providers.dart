import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'config.dart';
import 'data/api.dart';
import 'data/api_cache.dart';
import 'data/gateway.dart';
import 'data/key_store.dart';
import 'data/models.dart';
import 'data/phone_identity.dart';
import 'data/reachability.dart';
import 'data/secure_store.dart';
import 'data/session.dart';
import 'telemetry/outbox.dart';
import 'telemetry/phone_health.dart';
import 'telemetry/throughput.dart';
import 'telemetry/weather.dart';
import 'video/camera.dart';
import 'video/media_client.dart';
import 'video/video_store.dart';

final configProvider = Provider<AppConfig>((ref) => AppConfig.fromEnvironment());

final storeProvider = Provider<KeyValueStore>((ref) => SecureStore());

final reachabilityProvider = Provider<Reachability>((ref) => Reachability());

final gatewayProvider = Provider<Gateway>(
  (ref) => Gateway(ref.watch(configProvider).apiBaseUrl, reachability: ref.watch(reachabilityProvider)),
);

/// Overridden in main with the cache read from disk.
final apiCacheProvider = Provider<ApiCache?>((ref) => null);

/// Overridden in main with a session that has already loaded its tokens.
final sessionProvider = Provider<SessionManager>((ref) => throw UnimplementedError('sessionProvider'));

/// Overridden in main with the opened outbox.
final outboxProvider = Provider<Outbox>((ref) => throw UnimplementedError('outboxProvider'));

/// Overridden in main with the opened video store.
final videoStoreProvider = Provider<VideoStore>((ref) => throw UnimplementedError('videoStoreProvider'));

final uploadMetersProvider = Provider<UploadMeters>((ref) => UploadMeters());

final cameraProvider = Provider<VideoCamera>((ref) => VideoCamera());

final phoneHealthProvider = Provider<PhoneHealth>((ref) => PhoneHealth());

final weatherProvider = Provider<WeatherSource>((ref) => WeatherSource());

final mediaClientProvider = Provider<MediaClient>((ref) => MediaClient(ref.watch(gatewayProvider)));

final apiProvider = Provider<MapacheApi>(
  (ref) => MapacheApi(ref.watch(gatewayProvider), ref.watch(sessionProvider), ref.watch(apiCacheProvider)),
);

final keyStoreProvider = Provider<UploadKeyStore>((ref) => UploadKeyStore(ref.watch(storeProvider)));

final phoneIdentityProvider = FutureProvider<PhoneIdentity>(
  (ref) => PhoneIdentityResolver(ref.watch(storeProvider)).resolve(),
);

class SignedIn extends Notifier<bool> {
  @override
  bool build() {
    final session = ref.watch(sessionProvider);
    final sub = session.changes.listen((signedIn) => state = signedIn);
    ref.onDispose(sub.cancel);
    return session.signedIn;
  }
}

final signedInProvider = NotifierProvider<SignedIn, bool>(SignedIn.new);

final profileProvider = FutureProvider<Profile>((ref) {
  ref.watch(signedInProvider);
  return ref.watch(apiProvider).me();
});

final organizationsProvider = FutureProvider<List<Organization>>((ref) {
  ref.watch(signedInProvider);
  return ref.watch(apiProvider).organizations();
});

class SelectedOrg extends AsyncNotifier<Organization?> {
  static const storageKey = 'mapache.org';

  @override
  Future<Organization?> build() async {
    final orgs = await ref.watch(organizationsProvider.future);
    if (orgs.length == 1) return orgs.single;
    final last = await ref.read(storeProvider).read(storageKey);
    return orgs.where((o) => o.id == last).firstOrNull;
  }

  Future<void> select(Organization? org) async {
    final store = ref.read(storeProvider);
    if (org == null) {
      await store.delete(storageKey);
    } else {
      await store.write(storageKey, org.id);
    }
    state = AsyncData(org);
  }
}

final selectedOrgProvider = AsyncNotifierProvider<SelectedOrg, Organization?>(SelectedOrg.new);

final permissionsProvider = FutureProvider.family<Permissions, String>((ref, orgId) {
  ref.watch(signedInProvider);
  return ref.watch(apiProvider).permissions(orgId);
});

final vehiclesProvider = FutureProvider.family<List<Vehicle>, String>((ref, orgId) {
  ref.watch(signedInProvider);
  return ref.watch(apiProvider).vehicles(orgId);
});

final devicesProvider = FutureProvider.family<List<Device>, String>((ref, orgId) {
  ref.watch(signedInProvider);
  return ref.watch(apiProvider).devices(orgId);
});

/// This phone's device in the organization, matched by hardware id.
final thisPhoneProvider = FutureProvider.family<Device?, String>((ref, orgId) async {
  final identity = await ref.watch(phoneIdentityProvider.future);
  final devices = await ref.watch(devicesProvider(orgId).future);
  return devices.where((d) => d.kind == 'mobile' && d.hardwareId == identity.hardwareId).firstOrNull;
});

/// Vehicle ids this phone holds an upload key for, among its connections.
final storedKeysProvider = FutureProvider.family<Set<String>, String>((ref, orgId) async {
  final phone = await ref.watch(thisPhoneProvider(orgId).future);
  if (phone == null) return const {};
  final keys = ref.watch(keyStoreProvider);
  final held = <String>{};
  for (final c in phone.connections) {
    final key = await keys.read(phone.id, c.vehicleId);
    if (key == null) continue;
    try {
      if (keyIdOf(key) == c.keyId) held.add(c.vehicleId);
    } on FormatException {
      await keys.delete(phone.id, c.vehicleId);
    }
  }
  return held;
});
