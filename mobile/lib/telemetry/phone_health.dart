import 'package:connectivity_plus/connectivity_plus.dart';
import 'package:flutter/services.dart';

import 'signal.dart';

/// The phone's own health while recording. Units: percent for battery level
/// and CPU, °C, volts, amps (positive while charging) and bytes. Enums are
/// integers and on/off is 0/1. Some readings exist on only one platform.
abstract final class PhoneSignals {
  static const batteryLevel = 'phone.battery.level';

  /// 1 discharging, 2 charging, 3 full, 4 plugged in but not charging (Android).
  static const batteryState = 'phone.battery.state';

  /// Low Power Mode on iOS, Battery Saver on Android.
  static const batteryLowPower = 'phone.battery.low_power';

  /// Android only: 0 unplugged, 1 AC, 2 USB, 3 wireless.
  static const batteryPlugged = 'phone.battery.plugged';
  static const batteryTemperature = 'phone.battery.temperature';
  static const batteryVoltage = 'phone.battery.voltage';
  static const batteryCurrent = 'phone.battery.current';

  /// 0 nominal, 1 fair, 2 serious, 3 critical.
  static const thermalState = 'phone.thermal.state';

  /// Android 11+ only: forecast load against the throttling point, 1.0.
  static const thermalHeadroom = 'phone.thermal.headroom';

  static const storageFree = 'phone.storage.free';
  static const storageTotal = 'phone.storage.total';

  static const memoryTotal = 'phone.memory.total';
  static const memoryAppUsed = 'phone.memory.app_used';

  /// iOS only: how much more the app may use before iOS ends it.
  static const memoryAppAvailable = 'phone.memory.app_available';

  /// Android only: memory free across the system, and whether it is low.
  static const memoryAvailable = 'phone.memory.available';
  static const memoryLow = 'phone.memory.low';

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
