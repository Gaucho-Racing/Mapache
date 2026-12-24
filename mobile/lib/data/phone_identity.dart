import 'dart:io';

import 'package:device_info_plus/device_info_plus.dart';
import 'package:flutter/services.dart';
import 'package:uuid/uuid.dart';

import 'secure_store.dart';

class PhoneIdentity {
  const PhoneIdentity({required this.hardwareId, required this.model});

  final String hardwareId;
  final String model;
}

/// Picks the hardware id once and pins it in secure storage, so it never
/// changes under a registered device even if the platform value later
/// becomes available, disappears or resets.
class PhoneIdentityResolver {
  PhoneIdentityResolver(this._store, {PlatformIds? platform}) : _platform = platform ?? PlatformIds();

  static const storageKey = 'mapache.hardware_id';

  final KeyValueStore _store;
  final PlatformIds _platform;

  Future<PhoneIdentity> resolve() async {
    final model = await _platform.model();
    final pinned = await _store.read(storageKey);
    if (pinned != null && pinned.isNotEmpty) return PhoneIdentity(hardwareId: pinned, model: model);

    final platformId = await _platform.hardwareId();
    final hardwareId = platformId ?? 'app:${const Uuid().v4()}';
    await _store.write(storageKey, hardwareId);
    return PhoneIdentity(hardwareId: hardwareId, model: model);
  }
}

class PlatformIds {
  static const _channel = MethodChannel('racing.gaucho.mapache/identity');
  final _info = DeviceInfoPlugin();

  /// `ios:<identifierForVendor>` or `android:<ANDROID_ID>`, or null when the
  /// platform has no value to give yet.
  Future<String?> hardwareId() async {
    if (Platform.isIOS) {
      final id = (await _info.iosInfo).identifierForVendor;
      return id == null || id.isEmpty ? null : 'ios:$id';
    }
    if (Platform.isAndroid) {
      try {
        final id = await _channel.invokeMethod<String>('androidId');
        return id == null || id.isEmpty ? null : 'android:$id';
      } on PlatformException {
        return null;
      }
    }
    return null;
  }

  Future<String> model() async {
    if (Platform.isIOS) {
      final info = await _info.iosInfo;
      return info.modelName.isNotEmpty ? info.modelName : info.model;
    }
    if (Platform.isAndroid) {
      final info = await _info.androidInfo;
      final maker = info.manufacturer.isEmpty
          ? ''
          : '${info.manufacturer[0].toUpperCase()}${info.manufacturer.substring(1)} ';
      return info.model.toLowerCase().startsWith(info.manufacturer.toLowerCase()) ? info.model : '$maker${info.model}';
    }
    return 'Phone';
  }
}
