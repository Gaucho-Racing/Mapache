import 'package:connectivity_plus/connectivity_plus.dart';
import 'package:flutter/services.dart';

import 'signal.dart';

/// The phone's own health while recording. Units: percent for battery level
/// and CPU, bytes for storage and memory. Enums are integers and on/off is
/// 0/1. Every reading exists on both iOS and Android.
abstract final class PhoneSignals {
  static const batteryLevel = 'phone.battery.level';

  /// 1 discharging, 2 charging, 3 full.
  static const batteryState = 'phone.battery.state';

  /// Low Power Mode on iOS, Battery Saver on Android.
  static const batteryLowPower = 'phone.battery.low_power';

  /// 0 nominal, 1 fair, 2 serious, 3 critical.
  static const thermalState = 'phone.thermal.state';

  static const storageFree = 'phone.storage.free';
  static const storageTotal = 'phone.storage.total';

  static const memoryTotal = 'phone.memory.total';
  static const memoryAppUsed = 'phone.memory.app_used';

  /// The app's CPU use as a percentage of one core.
  static const cpuApp = 'phone.cpu.app';
  static const cpuCores = 'phone.cpu.cores';

  /// 0 offline, 1 Wi-Fi, 2 cellular, 3 ethernet, 4 other.
  static const networkType = 'phone.network.type';
}

/// Samples [PhoneSignals] from the platform. A failed platform call costs
/// that sample's native readings, never the recording.
class PhoneHealth {
  static const _channel = MethodChannel('mapache/phone_health');

  Future<List<Signal>> sample() async {
    final ts = DateTime.now().toUtc().microsecondsSinceEpoch;
    final signals = <Signal>[];
    try {
      final values = await _channel.invokeMapMethod<String, num>('sample') ?? const {};
      for (final MapEntry(:key, :value) in values.entries) {
        final reading = value.toDouble();
        if (reading.isFinite) signals.add(Signal('phone.$key', ts, reading));
      }
    } on PlatformException {
      // The next sample tries again.
    }
    signals.add(Signal(PhoneSignals.networkType, ts, _networkType(await Connectivity().checkConnectivity())));
    return signals;
  }

  static double _networkType(List<ConnectivityResult> results) {
    if (results.contains(ConnectivityResult.wifi)) return 1;
    if (results.contains(ConnectivityResult.mobile)) return 2;
    if (results.contains(ConnectivityResult.ethernet)) return 3;
    if (results.every((r) => r == ConnectivityResult.none)) return 0;
    return 4;
  }
}
